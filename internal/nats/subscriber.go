// Package nats handles subscriptions from other services.
// When psim-device-hub completes a command, it publishes the result to
// "dh.command.result.{correlation_id}" where correlation_id = action_executions.id.
// psim-core subscribes here and updates the execution record + creates evidence_artifact.
package nats

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/bevo/psim-core/internal/artifact"
	"github.com/jackc/pgx/v5/pgxpool"
	natsgo "github.com/nats-io/nats.go"
)

// CommandResult is the message device-hub publishes on completion.
type CommandResult struct {
	CommandID     string         `json:"command_id"`
	CorrelationID string         `json:"correlation_id"` // action_executions.id
	Action        string         `json:"action"`
	Success       bool           `json:"success"`
	ErrorMessage  string         `json:"error_message,omitempty"`
	ArtifactURI   string         `json:"artifact_uri,omitempty"`
	ArtifactType  string         `json:"artifact_type,omitempty"`
	MimeType      string         `json:"mime_type,omitempty"`
	Payload       map[string]any `json:"payload,omitempty"`
	DurationMs    int            `json:"duration_ms"`
}

// Subscriber sets up psim-core NATS subscriptions.
type Subscriber struct {
	nc            *natsgo.Conn
	pool          *pgxpool.Pool
	artifactStore *artifact.Store
}

func NewSubscriber(nc *natsgo.Conn, pool *pgxpool.Pool, artifactStore *artifact.Store) *Subscriber {
	return &Subscriber{nc: nc, pool: pool, artifactStore: artifactStore}
}

func (s *Subscriber) Start() error {
	if s.nc == nil {
		slog.Warn("nats subscriber: NATS not connected")
		return nil
	}

	// Subscribe to all device-hub command results
	_, err := s.nc.Subscribe("dh.command.result.*", func(msg *natsgo.Msg) {
		var result CommandResult
		if err := json.Unmarshal(msg.Data, &result); err != nil {
			return
		}
		go s.handleCommandResult(context.Background(), &result)
	})
	if err != nil {
		return err
	}

	slog.Info("nats: subscribed to dh.command.result.*")
	return nil
}

func (s *Subscriber) handleCommandResult(ctx context.Context, result *CommandResult) {
	if result.CorrelationID == "" {
		return
	}

	now := time.Now()
	status := "success"
	if !result.Success {
		status = "failed"
	}

	resultJSON, _ := json.Marshal(result.Payload)
	errMsgPtr := (*string)(nil)
	if result.ErrorMessage != "" {
		errMsgPtr = &result.ErrorMessage
	}

	// Update action_executions record
	_, err := s.pool.Exec(ctx, `
		UPDATE action_executions SET
			status         = $2,
			result_payload = $3,
			error_message  = $4,
			finished_at    = $5,
			duration_ms    = $6
		WHERE id = $1 AND status IN ('pending','running')
	`, result.CorrelationID, status, resultJSON, errMsgPtr, now, result.DurationMs)
	if err != nil {
		slog.Warn("nats: update action_execution failed",
			"correlation_id", result.CorrelationID, "error", err)
		return
	}

	// Create evidence artifact if action produced one
	if result.Success && result.ArtifactURI != "" {
		// Fetch event_id and incident_id from the execution record
		var eventID, incidentID *string
		s.pool.QueryRow(ctx,
			`SELECT event_id, incident_id FROM action_executions WHERE id=$1`,
			result.CorrelationID,
		).Scan(&eventID, &incidentID)

		corrID := result.CorrelationID
		_, artErr := s.artifactStore.Create(ctx, &artifact.CreateRequest{
			EventID:         eventID,
			IncidentID:      incidentID,
			ExecutionID:     &corrID,
			ArtifactType:    result.ArtifactType,
			StorageURI:      &result.ArtifactURI,
			MimeType:        &result.MimeType,
			RetentionPolicy: "medium",
		})
		if artErr != nil {
			slog.Warn("nats: create artifact failed", "error", artErr)
		}
	}

	slog.Info("nats: command result applied",
		"correlation_id", result.CorrelationID,
		"action", result.Action,
		"success", result.Success,
		"duration_ms", result.DurationMs,
	)
}
