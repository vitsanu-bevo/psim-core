package event

import (
	"time"
)

type Event struct {
	ID        string     `json:"id"`
	EventType string     `json:"event_type"`
	Source    string     `json:"source"`
	Severity  string     `json:"severity,omitempty"`
	DeviceID  *string    `json:"device_id,omitempty"`
	SiteID    *string    `json:"site_id,omitempty"`
	Location  *Location  `json:"location,omitempty"`
	Payload   any        `json:"payload"`
	Metadata  any        `json:"metadata,omitempty"`
	Timestamp time.Time  `json:"timestamp"`
	CreatedAt time.Time  `json:"created_at"`
}

type Location struct {
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Name string  `json:"name,omitempty"`
}

type IngestRequest struct {
	EventType string    `json:"event_type"`
	Source    string    `json:"source"`
	Severity  string    `json:"severity,omitempty"`
	DeviceID  *string   `json:"device_id,omitempty"`
	SiteID    *string   `json:"site_id,omitempty"`
	Location  *Location `json:"location,omitempty"`
	Payload   any       `json:"payload"`
	Metadata  any       `json:"metadata,omitempty"`
	Timestamp string    `json:"timestamp,omitempty"`
}

type BatchIngestRequest struct {
	Events []IngestRequest `json:"events"`
}

type EventQuery struct {
	EventType string `json:"event_type,omitempty"`
	Source    string `json:"source,omitempty"`
	Severity  string `json:"severity,omitempty"`
	DeviceID  string `json:"device_id,omitempty"`
	SiteID    string `json:"site_id,omitempty"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	Page      int    `json:"page,omitempty"`
	PageSize  int    `json:"page_size,omitempty"`
}
