// Package actionengine orchestrates the execution of action policies.
// It resolves the target entity from bindings, builds input parameters,
// delegates to the appropriate adapter, and persists results as
// action_executions and evidence_artifacts.
package actionengine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"text/template"
	"time"

	"github.com/bevo/psim-core/internal/actionpolicy"
	"github.com/bevo/psim-core/internal/adapter"
	"github.com/bevo/psim-core/internal/artifact"
	"github.com/bevo/psim-core/internal/binding"
	"github.com/bevo/psim-core/internal/event"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Engine orchestrates action execution for a given event + bindings.
type Engine struct {
	pool            *pgxpool.Pool
	policyStore     *actionpolicy.Store
	adapterRegistry *adapter.Registry
	artifactStore   *artifact.Store
}

func New(
	pool *pgxpool.Pool,
	policyStore *actionpolicy.Store,
	adapterRegistry *adapter.Registry,
	artifactStore *artifact.Store,
) *Engine {
	return &Engine{
		pool:            pool,
		policyStore:     policyStore,
		adapterRegistry: adapterRegistry,
		artifactStore:   artifactStore,
	}
}

// RunForEvent evaluates all matching policies for the event and executes actions asynchronously.
// It is designed to be non-blocking — the caller fires and proceeds.
func (e *Engine) RunForEvent(ctx context.Context, evt *event.Event, bindings []*binding.BindingWithEntity, incidentID *string) {
	policies, err := e.policyStore.MatchingPolicies(ctx, evt, bindings)
	if err != nil {
		slog.Warn("action engine: failed to get matching policies", "event_id", evt.ID, "error", err)
		return
	}
	if len(policies) == 0 {
		return
	}

	for _, p := range policies {
		p := p // capture for goroutine
		go func() {
			execCtx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
			defer cancel()
			if _, err := e.executePolicy(execCtx, p, evt, bindings, incidentID); err != nil {
				slog.Warn("action engine: policy execution failed",
					"policy", p.Name, "action", p.ActionCode, "event_id", evt.ID, "error", err)
			}
		}()
	}
}

// ExecuteManual triggers a specific action manually (operator-initiated), bypassing policy matching.
func (e *Engine) ExecuteManual(ctx context.Context, actionCode string, evt *event.Event, bindings []*binding.BindingWithEntity, incidentID *string, inputOverride map[string]any) (*Execution, error) {
	// Build a synthetic policy for manual execution
	p := &actionpolicy.Policy{
		Name:       "manual:" + actionCode,
		ActionCode: actionCode,
		TargetResolver: map[string]any{
			"binding_type": binding.BindingSourceDevice,
		},
		InputTemplate: inputOverride,
	}
	return e.executePolicy(ctx, p, evt, bindings, incidentID)
}

