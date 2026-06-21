package artifact

import "time"

type Artifact struct {
	ID              string         `json:"id"`
	EventID         *string        `json:"event_id,omitempty"`
	IncidentID      *string        `json:"incident_id,omitempty"`
	ExecutionID     *string        `json:"execution_id,omitempty"`
	ArtifactType    string         `json:"artifact_type"`
	EntityID        *string        `json:"entity_id,omitempty"`
	StorageURI      *string        `json:"storage_uri,omitempty"`
	MimeType        *string        `json:"mime_type,omitempty"`
	Title           *string        `json:"title,omitempty"`
	Summary         *string        `json:"summary,omitempty"`
	Metadata        map[string]any `json:"metadata"`
	CapturedAt      time.Time      `json:"captured_at"`
	RetentionPolicy string         `json:"retention_policy"`
	CreatedAt       time.Time      `json:"created_at"`
}

type CreateRequest struct {
	EventID         *string        `json:"event_id,omitempty"`
	IncidentID      *string        `json:"incident_id,omitempty"`
	ExecutionID     *string        `json:"execution_id,omitempty"`
	ArtifactType    string         `json:"artifact_type"`
	EntityID        *string        `json:"entity_id,omitempty"`
	StorageURI      *string        `json:"storage_uri,omitempty"`
	MimeType        *string        `json:"mime_type,omitempty"`
	Title           *string        `json:"title,omitempty"`
	Summary         *string        `json:"summary,omitempty"`
	Metadata        map[string]any `json:"metadata,omitempty"`
	RetentionPolicy string         `json:"retention_policy,omitempty"`
}
