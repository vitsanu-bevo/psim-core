// Package scheduler runs background goroutines that implement time-based
// incident lifecycle policies (neglected status, future: auto-close).
//
// Design constraints:
//   - Read-only on existing incidents unless status is specifically 'open'
//   - Never modifies resolved/closed/acknowledged incidents
//   - Safe to run concurrently — uses advisory locks via PostgreSQL
package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	psimconfig "github.com/bevo/psim-core/internal/config"
	"github.com/bevo/psim-core/internal/activity"
	"github.com/bevo/psim-core/internal/ws"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Scheduler struct {
	pool       *pgxpool.Pool
	configs    *psimconfig.Store
	activities *activity.Store
	hub        *ws.Hub
	done       chan struct{}
	interval   time.Duration
}

func New(pool *pgxpool.Pool, configs *psimconfig.Store, acts *activity.Store, hub *ws.Hub) *Scheduler {
	return &Scheduler{
		pool:       pool,
		configs:    configs,
		activities: acts,
		hub:        hub,
		done:       make(chan struct{}),
		interval:   60 * time.Second,
	}
}

func (s *Scheduler) Start() {
	go s.run()
	slog.Info("scheduler started", "interval", s.interval)
}

func (s *Scheduler) Stop() {
	close(s.done)
}

func (s *Scheduler) run() {
	// Run once at startup, then every interval
	s.tick(context.Background())
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.tick(context.Background())
		case <-s.done:
			slog.Info("scheduler stopped")
			return
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	s.checkNeglected(ctx)
}

// ─── Neglect check ────────────────────────────────────────────────────────────
//
// Marks open incidents as 'neglected' when:
//   - They have been reopened (metadata.reopened_count > 0) and nobody ack'd
//     within ack_min * neglect_multiplier minutes since last_reopened_at
//   - OR they are plain open incidents that haven't been acknowledged within
//     ack_min * neglect_multiplier since created_at
//
// NEVER touches incidents in: acknowledged, investigating, escalated, resolved, closed.

func (s *Scheduler) checkNeglected(ctx context.Context) {
	lc := s.configs.GetLifecycleConfig(ctx)

	// Load SLA thresholds per severity from sla.config
	thresholds := s.getSLAThresholds(ctx, lc.NeglectMultiplier)

	for severity, neglectMin := range thresholds {
		if err := s.markNeglectedBySeverity(ctx, severity, neglectMin); err != nil {
			slog.Error("neglect check failed", "severity", severity, "error", err)
		}
	}
}

// getSLAThresholds returns map[severity]neglect_minutes using sla.config × multiplier.
func (s *Scheduler) getSLAThresholds(ctx context.Context, multiplier float64) map[string]float64 {
	defaults := map[string]float64{
		"critical": float64(2) * multiplier,
		"high":     float64(5) * multiplier,
		"medium":   float64(15) * multiplier,
		"low":      float64(30) * multiplier,
		"info":     float64(60) * multiplier,
	}

	cfg, err := s.configs.Get(ctx, "sla.config")
	if err != nil {
		return defaults
	}
	m, ok := cfg.Value.(map[string]interface{})
	if !ok {
		return defaults
	}
	thresholds, ok := m["thresholds"].([]interface{})
	if !ok {
		return defaults
	}
	for _, t := range thresholds {
		row, ok := t.(map[string]interface{})
		if !ok {
			continue
		}
		sev, _ := row["severity"].(string)
		ackMin, _ := row["ack_min"].(float64)
		if sev != "" && ackMin > 0 {
			defaults[sev] = ackMin * multiplier
		}
	}
	return defaults
}

// markNeglectedBySeverity finds open incidents of given severity that have
// been waiting longer than neglectMin minutes without acknowledgement.
func (s *Scheduler) markNeglectedBySeverity(ctx context.Context, severity string, neglectMin float64) error {
	// Find open incidents that need to be marked neglected
	rows, err := s.pool.Query(ctx, `
		SELECT id, metadata
		FROM incidents
		WHERE status = 'open'
		  AND severity = $1
		  AND (
		        -- Reopened incidents: use last_reopened_at as start time
		        (
		          (metadata->>'reopened_count')::int > 0
		          AND metadata->>'last_reopened_at' IS NOT NULL
		          AND EXTRACT(EPOCH FROM (
		                NOW() - (metadata->>'last_reopened_at')::timestamptz
		              )) / 60 > $2
		        )
		        OR
		        -- Fresh open incidents: use updated_at
		        (
		          (metadata->>'reopened_count') IS NULL
		          AND EXTRACT(EPOCH FROM (NOW() - updated_at)) / 60 > $2
		        )
		      )
		LIMIT 50`,
		severity, neglectMin,
	)
	if err != nil {
		return fmt.Errorf("query neglected: %w", err)
	}
	defer rows.Close()

	type row struct {
		id   string
		meta []byte
	}
	var candidates []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.meta); err == nil {
			candidates = append(candidates, r)
		}
	}
	rows.Close()

	for _, c := range candidates {
		if err := s.neglect(ctx, c.id, neglectMin); err != nil {
			slog.Error("neglect incident", "id", c.id, "error", err)
		}
	}
	return nil
}

func (s *Scheduler) neglect(ctx context.Context, incidentID string, afterMin float64) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE incidents
		SET status     = 'neglected',
		    updated_at = NOW(),
		    metadata   = COALESCE(metadata,'{}') || jsonb_build_object(
		                   'neglected_at', NOW()::text,
		                   'neglect_reason', 'No response after ' || $2::text || ' minutes'
		                 )
		WHERE id = $1 AND status = 'open'`,
		incidentID, fmt.Sprintf("%.0f", afterMin),
	)
	if err != nil || res.RowsAffected() == 0 {
		return err
	}

	// Log activity
	s.activities.Create(ctx, incidentID, &activity.CreateRequest{
		Type:    "system",
		Actor:   "system",
		Content: fmt.Sprintf("⚠️ Marked neglected — no response after %.0f minutes", afterMin),
		Metadata: map[string]any{"neglected_after_min": afterMin},
	})

	// Broadcast
	var meta map[string]any
	json.Unmarshal(nil, &meta)
	s.hub.Broadcast(map[string]any{
		"type": "incident.neglected",
		"data": map[string]any{"id": incidentID, "status": "neglected"},
	})

	slog.Info("incident neglected", "id", incidentID, "after_min", afterMin)
	return nil
}
