package activity

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Activity is a single event in the incident audit trail.
//
// Types:
//
//	system        — auto-created by psim-core (e.g. "Incident created by system")
//	status_change — status transition (open → acknowledged → resolved)
//	comment       — operator note
//	assignment    — assigned/reassigned to an operator
//	alert_sent    — notification sent to contacts
type Activity struct {
	ID         string         `json:"id"`
	IncidentID string         `json:"incident_id"`
	Type       string         `json:"type"`
	Actor      string         `json:"actor"`
	Content    string         `json:"content"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

type CreateRequest struct {
	Type     string         `json:"type"`
	Actor    string         `json:"actor"`
	Content  string         `json:"content"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) List(ctx context.Context, incidentID string) ([]Activity, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, incident_id, type, actor, content,
		       COALESCE(metadata,'{}')::text, created_at
		FROM incident_activities
		WHERE incident_id = $1
		ORDER BY created_at ASC`, incidentID)
	if err != nil {
		return nil, fmt.Errorf("list activities: %w", err)
	}
	defer rows.Close()

	var out []Activity
	for rows.Next() {
		var a Activity
		var metaJSON string
		if err := rows.Scan(&a.ID, &a.IncidentID, &a.Type, &a.Actor,
			&a.Content, &metaJSON, &a.CreatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(metaJSON), &a.Metadata)
		out = append(out, a)
	}
	return out, nil
}

func (s *Store) GetByID(ctx context.Context, id string) (*Activity, error) {
	var a Activity
	var metaJSON string
	err := s.pool.QueryRow(ctx, `
		SELECT id, incident_id, type, actor, content,
		       COALESCE(metadata,'{}')::text, created_at
		FROM incident_activities WHERE id = $1`, id,
	).Scan(&a.ID, &a.IncidentID, &a.Type, &a.Actor, &a.Content, &metaJSON, &a.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get activity: %w", err)
	}
	json.Unmarshal([]byte(metaJSON), &a.Metadata)
	return &a, nil
}

// Update edits a comment's content. Only type=comment can be mutated.
func (s *Store) Update(ctx context.Context, id, content string) (*Activity, error) {
	// Mark as edited in metadata
	res, err := s.pool.Exec(ctx, `
		UPDATE incident_activities
		SET content  = $1,
		    metadata = COALESCE(metadata,'{}') ||
		               jsonb_build_object(
		                 'edited',    true,
		                 'edited_at', NOW()::text
		               )
		WHERE id = $2 AND type = 'comment'`, content, id)
	if err != nil {
		return nil, fmt.Errorf("update activity: %w", err)
	}
	if res.RowsAffected() == 0 {
		return nil, fmt.Errorf("comment not found or immutable (only user comments can be edited)")
	}
	return s.GetByID(ctx, id)
}

// Delete removes a user comment. System-generated activities are immutable.
func (s *Store) Delete(ctx context.Context, id string) error {
	res, err := s.pool.Exec(ctx,
		`DELETE FROM incident_activities WHERE id = $1 AND type = 'comment'`, id)
	if err != nil {
		return fmt.Errorf("delete activity: %w", err)
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("comment not found or immutable")
	}
	return nil
}

// Search uses the tsvector index to find activities matching a keyword.
func (s *Store) Search(ctx context.Context, incidentID, query string) ([]Activity, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, incident_id, type, actor, content,
		       COALESCE(metadata,'{}')::text, created_at
		FROM incident_activities
		WHERE incident_id = $1
		  AND search_vec @@ plainto_tsquery('simple', $2)
		ORDER BY created_at ASC`, incidentID, query)
	if err != nil {
		return nil, fmt.Errorf("search activities: %w", err)
	}
	defer rows.Close()
	var out []Activity
	for rows.Next() {
		var a Activity
		var metaJSON string
		if err := rows.Scan(&a.ID, &a.IncidentID, &a.Type, &a.Actor,
			&a.Content, &metaJSON, &a.CreatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(metaJSON), &a.Metadata)
		out = append(out, a)
	}
	return out, nil
}

func (s *Store) Create(ctx context.Context, incidentID string, req *CreateRequest) (*Activity, error) {
	if req.Actor == "" {
		req.Actor = "system"
	}
	if req.Type == "" {
		req.Type = "system"
	}
	metaJSON, _ := json.Marshal(req.Metadata)

	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO incident_activities (incident_id, type, actor, content, metadata)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		incidentID, req.Type, req.Actor, req.Content, metaJSON,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("create activity: %w", err)
	}

	return s.GetByID(ctx, id)
}