func (e *Engine) executePolicy(ctx context.Context, p *actionpolicy.Policy, evt *event.Event, bindings []*binding.BindingWithEntity, incidentID *string) (*Execution, error) {
	// Step 1: dedup check
	dedupKey := ""
	if p.DedupKeyTemplate != nil && *p.DedupKeyTemplate != "" {
		dedupKey = renderTemplate(*p.DedupKeyTemplate, evt, bindings)
	}

	if dedupKey != "" {
		var existing string
		err := e.pool.QueryRow(ctx,
			`SELECT id FROM action_executions WHERE dedup_key = $1 AND created_at > NOW() - INTERVAL '1 hour' LIMIT 1`,
			dedupKey).Scan(&existing)
		if err == nil && existing != "" {
			slog.Debug("action engine: skipping duplicate execution", "dedup_key", dedupKey)
			return nil, nil
		}
	}

	// Step 2: resolve target entity from bindings
	var targetBinding *binding.BindingWithEntity
	if bt, ok := p.TargetResolver["binding_type"].(string); ok && bt != "" {
		for _, b := range bindings {
			if b.BindingType == bt {
				targetBinding = b
				break
			}
		}
	}

	// Step 3: build input from template + event payload
	input := buildInput(p.InputTemplate, evt, targetBinding)

	// Step 4: create execution record (pending)
	exec, err := e.createExecution(ctx, evt.ID, incidentID, p, targetBinding, input, dedupKey)
	if err != nil {
		return nil, fmt.Errorf("create execution record: %w", err)
	}

	// Step 5: find adapter and execute
	entityType := ""
	entityKey := ""
	entityMeta := map[string]any{}
	if targetBinding != nil {
		entityType = targetBinding.EntityType
		entityKey = targetBinding.EntityKey
		entityMeta = targetBinding.EntityMeta
	}

	adpt := e.adapterRegistry.Find(p.ActionCode, entityType)
	if adpt == nil {
		errMsg := fmt.Sprintf("no adapter for action=%s entity_type=%s", p.ActionCode, entityType)
		e.failExecution(ctx, exec.ID, errMsg)
		return exec, nil
	}

	// Mark running
	e.updateExecutionStatus(ctx, exec.ID, "running", nil, nil)
	startTime := time.Now()

	eventPayload, _ := toMap(evt.Payload)
	result, adapterErr := adpt.Execute(ctx, &adapter.Params{
		EntityKey:    entityKey,
		EntityType:   entityType,
		EntityMeta:   entityMeta,
		ActionCode:   p.ActionCode,
		Input:        input,
		EventPayload: eventPayload,
	})

	durationMs := int(time.Since(startTime).Milliseconds())

	if adapterErr != nil {
		e.failExecution(ctx, exec.ID, adapterErr.Error())
		return exec, nil
	}

	// Step 6: persist result + create artifact if applicable
	e.completeExecution(ctx, exec.ID, result, durationMs)

	if result.Success && result.ArtifactURI != "" {
		entityIDPtr := (*string)(nil)
		if targetBinding != nil {
			entityIDPtr = &targetBinding.EntityID
		}
		execIDStr := exec.ID
		_, artErr := e.artifactStore.Create(ctx, &artifact.CreateRequest{
			EventID:         &evt.ID,
			IncidentID:      incidentID,
			ExecutionID:     &execIDStr,
			ArtifactType:    result.ArtifactType,
			EntityID:        entityIDPtr,
			StorageURI:      &result.ArtifactURI,
			MimeType:        &result.MimeType,
			Title:           strPtr(fmt.Sprintf("%s — %s", p.ActionCode, entityKey)),
			RetentionPolicy: "medium",
		})
		if artErr != nil {
			slog.Warn("action engine: failed to create artifact", "execution_id", exec.ID, "error", artErr)
		}
	}

	slog.Info("action engine: executed",
		"policy", p.Name,
		"action", p.ActionCode,
		"target", entityKey,
		"success", result.Success,
		"duration_ms", durationMs,
	)

	return exec, nil
}

func (e *Engine) createExecution(ctx context.Context, eventID string, incidentID *string, p *actionpolicy.Policy, target *binding.BindingWithEntity, input map[string]any, dedupKey string) (*Execution, error) {
	req, _ := json.Marshal(input)

	policyIDPtr := (*string)(nil)
	if p.ID != "" {
		policyIDPtr = &p.ID
	}
	targetIDPtr := (*string)(nil)
	if target != nil {
		targetIDPtr = &target.EntityID
	}
	dedupPtr := (*string)(nil)
	if dedupKey != "" {
		dedupPtr = &dedupKey
	}

	exec := &Execution{}
	err := e.pool.QueryRow(ctx, `
		INSERT INTO action_executions (event_id, incident_id, policy_id, action_code, target_entity_id, status, request_payload, dedup_key)
		VALUES ($1,$2,$3,$4,$5,'pending',$6,$7)
		RETURNING id, event_id, incident_id, policy_id, action_code, target_entity_id, status, request_payload, dedup_key, created_at
	`, eventID, incidentID, policyIDPtr, p.ActionCode, targetIDPtr, req, dedupPtr,
	).Scan(&exec.ID, &exec.EventID, &exec.IncidentID, &exec.PolicyID, &exec.ActionCode,
		&exec.TargetEntityID, &exec.Status, &req, &exec.DedupKey, &exec.CreatedAt)
	if err != nil {
		return nil, err
	}
	json.Unmarshal(req, &exec.RequestPayload)
	return exec, nil
}

func (e *Engine) updateExecutionStatus(ctx context.Context, id, status string, result map[string]any, errMsg *string) {
	res, _ := json.Marshal(result)
	e.pool.Exec(ctx, `
		UPDATE action_executions SET status=$2, started_at=COALESCE(started_at,NOW()), error_message=$3,
		result_payload=CASE WHEN $4::jsonb IS NOT NULL THEN $4::jsonb ELSE result_payload END
		WHERE id=$1
	`, id, status, errMsg, nullableRaw(result, res))
}

