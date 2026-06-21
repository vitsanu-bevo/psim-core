package actionpolicy

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/bevo/psim-core/internal/binding"
	"github.com/bevo/psim-core/internal/event"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// MatchingPolicies returns all enabled policies that match the event and its bindings,
// ordered by exec_order ascending.
func (s *Store) MatchingPolicies(ctx context.Context, evt *event.Event, bindings []*binding.BindingWithEntity) ([]*Policy, error) {
	policies, err := s.listEnabled(ctx)
	if err != nil {
		return nil, err
	}

	var matched []*Policy
	for _, p := range policies {
		if matchesEvent(p, evt) && matchesContext(p, bindings) {
			matched = append(matched, p)
		}
	}
	return matched, nil
}

// matchesEvent checks event_matcher fields:
//   - "event_type": []string  exact match list
//   - "event_type_prefix": []string  prefix match list
//   - "severities": []string  severity filter
func matchesEvent(p *Policy, evt *event.Event) bool {
	m := p.EventMatcher

	// exact event_type match
	if types, ok := toStringSlice(m["event_type"]); ok && len(types) > 0 {
		found := false
		for _, t := range types {
			if t == evt.EventType {
				found = true
				break
			}
		}
		if !found {
			// also check prefixes in event_type_prefix
			if prefixes, ok2 := toStringSlice(m["event_type_prefix"]); !ok2 || !matchesAnyPrefix(evt.EventType, prefixes) {
				return false
			}
		}
	} else if prefixes, ok := toStringSlice(m["event_type_prefix"]); ok && len(prefixes) > 0 {
		if !matchesAnyPrefix(evt.EventType, prefixes) {
			return false
		}
	}

	// severity filter
	if sevs, ok := toStringSlice(m["severities"]); ok && len(sevs) > 0 {
		found := false
		for _, s := range sevs {
			if s == evt.Severity {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	return true
}

// matchesContext checks context_matcher:
//   - "required_bindings": []string  all must be present
//   - "min_confidence": float64
func matchesContext(p *Policy, bindings []*binding.BindingWithEntity) bool {
	m := p.ContextMatcher
	if len(m) == 0 {
		return true
	}

	required, ok := toStringSlice(m["required_bindings"])
	if !ok || len(required) == 0 {
		return true
	}

	minConf := 0.0
	if mc, ok := m["min_confidence"].(float64); ok {
		minConf = mc
	}

	bindingSet := map[string]float64{}
	for _, b := range bindings {
		if b.Confidence >= minConf {
			bindingSet[b.BindingType] = b.Confidence
		}
	}

	for _, req := range required {
		if _, has := bindingSet[req]; !has {
			return false
		}
	}
	return true
}

func matchesAnyPrefix(eventType string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(eventType, p) {
			return true
		}
	}
	return false
}

func toStringSlice(v any) ([]string, bool) {
	if v == nil {
		return nil, false
	}
	switch val := v.(type) {
	case []string:
		return val, true
	case []any:
		ss := make([]string, 0, len(val))
		for _, item := range val {
			if s, ok := item.(string); ok {
				ss = append(ss, s)
			}
		}
		return ss, true
	}
	return nil, false
}

func (s *Store) listEnabled(ctx context.Context) ([]*Policy, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, description, enabled, event_matcher, context_matcher, incident_matcher,
		       action_code, target_resolver, input_template, conditions,
		       exec_order, stop_on_match, cooldown_sec, dedup_key_template, created_by, created_at, updated_at
		FROM action_policies
		WHERE enabled = true
		ORDER BY exec_order ASC, created_at ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list policies: %w", err)
	}
	defer rows.Close()
	return scanPolicies(rows)
}

func (s *Store) List(ctx context.Context) ([]*Policy, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, description, enabled, event_matcher, context_matcher, incident_matcher,
		       action_code, target_resolver, input_template, conditions,
		       exec_order, stop_on_match, cooldown_sec, dedup_key_template, created_by, created_at, updated_at
		FROM action_policies
		ORDER BY exec_order ASC, created_at ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list policies: %w", err)
	}
	defer rows.Close()
	return scanPolicies(rows)
}

func (s *Store) Get(ctx context.Context, id string) (*Policy, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, description, enabled, event_matcher, context_matcher, incident_matcher,
		       action_code, target_resolver, input_template, conditions,
		       exec_order, stop_on_match, cooldown_sec, dedup_key_template, created_by, created_at, updated_at
		FROM action_policies WHERE id = $1
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list, err := scanPolicies(rows)
	if err != nil || len(list) == 0 {
		return nil, fmt.Errorf("policy not found: %s", id)
	}
	return list[0], nil
}

