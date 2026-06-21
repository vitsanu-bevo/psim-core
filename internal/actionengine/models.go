package actionengine

import "time"

// Execution represents a single action execution record.
type Execution struct {
	ID             string         `json:"id"`
	EventID        string         `json:"event_id"`
	IncidentID     *string        `json:"incident_id,omitempty"`
	PolicyID       *string        `json:"policy_id,omitempty"`
	ActionCode     string         `json:"action_code"`
	TargetEntityID *string        `json:"target_entity_id,omitempty"`
	Status         string         `json:"status"`
	RequestPayload map[string]any `json:"request_payload"`
	ResultPayload  map[string]any `json:"result_payload,omitempty"`
	ErrorMessage   *string        `json:"error_message,omitempty"`
	DedupKey       *string        `json:"dedup_key,omitempty"`
	StartedAt      *time.Time     `json:"started_at,omitempty"`
	FinishedAt     *time.Time     `json:"finished_at,omitempty"`
	DurationMs     *int           `json:"duration_ms,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
}
