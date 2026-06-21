package artifact

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Create(ctx context.Context, req *CreateRequest) (*Artifact, error) {
	meta, _ := json.Marshal(req.Metadata)
	retention := req.RetentionPolicy
	if retention == "" {
		retention = "medium"
	}

	a := &Artifact{}
	var metaRaw []byte
	err := s.pool.QueryRow(ctx, `
		INSERT INTO evidence_artifacts
		(event_id, incident_id, execution_id, artifact_type, entity_id,
		 storage_uri, mime_type, title, summary, metadata, retention_policy)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id, event_id, incident_id, execution_id, artifact_type, entity_id,
		          storage_uri, mime_type, title, summary, metadata, captured_at, retention_policy, created_at
	`, req.EventID, req.IncidentID, req.ExecutionID, req.ArtifactType, req.EntityID,
		req.StorageURI, req.MimeType, req.Title, req.Summary, meta, retention,
	).Scan(&a.ID, &a.EventID, &a.IncidentID, &a.ExecutionID, &a.ArtifactType, &a.EntityID,
		&a.StorageURI, &a.MimeType, &a.Title, &a.Summary, &metaRaw, &a.CapturedAt, &a.RetentionPolicy, &a.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create artifact: %w", err)
	}
	json.Unmarshal(metaRaw, &a.Metadata)
	return a, nil
}

func (s *Store) ListByEvent(ctx context.Context, eventID string) ([]*Artifact, error) {
	return s.listWhere(ctx, "event_id = $1", eventID)
}

func (s *Store) ListByIncident(ctx context.Context, incidentID string) ([]*Artifact, error) {
	return s.listWhere(ctx, "incident_id = $1", incidentID)
}

func (s *Store) listWhere(ctx context.Context, cond string, arg any) ([]*Artifact, error) {
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, event_id, incident_id, execution_id, artifact_type, entity_id,
		       storage_uri, mime_type, title, summary, metadata, captured_at, retention_policy, created_at
		FROM evidence_artifacts WHERE %s ORDER BY captured_at DESC
	`, cond), arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*Artifact
	for rows.Next() {
		a := &Artifact{}
		var metaRaw []byte
		if err := rows.Scan(&a.ID, &a.EventID, &a.IncidentID, &a.ExecutionID, &a.ArtifactType, &a.EntityID,
			&a.StorageURI, &a.MimeType, &a.Title, &a.Summary, &metaRaw, &a.CapturedAt, &a.RetentionPolicy, &a.CreatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal(metaRaw, &a.Metadata)
		list = append(list, a)
	}
	return list, nil
}
