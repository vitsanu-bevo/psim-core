package incident

import "time"

// Incident — DB core fields + API-computed fields
type Incident struct {
	// Core (stored in DB)
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Description *string    `json:"description,omitempty"`
	Severity    string     `json:"severity"`
	Status      string     `json:"status"`
	Source      *string    `json:"source,omitempty"`
	SiteID      *string    `json:"site_id,omitempty"`
	DeviceID    *string    `json:"device_id,omitempty"`
	Assignee    *string    `json:"assignee,omitempty"`
	Tags        []string   `json:"tags"`
	Payload     any        `json:"payload,omitempty"`
	Metadata    any        `json:"metadata,omitempty"`
	SLADeadline *time.Time `json:"sla_deadline,omitempty"`
	SLABreached bool       `json:"sla_breached"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
	ClosedAt    *time.Time `json:"closed_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	// Computed by SQL (NOT stored)
	SLAClock   *string  `json:"sla_clock,omitempty"`
	Age        *string  `json:"age,omitempty"`
	Lat        *float64 `json:"lat,omitempty"`
	Lng        *float64 `json:"lng,omitempty"`
	DeviceCode *string  `json:"device_code,omitempty"`
	DeviceName *string  `json:"device_name,omitempty"`
	DeviceType *string  `json:"device_type,omitempty"`
}

type CreateRequest struct {
	Title       string   `json:"title"`
	Description *string  `json:"description,omitempty"`
	Severity    string   `json:"severity"`
	Source      *string  `json:"source,omitempty"`
	SiteID      *string  `json:"site_id,omitempty"`
	DeviceID    *string  `json:"device_id,omitempty"`
	Assignee    *string  `json:"assignee,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Payload     any      `json:"payload,omitempty"`
	Lat         *float64 `json:"lat,omitempty"`
	Lng         *float64 `json:"lng,omitempty"`
	SLAMinutes  *int     `json:"sla_minutes,omitempty"`
}

type UpdateRequest struct {
	Title       *string  `json:"title,omitempty"`
	Description *string  `json:"description,omitempty"`
	Severity    *string  `json:"severity,omitempty"`
	Status      *string  `json:"status,omitempty"`
	Assignee    *string  `json:"assignee,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}
