package plan

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Trigger links a plan to an event type that activates it.
// exec_order controls chain order when multiple plans respond to the same event.
type Trigger struct {
	ID         string         `json:"id"`
	PlanID     string         `json:"plan_id"`
	EventType  string         `json:"event_type"`
	MatchMode  string         `json:"match_mode"`
	ExecOrder  int            `json:"exec_order"`
	Conditions map[string]any `json:"conditions,omitempty"`
	IsActive   bool           `json:"is_active"`
	CreatedAt  time.Time      `json:"created_at"`
}

type TriggerCreateRequest struct {
	EventType  string         `json:"event_type"`
	MatchMode  string         `json:"match_mode,omitempty"`
	ExecOrder  int            `json:"exec_order,omitempty"`
	Conditions map[string]any `json:"conditions,omitempty"`
}

type TriggerUpdateRequest struct {
	EventType  *string        `json:"event_type,omitempty"`
	MatchMode  *string        `json:"match_mode,omitempty"`
	ExecOrder  *int           `json:"exec_order,omitempty"`
	Conditions map[string]any `json:"conditions,omitempty"`
	IsActive   *bool          `json:"is_active,omitempty"`
}

type TriggerStore struct{ pool *pgxpool.Pool }

func NewTriggerStore(pool *pgxpool.Pool) *TriggerStore { return &TriggerStore{pool: pool} }

func (s *TriggerStore) List(ctx context.Context, planID string) ([]Trigger, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, plan_id, event_type, match_mode, exec_order,
		       COALESCE(conditions,'{}')::text, is_active, created_at
		FROM plan_triggers WHERE plan_id = $1
		ORDER BY exec_order ASC, created_at ASC`, planID)
	if err != nil {
		return nil, fmt.Errorf("list triggers: %w", err)
	}
	defer rows.Close()
	var out []Trigger
	for rows.Next() {
		t, err := scanTrigger(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// ListByEventType returns active triggers that match eventType via SQL prefix/exact filter.
func (s *TriggerStore) ListByEventType(ctx context.Context, eventType string) ([]Trigger, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, plan_id, event_type, match_mode, exec_order,
		       COALESCE(conditions,'{}')::text, is_active, created_at
		FROM plan_triggers
		WHERE is_active = TRUE
		  AND (
		        (match_mode = 'exact'   AND event_type = $1)
		     OR (match_mode != 'exact'  AND $1 LIKE event_type || '%')
		  )
		ORDER BY exec_order ASC`, eventType)
	if err != nil {
		return nil, fmt.Errorf("list triggers by event: %w", err)
	}
	defer rows.Close()
	var out []Trigger
	for rows.Next() {
		t, err := scanTrigger(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func matchesTrigger(t Trigger, eventType string) bool {
	if t.MatchMode == "exact" {
		return t.EventType == eventType
	}
	// prefix match
	return len(eventType) >= len(t.EventType) &&
		eventType[:len(t.EventType)] == t.EventType
}

func (s *TriggerStore) Create(ctx context.Context, planID string, req *TriggerCreateRequest) (*Trigger, error) {
	if req.MatchMode == "" {
		req.MatchMode = "prefix"
	}
	if req.ExecOrder <= 0 {
		req.ExecOrder = 1
	}
	condJSON, _ := json.Marshal(req.Conditions)

	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO plan_triggers (plan_id, event_type, match_mode, exec_order, conditions)
		VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		planID, req.EventType, req.MatchMode, req.ExecOrder, condJSON,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("create trigger: %w", err)
	}
	return s.getByID(ctx, id)
}

func (s *TriggerStore) Update(ctx context.Context, planID, triggerID string, req *TriggerUpdateRequest) (*Trigger, error) {
	ex, err := s.getByID(ctx, triggerID)
	if err != nil || ex.PlanID != planID {
		return nil, fmt.Errorf("trigger not found")
	}
	if req.EventType != nil { ex.EventType = *req.EventType }
	if req.MatchMode != nil { ex.MatchMode = *req.MatchMode }
	if req.ExecOrder != nil { ex.ExecOrder = *req.ExecOrder }
	if req.IsActive  != nil { ex.IsActive  = *req.IsActive  }
	if req.Conditions != nil { ex.Conditions = req.Conditions }

	condJSON, _ := json.Marshal(ex.Conditions)
	_, err = s.pool.Exec(ctx, `
		UPDATE plan_triggers SET event_type=$1,match_mode=$2,exec_order=$3,conditions=$4,is_active=$5
		WHERE id=$6`,
		ex.EventType, ex.MatchMode, ex.ExecOrder, condJSON, ex.IsActive, triggerID)
	if err != nil {
		return nil, fmt.Errorf("update trigger: %w", err)
	}
	return s.getByID(ctx, triggerID)
}

func (s *TriggerStore) Delete(ctx context.Context, planID, triggerID string) error {
	res, err := s.pool.Exec(ctx,
		`DELETE FROM plan_triggers WHERE id=$1 AND plan_id=$2`, triggerID, planID)
	if err != nil {
		return fmt.Errorf("delete trigger: %w", err)
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("trigger not found")
	}
	return nil
}

func (s *TriggerStore) getByID(ctx context.Context, id string) (*Trigger, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, plan_id, event_type, match_mode, exec_order,
		       COALESCE(conditions,'{}')::text, is_active, created_at
		FROM plan_triggers WHERE id=$1`, id)
	t, err := scanTrigger(row.Scan)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

type scanFnT func(...any) error

func scanTrigger(scan scanFnT) (Trigger, error) {
	var t Trigger
	var condJSON string
	err := scan(&t.ID, &t.PlanID, &t.EventType, &t.MatchMode, &t.ExecOrder,
		&condJSON, &t.IsActive, &t.CreatedAt)
	if err != nil {
		return t, fmt.Errorf("scan trigger: %w", err)
	}
	json.Unmarshal([]byte(condJSON), &t.Conditions)
	if t.Conditions == nil {
		t.Conditions = map[string]any{}
	}
	return t, nil
}
