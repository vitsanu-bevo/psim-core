package entity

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

func (s *Store) Create(ctx context.Context, req *CreateRequest) (*Entity, error) {
	meta, _ := json.Marshal(req.Metadata)
	status := req.Status
	if status == "" {
		status = "active"
	}

	e := &Entity{}
	var metaRaw []byte
	err := s.pool.QueryRow(ctx, `
		INSERT INTO resource_entities (entity_type, entity_key, display_name, site_id, metadata, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (entity_type, entity_key) DO UPDATE
			SET display_name = EXCLUDED.display_name,
			    metadata = EXCLUDED.metadata,
			    status = EXCLUDED.status,
			    updated_at = NOW()
		RETURNING id, entity_type, entity_key, display_name, site_id, metadata, status, created_at, updated_at
	`, req.EntityType, req.EntityKey, req.DisplayName, req.SiteID, meta, status,
	).Scan(&e.ID, &e.EntityType, &e.EntityKey, &e.DisplayName, &e.SiteID, &metaRaw, &e.Status, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("create entity: %w", err)
	}
	json.Unmarshal(metaRaw, &e.Metadata)
	return e, nil
}

func (s *Store) Get(ctx context.Context, id string) (*Entity, error) {
	e := &Entity{}
	var metaRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, entity_type, entity_key, display_name, site_id, metadata, status, created_at, updated_at
		FROM resource_entities WHERE id = $1
	`, id).Scan(&e.ID, &e.EntityType, &e.EntityKey, &e.DisplayName, &e.SiteID, &metaRaw, &e.Status, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get entity: %w", err)
	}
	json.Unmarshal(metaRaw, &e.Metadata)
	return e, nil
}

// GetByKey looks up an entity by (entity_type, entity_key) — used by context resolver.
func (s *Store) GetByKey(ctx context.Context, entityType, entityKey string) (*Entity, error) {
	e := &Entity{}
	var metaRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, entity_type, entity_key, display_name, site_id, metadata, status, created_at, updated_at
		FROM resource_entities WHERE entity_type = $1 AND entity_key = $2
	`, entityType, entityKey).Scan(&e.ID, &e.EntityType, &e.EntityKey, &e.DisplayName, &e.SiteID, &metaRaw, &e.Status, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get entity by key (%s/%s): %w", entityType, entityKey, err)
	}
	json.Unmarshal(metaRaw, &e.Metadata)
	return e, nil
}

func (s *Store) Update(ctx context.Context, id string, req *UpdateRequest) (*Entity, error) {
	meta, _ := json.Marshal(req.Metadata)
	e := &Entity{}
	var metaRaw []byte
	err := s.pool.QueryRow(ctx, `
		UPDATE resource_entities SET
			display_name = COALESCE($2, display_name),
			site_id      = COALESCE($3, site_id),
			metadata     = CASE WHEN $4::jsonb IS NOT NULL THEN $4::jsonb ELSE metadata END,
			status       = COALESCE($5, status),
			updated_at   = NOW()
		WHERE id = $1
		RETURNING id, entity_type, entity_key, display_name, site_id, metadata, status, created_at, updated_at
	`, id, req.DisplayName, req.SiteID, nullableJSON(req.Metadata, meta), req.Status,
	).Scan(&e.ID, &e.EntityType, &e.EntityKey, &e.DisplayName, &e.SiteID, &metaRaw, &e.Status, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("update entity: %w", err)
	}
	json.Unmarshal(metaRaw, &e.Metadata)
	return e, nil
}

