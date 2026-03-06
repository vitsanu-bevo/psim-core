package plan

import "time"

// PlanFile holds metadata for an uploaded file attached to a plan.
type PlanFile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Size       int64  `json:"size"`
	MimeType   string `json:"mime_type"`
	UploadedAt string `json:"uploaded_at"`
}

// TimelineStep is one step in the response timeline.
// is_ai_trigger marks steps that an AI agent should execute automatically (future).
type TimelineStep struct {
	Order       int    `json:"order"`
	Time        string `json:"time"`   // e.g. "T+0min", "T+5min"
	Action      string `json:"action"`
	Role        string `json:"role,omitempty"`
	IsAITrigger bool   `json:"is_ai_trigger"`
}

type Plan struct {
	ID             string         `json:"id"`
	Title          string         `json:"title"`
	Category       string         `json:"category"`
	Description    string         `json:"description,omitempty"`
	ContentMD      string         `json:"content_md,omitempty"`
	Files          []PlanFile     `json:"files"`
	Timeline       []TimelineStep `json:"timeline"`
	Triggers       []Trigger      `json:"triggers"` // loaded by handler when needed
	ContactIDs     []string       `json:"contact_ids"`
	AIContext      string         `json:"ai_context,omitempty"`
	AIInstructions string         `json:"ai_instructions,omitempty"`
	IsDefault      bool           `json:"is_default"`
	IsActive       bool           `json:"is_active"`
	Version        int            `json:"version"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

type CreateRequest struct {
	Title          string         `json:"title"`
	Category       string         `json:"category,omitempty"`
	Description    string         `json:"description,omitempty"`
	ContentMD      string         `json:"content_md,omitempty"`
	Timeline       []TimelineStep `json:"timeline,omitempty"`
	ContactIDs     []string       `json:"contact_ids,omitempty"`
	AIContext      string         `json:"ai_context,omitempty"`
	AIInstructions string         `json:"ai_instructions,omitempty"`
}

type UpdateRequest struct {
	Title          *string        `json:"title,omitempty"`
	Category       *string        `json:"category,omitempty"`
	Description    *string        `json:"description,omitempty"`
	ContentMD      *string        `json:"content_md,omitempty"`
	Files          []PlanFile     `json:"files,omitempty"`
	SetFiles       bool           `json:"set_files"`
	Timeline       []TimelineStep `json:"timeline,omitempty"`
	SetTimeline    bool           `json:"set_timeline"`
	ContactIDs     []string       `json:"contact_ids,omitempty"`
	SetContactIDs  bool           `json:"set_contact_ids"`
	AIContext      *string        `json:"ai_context,omitempty"`
	AIInstructions *string        `json:"ai_instructions,omitempty"`
	IsActive       *bool          `json:"is_active,omitempty"`
}