func (s *Store) Create(ctx context.Context, req *CreateRequest) (*Policy, error) {
	em, _ := json.Marshal(req.EventMatcher)
	cm, _ := json.Marshal(req.ContextMatcher)
	im, _ := json.Marshal(req.IncidentMatcher)
	tr, _ := json.Marshal(req.TargetResolver)
	it, _ := json.Marshal(req.InputTemplate)

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	rows, err := s.pool.Query(ctx, `
		INSERT INTO action_policies
		(name, description, enabled, event_matcher, context_matcher, incident_matcher, action_code,
		 target_resolver, input_template, exec_order, stop_on_match, cooldown_sec, dedup_key_template)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING id, name, description, enabled, event_matcher, context_matcher, incident_matcher,
		          action_code, target_resolver, input_template, conditions,
		          exec_order, stop_on_match, cooldown_sec, dedup_key_template, created_by, created_at, updated_at
	`, req.Name, req.Description, enabled, em, cm, im, req.ActionCode, tr, it,
		req.ExecOrder, req.StopOnMatch, req.CooldownSec, req.DedupKeyTemplate,
	)
	if err != nil {
		return nil, fmt.Errorf("create policy: %w", err)
	}
	defer rows.Close()
	list, err := scanPolicies(rows)
	if err != nil || len(list) == 0 {
		return nil, fmt.Errorf("create policy: scan failed")
	}
	return list[0], nil
}

func (s *Store) Update(ctx context.Context, id string, req *UpdateRequest) (*Policy, error) {
	em, _ := json.Marshal(req.EventMatcher)
	cm, _ := json.Marshal(req.ContextMatcher)
	tr, _ := json.Marshal(req.TargetResolver)
	it, _ := json.Marshal(req.InputTemplate)

	rows, err := s.pool.Query(ctx, `
		UPDATE action_policies SET
			name              = COALESCE($2, name),
			description       = COALESCE($3, description),
			enabled           = COALESCE($4, enabled),
			event_matcher     = CASE WHEN $5::jsonb IS NOT NULL THEN $5::jsonb ELSE event_matcher END,
			context_matcher   = CASE WHEN $6::jsonb IS NOT NULL THEN $6::jsonb ELSE context_matcher END,
			target_resolver   = CASE WHEN $7::jsonb IS NOT NULL THEN $7::jsonb ELSE target_resolver END,
			input_template    = CASE WHEN $8::jsonb IS NOT NULL THEN $8::jsonb ELSE input_template END,
			exec_order        = COALESCE($9, exec_order),
			stop_on_match     = COALESCE($10, stop_on_match),
			cooldown_sec      = COALESCE($11, cooldown_sec),
			dedup_key_template= COALESCE($12, dedup_key_template),
			updated_at        = NOW()
		WHERE id = $1
		RETURNING id, name, description, enabled, event_matcher, context_matcher, incident_matcher,
		          action_code, target_resolver, input_template, conditions,
		          exec_order, stop_on_match, cooldown_sec, dedup_key_template, created_by, created_at, updated_at
	`, id, req.Name, req.Description, req.Enabled,
		nullableRaw(req.EventMatcher, em), nullableRaw(req.ContextMatcher, cm),
		nullableRaw(req.TargetResolver, tr), nullableRaw(req.InputTemplate, it),
		req.ExecOrder, req.StopOnMatch, req.CooldownSec, req.DedupKeyTemplate,
	)
	if err != nil {
		return nil, fmt.Errorf("update policy: %w", err)
	}
	defer rows.Close()
	list, err := scanPolicies(rows)
	if err != nil || len(list) == 0 {
		return nil, fmt.Errorf("policy not found: %s", id)
	}
	return list[0], nil
}

func (s *Store) Delete(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM action_policies WHERE id = $1`, id)
	return err
}

func (s *Store) ListDefinitions(ctx context.Context) ([]*Definition, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, action_code, name, description, action_group, target_type,
		       input_schema, output_schema, timeout_sec, retry_policy, is_async, enabled, created_at, updated_at
		FROM action_definitions ORDER BY action_group, action_code
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*Definition
	for rows.Next() {
		d := &Definition{}
		var is, os, rp []byte
		if err := rows.Scan(&d.ID, &d.ActionCode, &d.Name, &d.Description, &d.ActionGroup, &d.TargetType,
			&is, &os, &d.TimeoutSec, &rp, &d.IsAsync, &d.Enabled, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal(is, &d.InputSchema)
		json.Unmarshal(os, &d.OutputSchema)
		json.Unmarshal(rp, &d.RetryPolicy)
		list = append(list, d)
	}
	return list, nil
}

func scanPolicies(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]*Policy, error) {
	var list []*Policy
	for rows.Next() {
		p := &Policy{}
		var em, cm, im, tr, it, cond []byte
		if err := rows.Scan(
			&p.ID, &p.Name, &p.Description, &p.Enabled,
			&em, &cm, &im,
			&p.ActionCode, &tr, &it, &cond,
			&p.ExecOrder, &p.StopOnMatch, &p.CooldownSec,
			&p.DedupKeyTemplate, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		json.Unmarshal(em, &p.EventMatcher)
		json.Unmarshal(cm, &p.ContextMatcher)
		json.Unmarshal(im, &p.IncidentMatcher)
		json.Unmarshal(tr, &p.TargetResolver)
		json.Unmarshal(it, &p.InputTemplate)
		json.Unmarshal(cond, &p.Conditions)
		list = append(list, p)
	}
	return list, rows.Err()
}

func nullableRaw(m map[string]any, raw []byte) interface{} {
	if m == nil {
		return nil
	}
	return raw
}
