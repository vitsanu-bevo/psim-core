package alarm

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AlarmZone struct {
	ID            string     `json:"id"`
	SiteID        *string    `json:"site_id,omitempty"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	Status        string     `json:"status"`
	Floor         *string    `json:"floor,omitempty"`
	Sensors       int        `json:"sensors"`
	Config        any        `json:"config,omitempty"`
	Metadata      any        `json:"metadata,omitempty"`
	LastTriggered *time.Time `json:"last_triggered,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) List(ctx context.Context, status string) ([]AlarmZone, error) {
	where := "WHERE 1=1"
	args := []any{}
	if status != "" {
		where += " AND status = $1"
		args = append(args, status)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, site_id, code, name, type, status, floor, sensors, config, metadata,
		       last_triggered, created_at, updated_at
		FROM alarm_zones `+where+` ORDER BY name`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var zones []AlarmZone
	for rows.Next() {
		var z AlarmZone
		var cfgJSON, metaJSON []byte
		if err := rows.Scan(&z.ID, &z.SiteID, &z.Code, &z.Name, &z.Type, &z.Status, &z.Floor,
			&z.Sensors, &cfgJSON, &metaJSON, &z.LastTriggered, &z.CreatedAt, &z.UpdatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal(cfgJSON, &z.Config)
		json.Unmarshal(metaJSON, &z.Metadata)
		zones = append(zones, z)
	}
	return zones, nil
}

func (s *Store) SetStatus(ctx context.Context, id, status string) (*AlarmZone, error) {
	_, err := s.pool.Exec(ctx, `UPDATE alarm_zones SET status = $1, updated_at = NOW() WHERE id = $2`, status, id)
	if err != nil {
		return nil, fmt.Errorf("update alarm zone: %w", err)
	}
	z := &AlarmZone{}
	var cfgJSON, metaJSON []byte
	err = s.pool.QueryRow(ctx, `
		SELECT id, site_id, code, name, type, status, floor, sensors, config, metadata,
		       last_triggered, created_at, updated_at
		FROM alarm_zones WHERE id = $1`, id,
	).Scan(&z.ID, &z.SiteID, &z.Code, &z.Name, &z.Type, &z.Status, &z.Floor,
		&z.Sensors, &cfgJSON, &metaJSON, &z.LastTriggered, &z.CreatedAt, &z.UpdatedAt)
	if err != nil {
		return nil, err
	}
	json.Unmarshal(cfgJSON, &z.Config)
	json.Unmarshal(metaJSON, &z.Metadata)
	return z, nil
}