func (s *Store) Delete(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM resource_entities WHERE id = $1`, id)
	return err
}

func (s *Store) List(ctx context.Context, f *QueryFilter) ([]*Entity, int, error) {
	if f == nil {
		f = &QueryFilter{}
	}
	page := f.Page
	if page < 1 {
		page = 1
	}
	size := f.PageSize
	if size < 1 || size > 200 {
		size = 50
	}
	offset := (page - 1) * size

	rows, err := s.pool.Query(ctx, `
		SELECT id, entity_type, entity_key, display_name, site_id, metadata, status, created_at, updated_at,
		       COUNT(*) OVER() AS total
		FROM resource_entities
		WHERE ($1 = '' OR entity_type = $1)
		  AND ($2 = '' OR entity_key ILIKE '%' || $2 || '%')
		  AND ($3 = '' OR site_id::text = $3)
		  AND ($4 = '' OR status = $4)
		  AND ($5 = '' OR display_name ILIKE '%' || $5 || '%')
		ORDER BY entity_type, display_name
		LIMIT $6 OFFSET $7
	`, f.EntityType, f.EntityKey, f.SiteID, f.Status, f.Search, size, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list entities: %w", err)
	}
	defer rows.Close()

	var list []*Entity
	total := 0
	for rows.Next() {
		e := &Entity{}
		var metaRaw []byte
		if err := rows.Scan(&e.ID, &e.EntityType, &e.EntityKey, &e.DisplayName, &e.SiteID, &metaRaw, &e.Status, &e.CreatedAt, &e.UpdatedAt, &total); err != nil {
			return nil, 0, err
		}
		json.Unmarshal(metaRaw, &e.Metadata)
		list = append(list, e)
	}
	return list, total, nil
}

// LinkedEntities returns all entities linked from src via the given link types.
// If linkTypes is empty, returns all linked entities.
func (s *Store) LinkedEntities(ctx context.Context, srcEntityID string, linkTypes []string) ([]*Entity, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT re.id, re.entity_type, re.entity_key, re.display_name, re.site_id, re.metadata, re.status, re.created_at, re.updated_at
		FROM entity_links el
		JOIN resource_entities re ON re.id = el.dst_entity_id
		WHERE el.src_entity_id = $1
		  AND (cardinality($2::text[]) = 0 OR el.link_type = ANY($2::text[]))
		  AND (el.valid_to IS NULL OR el.valid_to > NOW())
		ORDER BY el.priority DESC, el.created_at
	`, srcEntityID, linkTypes)
	if err != nil {
		return nil, fmt.Errorf("linked entities: %w", err)
	}
	defer rows.Close()

	var list []*Entity
	for rows.Next() {
		e := &Entity{}
		var metaRaw []byte
		if err := rows.Scan(&e.ID, &e.EntityType, &e.EntityKey, &e.DisplayName, &e.SiteID, &metaRaw, &e.Status, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal(metaRaw, &e.Metadata)
		list = append(list, e)
	}
	return list, nil
}

func (s *Store) CreateLink(ctx context.Context, req *CreateLinkRequest) (*Link, error) {
	meta, _ := json.Marshal(req.Metadata)
	l := &Link{}
	var metaRaw []byte
	err := s.pool.QueryRow(ctx, `
		INSERT INTO entity_links (src_entity_id, dst_entity_id, link_type, priority, metadata, valid_from, valid_to)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, src_entity_id, dst_entity_id, link_type, priority, metadata, valid_from, valid_to, created_at
	`, req.SrcEntityID, req.DstEntityID, req.LinkType, req.Priority, meta, req.ValidFrom, req.ValidTo,
	).Scan(&l.ID, &l.SrcEntityID, &l.DstEntityID, &l.LinkType, &l.Priority, &metaRaw, &l.ValidFrom, &l.ValidTo, &l.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create link: %w", err)
	}
	json.Unmarshal(metaRaw, &l.Metadata)
	return l, nil
}

func (s *Store) ListLinks(ctx context.Context, entityID string) ([]*Link, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, src_entity_id, dst_entity_id, link_type, priority, metadata, valid_from, valid_to, created_at
		FROM entity_links
		WHERE src_entity_id = $1 OR dst_entity_id = $1
		ORDER BY created_at DESC
	`, entityID)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}
	defer rows.Close()

	var list []*Link
	for rows.Next() {
		l := &Link{}
		var metaRaw []byte
		if err := rows.Scan(&l.ID, &l.SrcEntityID, &l.DstEntityID, &l.LinkType, &l.Priority, &metaRaw, &l.ValidFrom, &l.ValidTo, &l.CreatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal(metaRaw, &l.Metadata)
		list = append(list, l)
	}
	return list, nil
}

func nullableJSON(m map[string]any, raw []byte) interface{} {
	if m == nil {
		return nil
	}
	return raw
}
