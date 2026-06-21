package actionpolicy

import "time"

// Policy defines a config-driven rule: event + context → execute action.
type Policy struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	Description      string         `json:"description,omitempty"`
	Enabled          bool           `json:"enabled"`
	EventMatcher     map[string]any `json:"event_matcher"`
	ContextMatcher   map[string]any `json:"context_matcher"`
	IncidentMatcher  map[string]any `json:"incident_matcher"`
	ActionCode       string         `json:"action_code"`
	TargetResolver   map[string]any `json:"target_resolver"`
	InputTemplate    map[string]any `json:"input_template"`
	Conditions       map[string]any `json:"conditions"`
	ExecOrder        int            `json:"exec_order"`
	StopOnMatch      bool           `json:"stop_on_match"`
	CooldownSec      int            `json:"cooldown_sec"`
	DedupKeyTemplate *string        `json:"dedup_key_template,omitempty"`
	CreatedBy        *string        `json:"created_by,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
}

// Definition is the action catalog entry.
type Definition struct {
	ID           string         `json:"id"`
	ActionCode   string         `json:"action_code"`
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	ActionGroup  string         `json:"action_group"`
	TargetType   string         `json:"target_type"`
	InputSchema  map[string]any `json:"input_schema"`
	OutputSchema map[string]any `json:"output_schema"`
	TimeoutSec   int            `json:"timeout_sec"`
	RetryPolicy  map[string]any `json:"retry_policy"`
	IsAsync      bool           `json:"is_async"`
	Enabled      bool           `json:"enabled"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

type CreateRequest struct {
	Name             string         `json:"name"`
	Description      string         `json:"description,omitempty"`
	Enabled          *bool          `json:"enabled,omitempty"`
	EventMatcher     map[string]any `json:"event_matcher"`
	ContextMatcher   map[string]any `json:"context_matcher,omitempty"`
	IncidentMatcher  map[string]any `json:"incident_matcher,omitempty"`
	ActionCode       string         `json:"action_code"`
	TargetResolver   map[string]any `json:"target_resolver,omitempty"`
	InputTemplate    map[string]any `json:"input_template,omitempty"`
	ExecOrder        int            `json:"exec_order,omitempty"`
	StopOnMatch      bool           `json:"stop_on_match,omitempty"`
	CooldownSec      int            `json:"cooldown_sec,omitempty"`
	DedupKeyTemplate *string        `json:"dedup_key_template,omitempty"`
}

type UpdateRequest struct {
	Name             *string        `json:"name,omitempty"`
	Description      *string        `json:"description,omitempty"`
	Enabled          *bool          `json:"enabled,omitempty"`
	EventMatcher     map[string]any `json:"event_matcher,omitempty"`
	ContextMatcher   map[string]any `json:"context_matcher,omitempty"`
	InputTemplate    map[string]any `json:"input_template,omitempty"`
	TargetResolver   map[string]any `json:"target_resolver,omitempty"`
	ExecOrder        *int           `json:"exec_order,omitempty"`
	StopOnMatch      *bool          `json:"stop_on_match,omitempty"`
	CooldownSec      *int           `json:"cooldown_sec,omitempty"`
	DedupKeyTemplate *string        `json:"dedup_key_template,omitempty"`
}
