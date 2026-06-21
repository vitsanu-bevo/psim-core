package binding

import "time"

// Binding represents a resolved relationship between an event and an entity.
type Binding struct {
	ID          string         `json:"id"`
	EventID     string         `json:"event_id"`
	EntityID    string         `json:"entity_id"`
	BindingType string         `json:"binding_type"`
	Confidence  float64        `json:"confidence"`
	Source      string         `json:"source"`
	Metadata    map[string]any `json:"metadata"`
	CreatedAt   time.Time      `json:"created_at"`
}

// BindingWithEntity includes the resolved entity details.
type BindingWithEntity struct {
	Binding
	EntityType  string         `json:"entity_type"`
	EntityKey   string         `json:"entity_key"`
	DisplayName *string        `json:"display_name,omitempty"`
	EntityMeta  map[string]any `json:"entity_metadata"`
}

// BindingType constants
const (
	BindingSourceDevice  = "source_device"
	BindingSourceCamera  = "source_camera"
	BindingRelatedCamera = "related_camera"
	BindingRelatedDevice = "related_device"
	BindingRelatedSite   = "related_site"
	BindingRelatedZone   = "related_zone"
	BindingSubjectEntity = "subject_entity"
	BindingDerivedEntity = "derived_entity"
	BindingManualOverride = "manual_override"
)

// BindingSource constants
const (
	SourceRule   = "rule"
	SourceLookup = "lookup"
	SourceAI     = "ai"
	SourceManual = "manual"
)
