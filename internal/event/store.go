package event

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func (s *Store) Insert(ctx context.Context, req *IngestRequest) (*Event, error) {
	ts := time.Now().UTC()
	if req.Timestamp != "" {
		if parsed, err := time.Parse(time.RFC3339, req.Timestamp); err == nil {
			ts = parsed
		}
	}

	payloadJSON, _ := json.Marshal(req.Payload)
	metaJSON, _ := json.Marshal(req.Metadata)

	deviceID := req.DeviceID
	if deviceID != nil && *deviceID == "" {
		deviceID = nil
	}
	siteID := req.SiteID
	if siteID != nil && *siteID == "" {
		siteID = nil
	}

	var locSQL *string
	if req.Location != nil {
		v := fmt.Sprintf("SRID=4326;POINT(%f %f)", req.Location.Lon, req.Location.Lat)
		locSQL = &v
	}

	evt := &Event{}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO events (event_type, source, severity, device_id, site_id, location, payload, metadata, timestamp)
		VALUES ($1, $2, $3, $4, $5, ST_GeogFromText($6), $7, $8, $9)
		RETURNING id, event_type, source, severity, device_id, site_id, payload, metadata, timestamp, created_at
	`, req.EventType, req.Source, req.Severity, deviceID, siteID, locSQL,
		payloadJSON, metaJSON, ts,
	).Scan(&evt.ID, &evt.EventType, &evt.Source, &evt.Severity, &evt.DeviceID, &evt.SiteID,
		&payloadJSON, &metaJSON, &evt.Timestamp, &evt.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert event: %w", err)
	}
	json.Unmarshal(payloadJSON, &evt.Payload)
	json.Unmarshal(metaJSON, &evt.Metadata)
	if req.Location != nil {
		evt.Location = req.Location
	}
	return evt, nil
}

func (s *Store) InsertBatch(ctx context.Context, reqs []IngestRequest) ([]*Event, error) {
	results := make([]*Event, 0, len(reqs))
	for i := range reqs {
		evt, err := s.Insert(ctx, &reqs[i])
		if err != nil {
			return results, fmt.Errorf("batch insert [%d]: %w", i, err)
		}
		results = append(results, evt)
	}
	return results, nil
}

func (s *Store) Query(ctx context.Context, q *EventQuery) ([]Event, int, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 || q.PageSize > 100 {
		q.PageSize = 20
	}

	where := "WHERE 1=1"
	args := []any{}
	n := 0

	if q.EventType != "" {
		n++
		// Trailing "." means prefix match (e.g. "sensor." → sensor.pm25_alert, sensor.reading)
		if strings.HasSuffix(q.EventType, ".") {
			where += fmt.Sprintf(" AND event_type LIKE $%d", n)
			args = append(args, q.EventType+"%")
		} else {
			where += fmt.Sprintf(" AND event_type = $%d", n)
			args = append(args, q.EventType)
		}
	}
	if q.Source != "" {
		n++
		where += fmt.Sprintf(" AND source = $%d", n)
		args = append(args, q.Source)
	}
	if q.Severity != "" {
		n++
		where += fmt.Sprintf(" AND severity = $%d", n)
		args = append(args, q.Severity)
	}
	if q.DeviceID != "" {
		n++
		where += fmt.Sprintf(" AND device_id = $%d", n)
		args = append(args, q.DeviceID)
	}
	if q.SiteID != "" {
		n++
		where += fmt.Sprintf(" AND site_id = $%d", n)
		args = append(args, q.SiteID)
	}
	if q.From != "" {
		n++
		where += fmt.Sprintf(" AND timestamp >= $%d", n)
		args = append(args, q.From)
	}
	if q.To != "" {
		n++
		where += fmt.Sprintf(" AND timestamp <= $%d", n)
		args = append(args, q.To)
	}

	var total int
	countArgs := make([]any, len(args))
	copy(countArgs, args)
	s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM events "+where, countArgs...).Scan(&total)

	offset := (q.Page - 1) * q.PageSize
	n++
	limitArg := fmt.Sprintf(" ORDER BY timestamp DESC LIMIT $%d", n)
	args = append(args, q.PageSize)
	n++
	limitArg += fmt.Sprintf(" OFFSET $%d", n)
	args = append(args, offset)

	rows, err := s.pool.Query(ctx, `
		SELECT id, event_type, source, severity, device_id, site_id, payload, metadata, timestamp, created_at
		FROM events `+where+limitArg, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var events []Event
	for rows.Next() {
		var e Event
		var payloadJSON, metaJSON []byte
		if err := rows.Scan(&e.ID, &e.EventType, &e.Source, &e.Severity, &e.DeviceID, &e.SiteID,
			&payloadJSON, &metaJSON, &e.Timestamp, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		json.Unmarshal(payloadJSON, &e.Payload)
		json.Unmarshal(metaJSON, &e.Metadata)
		events = append(events, e)
	}
	return events, total, nil
}

func (s *Store) GetByID(ctx context.Context, id string) (*Event, error) {
	var e Event
	var payloadJSON, metaJSON []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, event_type, source, severity, device_id, site_id, payload, metadata, timestamp, created_at
		FROM events WHERE id = $1
	`, id).Scan(&e.ID, &e.EventType, &e.Source, &e.Severity, &e.DeviceID, &e.SiteID,
		&payloadJSON, &metaJSON, &e.Timestamp, &e.CreatedAt)
	if err != nil {
		return nil, err
	}
	json.Unmarshal(payloadJSON, &e.Payload)
	json.Unmarshal(metaJSON, &e.Metadata)
	return &e, nil
}
