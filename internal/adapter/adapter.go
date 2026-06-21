// Package adapter defines the driver interface and implementations.
// All adapters call psim-device-hub via HTTP — they never talk to cameras directly.
// This keeps psim-core completely vendor-agnostic.
//
// Command flow:
//   psim-core Action Engine
//     → DeviceHubAdapter.Execute()
//       → POST /api/v1/devices/by-code/{code}/commands/{action}
//         → psim-device-hub selects correct driver
//           → ONVIF/Hikvision/RTSP/MQTT driver executes
//             → result published to NATS dh.command.result.{correlation_id}
//               → psim-core updates action_executions + creates evidence_artifact
package adapter

import "context"

// Result is the standard output from any adapter execution.
type Result struct {
	Success      bool           `json:"success"`
	Payload      map[string]any `json:"payload,omitempty"`
	ArtifactURI  string         `json:"artifact_uri,omitempty"`
	ArtifactType string         `json:"artifact_type,omitempty"`
	MimeType     string         `json:"mime_type,omitempty"`
	ErrorMessage string         `json:"error_message,omitempty"`
}

// Params is the resolved input for an adapter call.
type Params struct {
	EntityKey    string         `json:"entity_key"`
	EntityType   string         `json:"entity_type"`
	EntityMeta   map[string]any `json:"entity_meta,omitempty"`
	ActionCode   string         `json:"action_code"`
	Input        map[string]any `json:"input"`
	EventPayload map[string]any `json:"event_payload,omitempty"`
	// CorrelationID links this execution to action_executions.id
	// so device-hub result can be matched back.
	CorrelationID string `json:"correlation_id,omitempty"`
}

// Adapter is the generic interface all adapters must implement.
type Adapter interface {
	CanHandle(actionCode, entityType string) bool
	Execute(ctx context.Context, p *Params) (*Result, error)
}
