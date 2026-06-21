package device

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Capabilities mirrors the capability flags synced from psim-device-hub.
// Frontend uses this to decide which action buttons to show per device.
type Capabilities struct {
	Snapshot   bool `json:"snapshot"`
	Recording  bool `json:"recording"`
	PTZ        bool `json:"ptz"`
	Audio      bool `json:"audio"`
	Events     bool `json:"events"`
	Face       bool `json:"face"`
	Analytics  bool `json:"analytics"`
	LockUnlock bool `json:"lock_unlock"`
	ArmDisarm  bool `json:"arm_disarm"`
	Reboot     bool `json:"reboot"`
	Telemetry  bool `json:"telemetry"`
}

type Device struct {
	ID        string        `json:"id"`
	SiteID    *string       `json:"site_id,omitempty"`
	Code      string        `json:"code"`
	Name      string        `json:"name"`
	Type      string        `json:"type"`
	Protocol  *string       `json:"protocol,omitempty"`
	Status    string        `json:"status"`
	Zone      *string       `json:"zone,omitempty"`
	Floor     *string       `json:"floor,omitempty"`
	IPAddress *string       `json:"ip_address,omitempty"`
	Config    any           `json:"config,omitempty"`
	Metadata  any           `json:"metadata,omitempty"`
	LastSeen  *time.Time    `json:"last_seen,omitempty"`
	IsActive  bool          `json:"is_active"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`

	// Integration fields (added in migration 028)
	IntegrationRef *string      `json:"integration_ref,omitempty"` // dh_devices.id
	HubDriver      *string      `json:"hub_driver,omitempty"`
	HubSyncedAt    *time.Time   `json:"hub_synced_at,omitempty"`
	Capabilities   Capabilities `json:"capabilities"`
	StreamSlug     *string      `json:"stream_slug,omitempty"`
	StreamingID    *string      `json:"streaming_id,omitempty"`
}

type CreateRequest struct {
	SiteID         *string        `json:"site_id,omitempty"`
	Code           string         `json:"code"`
	Name           string         `json:"name"`
	Type           string         `json:"type"`
	Protocol       *string        `json:"protocol,omitempty"`
	Zone           *string        `json:"zone,omitempty"`
	Floor          *string        `json:"floor,omitempty"`
	IPAddress      *string        `json:"ip_address,omitempty"`
	Config         any            `json:"config,omitempty"`
	Metadata       any            `json:"metadata,omitempty"`
	IntegrationRef *string        `json:"integration_ref,omitempty"`
	HubDriver      *string        `json:"hub_driver,omitempty"`
	Capabilities   *Capabilities  `json:"capabilities,omitempty"`
	StreamSlug     *string        `json:"stream_slug,omitempty"`
	StreamingID    *string        `json:"streaming_id,omitempty"`
}

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

const selectCols = `
	id, site_id, code, name, type, protocol, status, zone, floor, ip_address,
	config, metadata, last_seen, is_active, created_at, updated_at,
	integration_ref, hub_driver, hub_synced_at, capabilities, stream_slug, streaming_id`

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

	query := fmt.Sprintf(`SELECT %s FROM devices %s ORDER BY name LIMIT $%d OFFSET $%d`,
		selectCols, where, n-1, n)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var devices []Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, 0, err
		}
		devices = append(devices, *d)
	}
	return devices, total, nil
}

func (s *Store) GetByID(ctx context.Context, id string) (*Device, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+selectCols+` FROM devices WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if rows.Next() {
		return scanDevice(rows)
	}
	return nil, fmt.Errorf("device not found: %s", id)
}

func (s *Store) Create(ctx context.Context, req *CreateRequest) (*Device, error) {
	cfgJSON, _ := json.Marshal(req.Config)
	metaJSON, _ := json.Marshal(req.Metadata)

	cap := Capabilities{Events: true}
	if req.Capabilities != nil {
		cap = *req.Capabilities
	}
	capJSON, _ := json.Marshal(cap)

	d := &Device{}
	rows, err := s.pool.Query(ctx, `
		INSERT INTO devices
		(site_id, code, name, type, protocol, zone, floor, ip_address, config, metadata,
		 integration_ref, hub_driver, capabilities, stream_slug, streaming_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		RETURNING `+selectCols,
		req.SiteID, req.Code, req.Name, req.Type, req.Protocol,
		req.Zone, req.Floor, req.IPAddress, cfgJSON, metaJSON,
		req.IntegrationRef, req.HubDriver, capJSON, req.StreamSlug, req.StreamingID,
	)
	if err != nil {
		return nil, fmt.Errorf("create device: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		d, err = scanDevice(rows)
		return d, err
	}
	return nil, fmt.Errorf("create device: no row returned")
}

// SyncCapabilities updates a device's capabilities from psim-device-hub.
// Called after the hub responds with capability data.
func (s *Store) SyncCapabilities(ctx context.Context, deviceCode string, caps *Capabilities, integrationRef, hubDriver *string) error {
	capJSON, _ := json.Marshal(caps)
	_, err := s.pool.Exec(ctx, `
		UPDATE devices SET
			capabilities    = $2,
			integration_ref = COALESCE($3, integration_ref),
			hub_driver      = COALESCE($4, hub_driver),
			hub_synced_at   = NOW(),
			updated_at      = NOW()
		WHERE code = $1
	`, deviceCode, capJSON, integrationRef, hubDriver)
	return err
}

func scanDevice(rows interface{ Scan(...any) error }) (*Device, error) {
	d := &Device{}
	var cfgJSON, metaJSON, capJSON []byte
	if err := rows.Scan(
		&d.ID, &d.SiteID, &d.Code, &d.Name, &d.Type, &d.Protocol, &d.Status,
		&d.Zone, &d.Floor, &d.IPAddress,
		&cfgJSON, &metaJSON, &d.LastSeen, &d.IsActive, &d.CreatedAt, &d.UpdatedAt,
		&d.IntegrationRef, &d.HubDriver, &d.HubSyncedAt, &capJSON,
		&d.StreamSlug, &d.StreamingID,
	); err != nil {
		return nil, err
	}
	json.Unmarshal(cfgJSON, &d.Config)
	json.Unmarshal(metaJSON, &d.Metadata)
	json.Unmarshal(capJSON, &d.Capabilities)
	return d, nil
}
