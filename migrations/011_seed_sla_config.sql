-- Consolidate SLA config into a single sla.config key.
-- Migrates existing per-severity keys + adds 'info' level + escalation rules.
-- Idempotent — only inserts if sla.config does not yet exist.
INSERT INTO psim_config (key, value, updated_at)
VALUES (
  'sla.config',
  '{
    "thresholds": [
      {"severity":"critical","label":"Critical","color":"red",   "ack_min":2, "resolve_min":15,   "is_default":true},
      {"severity":"high",    "label":"High",    "color":"orange","ack_min":5, "resolve_min":60,   "is_default":true},
      {"severity":"medium",  "label":"Medium",  "color":"yellow","ack_min":15,"resolve_min":240,  "is_default":true},
      {"severity":"low",     "label":"Low",     "color":"blue",  "ack_min":30,"resolve_min":480,  "is_default":true},
      {"severity":"info",    "label":"Info",    "color":"slate", "ack_min":60,"resolve_min":1440, "is_default":true}
    ],
    "escalation": {
      "warn_at_pct":                  75,
      "reassign_at_pct":              90,
      "notify_management_on_breach":  true,
      "escalate_unacknowledged":      true
    }
  }',
  NOW()
)
ON CONFLICT (key) DO NOTHING;
