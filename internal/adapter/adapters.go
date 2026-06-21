package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// DeviceHubAdapter routes ALL device actions through psim-device-hub.
// psim-core never calls cameras, access panels, or sensors directly.
// The hub resolves the driver and executes the command.
//
// Entity types handled: camera, device, door, alarm_zone, access_panel,
//                       sensor, nvr, face_reader, barrier
//
// Supported action codes (forwarded to hub, hub decides if driver can handle):
//   capture_snapshot, record_video_clip, fetch_device_status,
//   ptz_move, ptz_preset, ptz_stop, get_stream_url,
//   lock_door, unlock_door, arm_zone, disarm_zone, activate_siren,
//   face_search, get_telemetry, reboot, send_webhook, run_ai_analysis
type DeviceHubAdapter struct {
	hubBaseURL string
	httpClient *http.Client
}

func NewDeviceHubAdapter(hubBaseURL string) *DeviceHubAdapter {
	return &DeviceHubAdapter{
		hubBaseURL: strings.TrimRight(hubBaseURL, "/"),
		httpClient: &http.Client{
			Timeout: 60 * time.Second, // generous — some actions like record_clip are async
			Transport: &http.Transport{
				MaxIdleConns:        50,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

// deviceEntityTypes maps entity types that this adapter handles.
var deviceEntityTypes = map[string]bool{
	"camera":        true,
	"device":        true,
	"door":          true,
	"alarm_zone":    true,
	"access_panel":  true,
	"sensor":        true,
	"nvr":           true,
	"face_reader":   true,
	"barrier":       true,
}

func (a *DeviceHubAdapter) CanHandle(actionCode, entityType string) bool {
	return deviceEntityTypes[entityType]
}

// Execute dispatches the action to psim-device-hub and waits for the result.
// For async actions (record_video_clip, run_ai_analysis), it returns immediately
// with the command ID in Payload — the result arrives via NATS subscription
// and is reconciled by the action engine.
func (a *DeviceHubAdapter) Execute(ctx context.Context, p *Params) (*Result, error) {
	// Map psim-core action codes to device-hub action names
	hubAction := mapActionCode(p.ActionCode)

	// Build request payload
	reqBody := map[string]any{
		"params":         p.Input,
		"source":         "psim_core",
		"priority":       50,
		"timeout_sec":    30,
	}
	if p.CorrelationID != "" {
		reqBody["correlation_id"] = p.CorrelationID
	}
	if t := actionTimeout(hubAction); t > 0 {
		reqBody["timeout_sec"] = t
	}

	// Use device code (entity_key) to route to correct device
	url := fmt.Sprintf("%s/api/v1/devices/by-code/%s/commands/%s",
		a.hubBaseURL, p.EntityKey, hubAction)

	bodyBytes, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return &Result{Success: false, ErrorMessage: err.Error()}, nil
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return &Result{
			Success:      false,
			ErrorMessage: fmt.Sprintf("device-hub unreachable: %v", err),
		}, nil
	}
	defer resp.Body.Close()

	var hubResp map[string]any
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	json.Unmarshal(body, &hubResp)

	if resp.StatusCode >= 400 {
		errMsg, _ := hubResp["error"].(string)
		if errMsg == "" {
			errMsg = fmt.Sprintf("hub returned HTTP %d", resp.StatusCode)
		}
		return &Result{Success: false, ErrorMessage: errMsg, Payload: hubResp}, nil
	}

	// Extract command ID and any inline result
	cmdID, _ := hubResp["id"].(string)
	cmdStatus, _ := hubResp["status"].(string)

	// If command was completed synchronously (some drivers do this)
	if cmdStatus == "success" {
		return extractInlineResult(hubResp), nil
	}

	slog.Debug("device-hub: command submitted",
		"cmd_id", cmdID,
		"action", hubAction,
		"entity", p.EntityKey,
		"status", cmdStatus,
	)

	// Command accepted — async result will arrive via NATS
	return &Result{
		Success: true,
		Payload: map[string]any{
			"command_id": cmdID,
			"action":     hubAction,
			"entity_key": p.EntityKey,
			"async":      true,
			"status":     cmdStatus,
		},
	}, nil
}

// WebhookAdapter handles send_webhook action: POST event data to an external URL.
// Still implemented locally — doesn't need device-hub.
type WebhookAdapter struct {
	httpClient *http.Client
}

func NewWebhookAdapter() *WebhookAdapter {
	return &WebhookAdapter{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (a *WebhookAdapter) CanHandle(actionCode, entityType string) bool {
	return actionCode == "send_webhook"
}

func (a *WebhookAdapter) Execute(ctx context.Context, p *Params) (*Result, error) {
	webhookURL, _ := p.Input["url"].(string)
	if webhookURL == "" {
		return &Result{Success: false, ErrorMessage: "send_webhook requires input.url"}, nil
	}
	payload := map[string]any{
		"event":    p.EventPayload,
		"entity":   map[string]any{"key": p.EntityKey, "type": p.EntityType},
		"metadata": p.Input,
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(b))
	if err != nil {
		return &Result{Success: false, ErrorMessage: err.Error()}, nil
	}
	req.Header.Set("Content-Type", "application/json")
	if secret, ok := p.Input["secret"].(string); ok {
		req.Header.Set("X-Webhook-Secret", secret)
	}
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return &Result{Success: false, ErrorMessage: err.Error()}, nil
	}
	resp.Body.Close()
	return &Result{
		Success: resp.StatusCode < 400,
		Payload: map[string]any{"http_status": resp.StatusCode},
	}, nil
}

// NoteAdapter handles create_incident_note — pure in-memory logic, no device.
type NoteAdapter struct{}

func NewNoteAdapter() *NoteAdapter { return &NoteAdapter{} }

func (a *NoteAdapter) CanHandle(actionCode, entityType string) bool {
	return actionCode == "create_incident_note"
}

func (a *NoteAdapter) Execute(_ context.Context, p *Params) (*Result, error) {
	content, _ := p.Input["content"].(string)
	if content == "" {
		content = fmt.Sprintf("Auto-note: %s executed for %s/%s", p.ActionCode, p.EntityType, p.EntityKey)
	}
	return &Result{
		Success: true,
		Payload: map[string]any{"type": "system", "content": content},
	}, nil
}

// Registry manages all registered adapters.
type Registry struct {
	adapters []Adapter
}

func NewRegistry() *Registry { return &Registry{} }

func (r *Registry) Register(a Adapter) { r.adapters = append(r.adapters, a) }

func (r *Registry) Find(actionCode, entityType string) Adapter {
	for _, a := range r.adapters {
		if a.CanHandle(actionCode, entityType) {
			return a
		}
	}
	return nil
}

// ─── Action code mapping ─────────────────────────────────────────────────────

// mapActionCode translates psim-core action codes to device-hub action names.
// Both sides use the same naming convention so this is mostly identity,
// but provides a clean translation point for future divergence.
func mapActionCode(psimAction string) string {
	m := map[string]string{
		"capture_snapshot":     "snapshot",
		"record_video_clip":    "record_clip",
		"fetch_device_status":  "get_status",
		"get_stream_url":       "get_stream_url",
		"ptz_move":             "ptz_move",
		"ptz_preset":           "ptz_preset",
		"ptz_stop":             "ptz_stop",
		"lock_door":            "lock_door",
		"unlock_door":          "unlock_door",
		"arm_zone":             "arm_zone",
		"disarm_zone":          "disarm_zone",
		"activate_siren":       "arm_zone",   // alarm zones
		"face_search":          "face_search",
		"get_telemetry":        "get_telemetry",
		"reboot":               "reboot",
		"run_ai_analysis":      "run_ai_analysis",
	}
	if mapped, ok := m[psimAction]; ok {
		return mapped
	}
	return psimAction // pass through as-is
}

// actionTimeout returns the appropriate timeout_sec for an action.
func actionTimeout(action string) int {
	switch action {
	case "record_clip":
		return 120 // async, generous timeout
	case "run_ai_analysis":
		return 180
	case "snapshot":
		return 15
	case "get_status", "get_telemetry":
		return 10
	case "ptz_move", "ptz_preset", "ptz_stop":
		return 5
	default:
		return 30
	}
}

// extractInlineResult parses a synchronous command result from hub response.
func extractInlineResult(hubResp map[string]any) *Result {
	result, _ := hubResp["result"].(map[string]any)
	if result == nil {
		return &Result{Success: true, Payload: hubResp}
	}
	artifactURI, _ := result["artifact_uri"].(string)
	artifactType, _ := result["artifact_type"].(string)
	mimeType, _ := result["mime_type"].(string)
	return &Result{
		Success:      true,
		ArtifactURI:  artifactURI,
		ArtifactType: artifactType,
		MimeType:     mimeType,
		Payload:      result,
	}
}
