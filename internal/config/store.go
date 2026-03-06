package config

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	Key       string `json:"key"`
	Value     any    `json:"value"`
	UpdatedAt string `json:"updated_at"`
}

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) GetAll(ctx context.Context) ([]Config, error) {
	rows, err := s.pool.Query(ctx, "SELECT key, value, updated_at FROM psim_config ORDER BY key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var configs []Config
	for rows.Next() {
		var c Config
		var valueJSON []byte
		var updatedAt interface{}
		if err := rows.Scan(&c.Key, &valueJSON, &updatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal(valueJSON, &c.Value)
		c.UpdatedAt = fmt.Sprintf("%v", updatedAt)
		configs = append(configs, c)
	}
	return configs, nil
}

func (s *Store) Get(ctx context.Context, key string) (*Config, error) {
	var c Config
	var valueJSON []byte
	var updatedAt interface{}
	err := s.pool.QueryRow(ctx,
		"SELECT key, value, updated_at FROM psim_config WHERE key = $1", key,
	).Scan(&c.Key, &valueJSON, &updatedAt)
	if err != nil {
		return nil, err
	}
	json.Unmarshal(valueJSON, &c.Value)
	c.UpdatedAt = fmt.Sprintf("%v", updatedAt)
	return &c, nil
}

func (s *Store) Upsert(ctx context.Context, key string, value any) (*Config, error) {
	valueJSON, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("marshal value: %w", err)
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO psim_config (key, value, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (key) DO UPDATE SET value = $2, updated_at = NOW()
	`, key, valueJSON)
	if err != nil {
		return nil, fmt.Errorf("upsert config: %w", err)
	}

	return s.Get(ctx, key)
}

// LifecycleConfig holds the event.lifecycle settings.
type LifecycleConfig struct {
	AutoCloseMin      int     `json:"auto_close_min"`
	HideResolvedMin   int     `json:"hide_resolved_min"`
	AutoAckOnAssign   bool    `json:"auto_ack_on_assign"`
	ReopenOnNew       bool    `json:"reopen_on_new"`
	ReopenWindowHours int     `json:"reopen_window_hours"`  // hours after resolve to allow reopen
	NeglectMultiplier float64 `json:"neglect_multiplier"`   // ack_min × multiplier → neglected
	MaxReopenPerEvent int     `json:"max_reopen_per_event"` // cap: 1 reopen per ingest
}

// GetLifecycleConfig reads event.lifecycle from psim_config with safe defaults.
func (s *Store) GetLifecycleConfig(ctx context.Context) LifecycleConfig {
	d := LifecycleConfig{
		AutoCloseMin:      30,
		HideResolvedMin:   30,
		AutoAckOnAssign:   true,
		ReopenOnNew:       false,
		ReopenWindowHours: 24,
		NeglectMultiplier: 1.5,
		MaxReopenPerEvent: 1,
	}
	cfg, err := s.Get(ctx, "event.lifecycle")
	if err != nil {
		return d
	}
	m, ok := cfg.Value.(map[string]interface{})
	if !ok {
		return d
	}
	if v, ok := m["auto_close_min"].(float64);      ok { d.AutoCloseMin      = int(v) }
	if v, ok := m["hide_resolved_min"].(float64);   ok { d.HideResolvedMin   = int(v) }
	if v, ok := m["auto_ack_on_assign"].(bool);     ok { d.AutoAckOnAssign   = v }
	if v, ok := m["reopen_on_new"].(bool);          ok { d.ReopenOnNew       = v }
	if v, ok := m["reopen_window_hours"].(float64); ok { d.ReopenWindowHours = int(v) }
	if v, ok := m["neglect_multiplier"].(float64);  ok { d.NeglectMultiplier = v }
	if v, ok := m["max_reopen_per_event"].(float64);ok { d.MaxReopenPerEvent = int(v) }
	return d
}

// GetSLAMinutes returns the resolve_min for a given severity.
// Priority: sla.config consolidated key → sla.{severity} legacy key → hardcoded defaults.
func (s *Store) GetSLAMinutes(ctx context.Context, severity string) int {
	// 1. Try consolidated sla.config (new format)
	if cfg, err := s.Get(ctx, "sla.config"); err == nil {
		if m, ok := cfg.Value.(map[string]interface{}); ok {
			if thresholds, ok := m["thresholds"].([]interface{}); ok {
				for _, t := range thresholds {
					if row, ok := t.(map[string]interface{}); ok {
						if row["severity"] == severity {
							if v, ok := row["resolve_min"].(float64); ok {
								return int(v)
							}
						}
					}
				}
			}
		}
	}

	// 2. Fall back to legacy per-key format (sla.critical, sla.high, …)
	if cfg, err := s.Get(ctx, "sla."+severity); err == nil {
		if m, ok := cfg.Value.(map[string]interface{}); ok {
			if v, ok := m["resolve_min"].(float64); ok {
				return int(v)
			}
		}
	}

	// 3. Hardcoded defaults
	switch severity {
	case "critical":
		return 15
	case "high":
		return 60
	case "medium":
		return 240
	case "info":
		return 1440
	default:
		return 480
	}
}

// ─── Assignment Groups ────────────────────────────────────────────────────────

// AssignmentGroup defines a named pool of operators for incident assignment.
// It maps to an auth-service role (all users with that role are in the pool).
type AssignmentGroup struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Role        string `json:"role"`     // auth-service role code
	Strategy    string `json:"strategy"` // "round_robin" | "first_available"
}

// AssignmentRule links an event pattern to a group (and optional severity filter).
type AssignmentRule struct {
	Match          string   `json:"match"`            // "prefix" | "exact"
	EventType      string   `json:"event_type"`       // pattern
	GroupID        string   `json:"group_id"`         // links to AssignmentGroup.ID
	SeverityFilter []string `json:"severity_filter"`  // [] = all severities
	// Legacy: direct role (kept for backward compat)
	Role     string `json:"role,omitempty"`
	Strategy string `json:"strategy,omitempty"`
}

type AssignmentConfig struct {
	Rules          []AssignmentRule  `json:"rules"`
	DefaultGroup   string            `json:"default_group"`
	DefaultRole    string            `json:"default_role"`    // legacy
	DefaultStrategy string           `json:"default_strategy"`
}

type AssignmentGroupsConfig struct {
	Groups []AssignmentGroup `json:"groups"`
}

// GetAssignmentGroups reads assignment_groups from psim_config.
func (s *Store) GetAssignmentGroups(ctx context.Context) AssignmentGroupsConfig {
	d := AssignmentGroupsConfig{Groups: []AssignmentGroup{}}
	cfg, err := s.Get(ctx, "assignment_groups")
	if err != nil {
		return d
	}
	m, ok := cfg.Value.(map[string]interface{})
	if !ok {
		return d
	}
	b, _ := json.Marshal(m)
	json.Unmarshal(b, &d)
	return d
}

// GetAssignmentConfig reads assignment_rules from psim_config.
func (s *Store) GetAssignmentConfig(ctx context.Context) AssignmentConfig {
	d := AssignmentConfig{DefaultGroup: "operators", DefaultRole: "operator", DefaultStrategy: "round_robin"}
	cfg, err := s.Get(ctx, "assignment_rules")
	if err != nil {
		return d
	}
	m, ok := cfg.Value.(map[string]interface{})
	if !ok {
		return d
	}
	b, _ := json.Marshal(m)
	json.Unmarshal(b, &d)
	return d
}

// ResolveRole returns the auth-service role code for a given rule.
// It first looks up the group (if group_id set), then falls back to direct role.
func (ac *AssignmentConfig) ResolveRole(rule *AssignmentRule, groups []AssignmentGroup) string {
	if rule.GroupID != "" {
		for _, g := range groups {
			if g.ID == rule.GroupID {
				return g.Role
			}
		}
	}
	if rule.Role != "" {
		return rule.Role
	}
	// default
	for _, g := range groups {
		if g.ID == ac.DefaultGroup {
			return g.Role
		}
	}
	return ac.DefaultRole
}

// MatchingRule returns the first rule matching the eventType (and optional severity).
func (c *AssignmentConfig) MatchingRule(eventType, severity string) *AssignmentRule {
	for i := range c.Rules {
		r := &c.Rules[i]
		// Check event_type pattern
		matched := false
		switch r.Match {
		case "exact":
			matched = r.EventType == eventType
		default:
			matched = len(eventType) >= len(r.EventType) &&
				eventType[:len(r.EventType)] == r.EventType
		}
		if !matched {
			continue
		}
		// Check severity filter
		if len(r.SeverityFilter) > 0 && severity != "" {
			found := false
			for _, sv := range r.SeverityFilter {
				if sv == severity { found = true; break }
			}
			if !found { continue }
		}
		return r
	}
	return nil
}
