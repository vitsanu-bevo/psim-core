package eventrule

import "time"

// EventRule defines a pattern-based rule that triggers an action when
// an incoming event matches the rule's event_type prefix.
//
// Supported actions: create_incident, escalate, notify
//
// The event_type field supports two match styles:
//   - Prefix match: "alarm." matches "alarm.fire", "alarm.triggered", etc.
//   - Exact match:  "camera.offline" matches only that exact type
//
// Optional severity filter: set Severities to restrict which severity levels
// trigger this rule. Empty slice = all severities match.
type EventRule struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	EventType    string         `json:"event_type"`            // pattern used for matching
	MatchMode    string         `json:"match_mode"`            // "prefix" | "exact"
	Severities   []string       `json:"severities"`            // [] = all; e.g. ["critical","high"]
	Conditions   map[string]any `json:"conditions,omitempty"`  // raw JSONB (internal use)
	Action       string         `json:"action"`                // create_incident | escalate | notify
	ActionConfig map[string]any `json:"action_config,omitempty"`
	IsActive     bool           `json:"is_active"`
	Priority     int            `json:"priority"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

type CreateRequest struct {
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	EventType    string         `json:"event_type"`
	MatchMode    string         `json:"match_mode,omitempty"` // default: "prefix"
	Severities   []string       `json:"severities,omitempty"` // [] = all severities
	Conditions   map[string]any `json:"conditions,omitempty"`
	Action       string         `json:"action,omitempty"` // default: "create_incident"
	ActionConfig map[string]any `json:"action_config,omitempty"`
	IsActive     *bool          `json:"is_active,omitempty"`
	Priority     int            `json:"priority,omitempty"`
}

type UpdateRequest struct {
	Name         *string        `json:"name,omitempty"`
	Description  *string        `json:"description,omitempty"`
	EventType    *string        `json:"event_type,omitempty"`
	MatchMode    *string        `json:"match_mode,omitempty"`
	Severities   []string       `json:"severities,omitempty"` // send [] to clear (all severities)
	SetSeverities bool          `json:"set_severities"`       // must be true to actually write Severities (allows clearing to [])
	Conditions   map[string]any `json:"conditions,omitempty"`
	Action       *string        `json:"action,omitempty"`
	ActionConfig map[string]any `json:"action_config,omitempty"`
	IsActive     *bool          `json:"is_active,omitempty"`
	Priority     *int           `json:"priority,omitempty"`
}
