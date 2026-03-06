package eventrule

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool

	// In-memory cache to avoid a DB round-trip on every event ingest.
	// Refreshed on writes and lazily on first read.
	mu      sync.RWMutex
	cache   []EventRule
	cacheAt time.Time
	cacheTTL time.Duration
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, cacheTTL: 30 * time.Second}
}

// ─── Read ─────────────────────────────────────────────────────────────────────

func (s *Store) List(ctx context.Context) ([]EventRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, COALESCE(description,''), event_type,
		       COALESCE(conditions,'{}')::text, action,
		       COALESCE(action_config,'{}')::text,
		       is_active, priority, created_at, updated_at
		FROM event_rules
		ORDER BY priority DESC, created_at ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list event_rules: %w", err)
	}
	defer rows.Close()

	var rules []EventRule
	for rows.Next() {
		r, err := scanRule(rows.Scan)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, nil
}

func (s *Store) GetByID(ctx context.Context, id string) (*EventRule, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, name, COALESCE(description,''), event_type,
		       COALESCE(conditions,'{}')::text, action,
		       COALESCE(action_config,'{}')::text,
		       is_active, priority, created_at, updated_at
		FROM event_rules WHERE id = $1
	`, id)
	r, err := scanRule(row.Scan)
	if err != nil {
		return nil, fmt.Errorf("get event_rule %s: %w", id, err)
	}
	return &r, nil
}

// ActiveRules returns all active rules (cached).
func (s *Store) ActiveRules(ctx context.Context) ([]EventRule, error) {
	s.mu.RLock()
	if s.cache != nil && time.Since(s.cacheAt) < s.cacheTTL {
		rules := make([]EventRule, len(s.cache))
		copy(rules, s.cache)
		s.mu.RUnlock()
		return rules, nil
	}
	s.mu.RUnlock()

	return s.refreshCache(ctx)
}

func (s *Store) refreshCache(ctx context.Context) ([]EventRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, COALESCE(description,''), event_type,
		       COALESCE(conditions,'{}')::text, action,
		       COALESCE(action_config,'{}')::text,
		       is_active, priority, created_at, updated_at
		FROM event_rules
		WHERE is_active = TRUE
		ORDER BY priority DESC, created_at ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("refresh event_rules cache: %w", err)
	}
	defer rows.Close()

	var rules []EventRule
	for rows.Next() {
		r, err := scanRule(rows.Scan)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}

	s.mu.Lock()
	s.cache = rules
	s.cacheAt = time.Now()
	s.mu.Unlock()

	return rules, nil
}

// ─── Writes ───────────────────────────────────────────────────────────────────

func (s *Store) Create(ctx context.Context, req *CreateRequest) (*EventRule, error) {
	if req.Action == "" {
		req.Action = "create_incident"
	}
	matchMode := req.MatchMode
	if matchMode == "" {
		matchMode = "prefix"
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	condJSON, _ := json.Marshal(req.Conditions)
	cfgJSON, _ := json.Marshal(req.ActionConfig)

	// Encode match_mode and severities inside conditions JSONB.
	var condMap map[string]any
	json.Unmarshal(condJSON, &condMap)
	if condMap == nil {
		condMap = map[string]any{}
	}
	condMap["_match_mode"] = matchMode
	if len(req.Severities) > 0 {
		condMap["_severities"] = req.Severities
	} else {
		delete(condMap, "_severities")
	}
	condJSON, _ = json.Marshal(condMap)

	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`, req.Name, req.Description, req.EventType, condJSON, req.Action, cfgJSON, isActive, req.Priority,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("create event_rule: %w", err)
	}

	s.invalidateCache()
	return s.GetByID(ctx, id)
}

