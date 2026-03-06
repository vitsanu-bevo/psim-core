package device

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Device struct {
	ID        string     `json:"id"`
	SiteID    *string    `json:"site_id,omitempty"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	Type      string     `json:"type"`
	Protocol  *string    `json:"protocol,omitempty"`
	Status    string     `json:"status"`
	Zone      *string    `json:"zone,omitempty"`
	Floor     *string    `json:"floor,omitempty"`
	IPAddress *string    `json:"ip_address,omitempty"`
	Config    any        `json:"config,omitempty"`
	Metadata  any        `json:"metadata,omitempty"`
	LastSeen  *time.Time `json:"last_seen,omitempty"`
	IsActive  bool       `json:"is_active"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type CreateRequest struct {
	SiteID    *string `json:"site_id,omitempty"`
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	Protocol  *string `json:"protocol,omitempty"`
	Zone      *string `json:"zone,omitempty"`
	Floor     *string `json:"floor,omitempty"`
	IPAddress *string `json:"ip_address,omitempty"`
	Config    any     `json:"config,omitempty"`
	Metadata  any     `json:"metadata,omitempty"`
}

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) List(ctx context.Context, deviceType, status, siteID string, page, pageSize int) ([]Device, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	where := "WHERE is_active = true"
	args := []any{}
	n := 0
	if deviceType != "" {
		n++
		where += fmt.Sprintf(" AND type = $%d", n)
		args = append(args, deviceType)
	}
	if status != "" {
		n++
		where += fmt.Sprintf(" AND status = $%d", n)
		args = append(args, status)
	}
	if siteID != "" {
		n++
		where += fmt.Sprintf(" AND site_id = $%d", n)
		args = append(args, siteID)
	}

	var total int
	cArgs := make([]any, len(args))
	copy(cArgs, args)
	s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM devices "+where, cArgs...).Scan(&total)

	n++
	args = append(args, pageSize)
	n++
	args = append(args, (page-1)*pageSize)

	query := fmt.Sprintf(`SELECT id, site_id, code, name, type, protocol, status, zone, floor, ip_address,
		config, metadata, last_seen, is_active, created_at, updated_at
		FROM devices %s ORDER BY name LIMIT $%d OFFSET $%d`, where, n-1, n)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var devices []Device
	for rows.Next() {
		var d Device
		var cfgJSON, metaJSON []byte
		if err := rows.Scan(&d.ID, &d.SiteID, &d.Code, &d.Name, &d.Type, &d.Protocol, &d.Status,
			&d.Zone, &d.Floor, &d.IPAddress, &cfgJSON, &metaJSON,
			&d.LastSeen, &d.IsActive, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, 0, err
		}
		json.Unmarshal(cfgJSON, &d.Config)
		json.Unmarshal(metaJSON, &d.Metadata)
		devices = append(devices, d)
	}
	return devices, total, nil
}

func (s *Store) Create(ctx context.Context, req *CreateRequest) (*Device, error) {
	cfgJSON, _ := json.Marshal(req.Config)
	metaJSON, _ := json.Marshal(req.Metadata)

	d := &Device{}
	var cJSON, mJSON []byte
	err := s.pool.QueryRow(ctx, `
		INSERT INTO devices (site_id, code, name, type, protocol, zone, floor, ip_address, config, metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, site_id, code, name, type, protocol, status, zone, floor, ip_address,
		          config, metadata, last_seen, is_active, created_at, updated_at
	`, req.SiteID, req.Code, req.Name, req.Type, req.Protocol, req.Zone, req.Floor,
		req.IPAddress, cfgJSON, metaJSON,
	).Scan(&d.ID, &d.SiteID, &d.Code, &d.Name, &d.Type, &d.Protocol, &d.Status,
		&d.Zone, &d.Floor, &d.IPAddress, &cJSON, &mJSON,
		&d.LastSeen, &d.IsActive, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("create device: %w", err)
	}
	json.Unmarshal(cJSON, &d.Config)
	json.Unmarshal(mJSON, &d.Metadata)
	return d, nil
}
