package incident

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Rich query with computed fields — the heart of "DB lean, API compute"
const richSelect = `
SELECT i.id, i.title, i.description, i.severity, i.status, i.source,
       i.site_id, i.device_id, i.assignee, i.tags,
       i.payload, i.metadata,
       i.sla_deadline, i.sla_breached,
       -- Computed: SLA clock (time remaining)
       CASE WHEN i.sla_deadline IS NOT NULL AND i.status NOT IN ('resolved','closed')
            THEN TO_CHAR(GREATEST(i.sla_deadline - NOW(), INTERVAL '0'), 'HH24:MI:SS')
            ELSE NULL END AS sla_clock,
       -- Computed: Age since creation
       TO_CHAR(NOW() - i.created_at, 'HH24:MI:SS') AS age,
       -- Computed: Lat/Lng from PostGIS
       ST_Y(i.location::geometry) AS lat,
       ST_X(i.location::geometry) AS lng,
       -- Joined: Device info
       d.code AS device_code, d.name AS device_name, d.type AS device_type,
       i.resolved_at, i.closed_at, i.created_at, i.updated_at
FROM incidents i
LEFT JOIN devices d ON d.id = i.device_id`

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func (s *Store) Create(ctx context.Context, req *CreateRequest) (*Incident, error) {
	payloadJSON, _ := json.Marshal(req.Payload)

	var locSQL *string
	if req.Lat != nil && req.Lng != nil {
		v := fmt.Sprintf("SRID=4326;POINT(%f %f)", *req.Lng, *req.Lat)
		locSQL = &v
	}

	var slaDeadline *time.Time
	if req.SLAMinutes != nil && *req.SLAMinutes > 0 {
		t := time.Now().UTC().Add(time.Duration(*req.SLAMinutes) * time.Minute)
		slaDeadline = &t
	}

	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO incidents (title, description, severity, source, site_id, device_id,
		                       location, assignee, tags, payload, sla_deadline)
		VALUES ($1, $2, $3, $4, $5, $6, ST_GeogFromText($7), $8, $9, $10, $11)
		RETURNING id
	`, req.Title, req.Description, req.Severity, req.Source, req.SiteID, req.DeviceID,
		locSQL, req.Assignee, req.Tags, payloadJSON, slaDeadline,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("create incident: %w", err)
	}

	return s.GetByID(ctx, id)
}

func (s *Store) List(ctx context.Context, status, severity string, page, pageSize int) ([]Incident, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	where := "WHERE 1=1"
	args := []any{}
	n := 0
	if status != "" {
		n++
		where += fmt.Sprintf(" AND i.status = $%d", n)
		args = append(args, status)
	}
	if severity != "" {
		n++
		where += fmt.Sprintf(" AND i.severity = $%d", n)
		args = append(args, severity)
	}

	var total int
	cArgs := make([]any, len(args))
	copy(cArgs, args)
	s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM incidents i "+where, cArgs...).Scan(&total)

	n++
	args = append(args, pageSize)
	n++
	args = append(args, (page-1)*pageSize)
	query := fmt.Sprintf("%s %s ORDER BY i.created_at DESC LIMIT $%d OFFSET $%d", richSelect, where, n-1, n)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	return scanIncidents(rows, total)
}

func (s *Store) GetByID(ctx context.Context, id string) (*Incident, error) {
	row := s.pool.QueryRow(ctx, richSelect+" WHERE i.id = $1", id)
	inc, err := scanOneIncident(row)
	if err != nil {
		return nil, err
	}
	return inc, nil
}

func (s *Store) Update(ctx context.Context, id string, req *UpdateRequest) (*Incident, error) {
	sets := ""
	args := []any{}
	n := 0

	if req.Title != nil {
		n++
		sets += fmt.Sprintf("title = $%d, ", n)
		args = append(args, *req.Title)
	}
	if req.Description != nil {
		n++
		sets += fmt.Sprintf("description = $%d, ", n)
		args = append(args, *req.Description)
	}
	if req.Severity != nil {
		n++
		sets += fmt.Sprintf("severity = $%d, ", n)
		args = append(args, *req.Severity)
	}
	if req.Status != nil {
		n++
		sets += fmt.Sprintf("status = $%d, ", n)
		args = append(args, *req.Status)
		if *req.Status == "resolved" {
			now := time.Now().UTC()
			n++
			sets += fmt.Sprintf("resolved_at = $%d, ", n)
			args = append(args, now)
		} else if *req.Status == "closed" {
			now := time.Now().UTC()
			n++
			sets += fmt.Sprintf("closed_at = $%d, ", n)
			args = append(args, now)
		}
	}
	if req.Assignee != nil {
		n++
		sets += fmt.Sprintf("assignee = $%d, ", n)
		args = append(args, *req.Assignee)
	}

	if n == 0 {
		return s.GetByID(ctx, id)
	}

	sets += "updated_at = NOW()"
	n++
	args = append(args, id)

	query := fmt.Sprintf("UPDATE incidents SET %s WHERE id = $%d", sets, n)
	_, err := s.pool.Exec(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("update incident: %w", err)
	}
	return s.GetByID(ctx, id)
}

// scanOneIncident scans a single row from the rich query
func scanOneIncident(row pgx.Row) (*Incident, error) {
	var inc Incident
	var pJSON, mJSON []byte
	err := row.Scan(
		&inc.ID, &inc.Title, &inc.Description, &inc.Severity, &inc.Status, &inc.Source,
		&inc.SiteID, &inc.DeviceID, &inc.Assignee, &inc.Tags,
		&pJSON, &mJSON,
		&inc.SLADeadline, &inc.SLABreached,
		&inc.SLAClock, &inc.Age, &inc.Lat, &inc.Lng,
		&inc.DeviceCode, &inc.DeviceName, &inc.DeviceType,
		&inc.ResolvedAt, &inc.ClosedAt, &inc.CreatedAt, &inc.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	json.Unmarshal(pJSON, &inc.Payload)
	json.Unmarshal(mJSON, &inc.Metadata)
	return &inc, nil
}

// scanIncidents scans multiple rows
func scanIncidents(rows pgx.Rows, total int) ([]Incident, int, error) {
	var incidents []Incident
	for rows.Next() {
		inc, err := scanOneIncident(rows)
		if err != nil {
			return nil, 0, err
		}
		incidents = append(incidents, *inc)
	}
	return incidents, total, nil
}

// ─── Reopen ───────────────────────────────────────────────────────────────────

// FindReopenTarget finds the most-recently resolved/closed incident that matches:
//  1. Same device_id (if provided) — highest precision
//  2. Same event_type prefix match against incident tags
//
// Only considers incidents resolved within windowHours.
// Returns nil (no error) when nothing matches.
func (s *Store) FindReopenTarget(ctx context.Context, deviceID *string, eventType string, windowHours int) (*Incident, error) {
	row := s.pool.QueryRow(ctx, richSelect+`
		WHERE i.status IN ('resolved','closed')
		  AND i.resolved_at > NOW() - ($1 * INTERVAL '1 hour')
		  AND (
		        ($2::uuid IS NOT NULL AND i.device_id = $2::uuid)
		     OR EXISTS (
		          SELECT 1 FROM unnest(i.tags) t
		          WHERE $3 LIKE t || '%'
		             OR t LIKE $3 || '%'
		        )
		      )
		ORDER BY i.resolved_at DESC
		LIMIT 1`,
		windowHours, deviceID, eventType,
	)
	inc, err := scanOneIncident(row)
	if err != nil {
		return nil, nil // not found → treat as no candidate
	}
	return inc, nil
}

// Reopen transitions a resolved/closed incident back to 'open' and stamps
// metadata with reopen tracking fields.
func (s *Store) Reopen(ctx context.Context, id, eventType, source string) (*Incident, error) {
	_, err := s.pool.Exec(ctx, `
		UPDATE incidents
		SET status     = 'open',
		    resolved_at = NULL,
		    updated_at = NOW(),
		    metadata   = COALESCE(metadata,'{}') || jsonb_build_object(
		                   'reopened_count',    COALESCE((metadata->>'reopened_count')::int, 0) + 1,
		                   'last_reopened_at',  NOW()::text,
		                   'last_reopen_event', $2,
		                   'last_reopen_source', $3
		                 )
		WHERE id = $1
		  AND status IN ('resolved','closed')`, id, eventType, source)
	if err != nil {
		return nil, fmt.Errorf("reopen incident: %w", err)
	}
	return s.GetByID(ctx, id)
}