func (e *Engine) failExecution(ctx context.Context, id, errMsg string) {
	now := time.Now()
	e.pool.Exec(ctx, `
		UPDATE action_executions SET status='failed', error_message=$2, finished_at=$3 WHERE id=$1
	`, id, errMsg, now)
}

func (e *Engine) completeExecution(ctx context.Context, id string, result *adapter.Result, durationMs int) {
	res, _ := json.Marshal(result.Payload)
	now := time.Now()
	status := "success"
	if !result.Success {
		status = "failed"
	}
	errMsgPtr := (*string)(nil)
	if result.ErrorMessage != "" {
		errMsgPtr = &result.ErrorMessage
	}
	e.pool.Exec(ctx, `
		UPDATE action_executions SET
			status=$2, result_payload=$3, error_message=$4, finished_at=$5, duration_ms=$6
		WHERE id=$1
	`, id, status, res, errMsgPtr, now, durationMs)
}

// GetExecution fetches a single execution record by ID.
func (e *Engine) GetExecution(ctx context.Context, id string) (*Execution, error) {
	exec := &Execution{}
	var req, res []byte
	err := e.pool.QueryRow(ctx, `
		SELECT id, event_id, incident_id, policy_id, action_code, target_entity_id,
		       status, request_payload, result_payload, error_message, dedup_key,
		       started_at, finished_at, duration_ms, created_at
		FROM action_executions WHERE id = $1
	`, id).Scan(&exec.ID, &exec.EventID, &exec.IncidentID, &exec.PolicyID, &exec.ActionCode,
		&exec.TargetEntityID, &exec.Status, &req, &res, &exec.ErrorMessage,
		&exec.DedupKey, &exec.StartedAt, &exec.FinishedAt, &exec.DurationMs, &exec.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get execution: %w", err)
	}
	json.Unmarshal(req, &exec.RequestPayload)
	json.Unmarshal(res, &exec.ResultPayload)
	return exec, nil
}

// renderTemplate renders a Go text/template string with event context.
func renderTemplate(tmpl string, evt *event.Event, bindings []*binding.BindingWithEntity) string {
	data := map[string]any{
		"EventID":   evt.ID,
		"EventType": evt.EventType,
		"Severity":  evt.Severity,
		"Source":    evt.Source,
		"DeviceID":  "",
	}
	if evt.DeviceID != nil {
		data["DeviceID"] = *evt.DeviceID
	}
	if bindings != nil && len(bindings) > 0 {
		data["PrimaryBinding"] = bindings[0].EntityKey
	}

	t, err := template.New("").Delims("{{", "}}").Parse(tmpl)
	if err != nil {
		return strings.ReplaceAll(tmpl, "{{", "{")
	}
	var buf bytes.Buffer
	t.Execute(&buf, data)
	return buf.String()
}

// buildInput merges the policy input_template with event-driven dynamic values.
func buildInput(tmpl map[string]any, evt *event.Event, target *binding.BindingWithEntity) map[string]any {
	result := map[string]any{}
	for k, v := range tmpl {
		if strVal, ok := v.(string); ok && strings.HasSuffix(k, "_from") {
			// e.g. "label_from": "subject.key" — resolve from payload
			baseKey := strings.TrimSuffix(k, "_from")
			result[baseKey] = resolvePayloadField(evt.Payload, strVal)
		} else {
			result[k] = v
		}
	}
	if target != nil {
		result["_target_key"] = target.EntityKey
		result["_target_type"] = target.EntityType
	}
	return result
}

func resolvePayloadField(payload any, path string) any {
	if payload == nil {
		return nil
	}
	m, ok := toMap(payload)
	if !ok {
		return nil
	}
	// simple dot-path resolution (one level)
	parts := strings.SplitN(path, ".", 2)
	val := m[parts[0]]
	if len(parts) == 2 {
		if sub, ok := val.(map[string]any); ok {
			return sub[parts[1]]
		}
	}
	return val
}

func toMap(v any) (map[string]any, bool) {
	if v == nil {
		return nil, false
	}
	switch val := v.(type) {
	case map[string]any:
		return val, true
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, false
		}
		m := map[string]any{}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, false
		}
		return m, true
	}
}

func nullableRaw(m map[string]any, raw []byte) interface{} {
	if m == nil {
		return nil
	}
	return raw
}

func strPtr(s string) *string { return &s }
