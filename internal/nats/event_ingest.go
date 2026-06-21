package nats

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/bevo/psim-core/internal/event"
	natsgo "github.com/nats-io/nats.go"
)

// EventIngestor processes normalized events from device-hub.
type EventIngestor interface {
	IngestPipeline(ctx context.Context, req *event.IngestRequest) (*event.Event, error)
}

// HubEvent is the NATS payload published by psim-device-hub forwarder.
type HubEvent struct {
	EventType string         `json:"event_type"`
	Source    string         `json:"source"`
	Severity  string         `json:"severity"`
	DeviceID  *string        `json:"device_id,omitempty"`
	SiteID    *string        `json:"site_id,omitempty"`
	Location  *event.Location `json:"location,omitempty"`
	Payload   map[string]any `json:"payload"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	Timestamp string         `json:"timestamp"`
}

// EventSubscriber ingests psim.events.* messages from device-hub.
type EventSubscriber struct {
	nc      *natsgo.Conn
	ingest  EventIngestor
}

func NewEventSubscriber(nc *natsgo.Conn, ingest EventIngestor) *EventSubscriber {
	return &EventSubscriber{nc: nc, ingest: ingest}
}

func (s *EventSubscriber) Start() error {
	if s.nc == nil || s.ingest == nil {
		return nil
	}

	_, err := s.nc.Subscribe("dh.events.>", func(msg *natsgo.Msg) {
		var hubEvt HubEvent
		if err := json.Unmarshal(msg.Data, &hubEvt); err != nil {
			return
		}
		if hubEvt.EventType == "" {
			return
		}
		if hubEvt.Source == "" {
			hubEvt.Source = "device-hub"
		}
		if hubEvt.DeviceID != nil && *hubEvt.DeviceID == "" {
			hubEvt.DeviceID = nil
		}

		req := &event.IngestRequest{
			EventType: hubEvt.EventType,
			Source:    hubEvt.Source,
			Severity:  hubEvt.Severity,
			DeviceID:  hubEvt.DeviceID,
			SiteID:    hubEvt.SiteID,
			Location:  hubEvt.Location,
			Payload:   hubEvt.Payload,
			Metadata:  hubEvt.Metadata,
			Timestamp: hubEvt.Timestamp,
		}

		if _, err := s.ingest.IngestPipeline(context.Background(), req); err != nil {
			slog.Warn("nats: event ingest failed",
				"type", hubEvt.EventType,
				"error", err,
			)
		}
	})
	if err != nil {
		return err
	}

	slog.Info("nats: subscribed to dh.events.>")
	return nil
}