func (s *Store) Update(ctx context.Context, id string, req *UpdateRequest) (*EventRule, error) {
	existing, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if req.Name != nil {
		existing.Name = *req.Name
	}
	if req.Description != nil {
		existing.Description = *req.Description
	}
	if req.EventType != nil {
		existing.EventType = *req.EventType
	}
	if req.Action != nil {
		existing.Action = *req.Action
	}
	if req.IsActive != nil {
		existing.IsActive = *req.IsActive
	}
	if req.Priority != nil {
		existing.Priority = *req.Priority
	}

	// Merge conditions — handle match_mode
	cond := existing.Conditions
	if cond == nil {
		cond = map[string]any{}
	}
	if req.MatchMode != nil {
		cond["_match_mode"] = *req.MatchMode
	}
	if req.SetSeverities {
		if len(req.Severities) > 0 {
			cond["_severities"] = req.Severities
		} else {
			delete(cond, "_severities")
		}
	}
	if req.Conditions != nil {
		for k, v := range req.Conditions {
			cond[k] = v
		}
	}
	if req.ActionConfig != nil {
		existing.ActionConfig = req.ActionConfig
	}

	condJSON, _ := json.Marshal(cond)
	cfgJSON, _ := json.Marshal(existing.ActionConfig)

	_, err = s.pool.Exec(ctx, `
		UPDATE event_rules
		SET name=$1, description=$2, event_type=$3, conditions=$4, action=$5,
		    action_config=$6, is_active=$7, priority=$8, updated_at=NOW()
		WHERE id=$9
	`, existing.Name, existing.Description, existing.EventType, condJSON,
		existing.Action, cfgJSON, existing.IsActive, existing.Priority, id,
	)
	if err != nil {
		return nil, fmt.Errorf("update event_rule: %w", err)
	}

	s.invalidateCache()
	return s.GetByID(ctx, id)
}

func (s *Store) Delete(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM event_rules WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete event_rule: %w", err)
	}
	s.invalidateCache()
	return nil
}

// ─── Matching ─────────────────────────────────────────────────────────────────

// DefaultPrefixes are used as a fallback when no rules exist in the DB.
var DefaultPrefixes = []string{
	"alarm.",
	"incident.",
	"access.denied",
	"camera.intrusion",
	"camera.motion",
}

// Matches returns true if the eventType+severity matches any active
// "create_incident" rule. Falls back to DefaultPrefixes if DB has no rules.
func (s *Store) Matches(ctx context.Context, eventType, severity string) (bool, error) {
	rules, err := s.ActiveRules(ctx)
	if err != nil {
		return matchesDefaults(eventType), nil
	}
	if len(rules) == 0 {
		return matchesDefaults(eventType), nil
	}
	for _, r := range rules {
		if r.Action != "create_incident" {
			continue
		}
		// Check event_type pattern
		mode := matchMode(r)
		typeMatch := false
		switch mode {
		case "exact":
			typeMatch = r.EventType == eventType
		default:
			typeMatch = strings.HasPrefix(eventType, r.EventType)
		}
		if !typeMatch {
			continue
		}
		// Check severity filter (empty = all severities pass)
		if len(r.Severities) > 0 && !containsSeverity(r.Severities, severity) {
			continue
		}
		return true, nil
	}
	return false, nil
}

func containsSeverity(list []string, severity string) bool {
	for _, s := range list {
		if s == severity {
			return true
		}
	}
	return false
}

func matchMode(r EventRule) string {
	if m, ok := r.Conditions["_match_mode"].(string); ok {
		return m
	}
	return "prefix"
}

func matchesDefaults(eventType string) bool {
	for _, p := range DefaultPrefixes {
		if strings.HasPrefix(eventType, p) {
			return true
		}
	}
	return false
}

func (s *Store) invalidateCache() {
	s.mu.Lock()
	s.cache = nil
	s.mu.Unlock()
}

// ─── Scan helper ─────────────────────────────────────────────────────────────

type scanFn func(dest ...any) error

func scanRule(scan scanFn) (EventRule, error) {
	var r EventRule
	var condJSON, cfgJSON string
	err := scan(
		&r.ID, &r.Name, &r.Description, &r.EventType,
		&condJSON, &r.Action, &cfgJSON,
		&r.IsActive, &r.Priority, &r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		return r, fmt.Errorf("scan event_rule: %w", err)
	}
	json.Unmarshal([]byte(condJSON), &r.Conditions)
	json.Unmarshal([]byte(cfgJSON), &r.ActionConfig)

	// Surface _match_mode as top-level field
	if r.Conditions != nil {
		if m, ok := r.Conditions["_match_mode"].(string); ok {
			r.MatchMode = m
		}
		// Surface _severities as top-level []string
		if sv, ok := r.Conditions["_severities"]; ok {
			switch v := sv.(type) {
			case []interface{}:
				for _, item := range v {
					if s, ok := item.(string); ok {
						r.Severities = append(r.Severities, s)
					}
				}
			case []string:
				r.Severities = v
			}
		}
	}
	if r.MatchMode == "" {
		r.MatchMode = "prefix"
	}
	if r.Severities == nil {
		r.Severities = []string{}
	}
	return r, nil
}
