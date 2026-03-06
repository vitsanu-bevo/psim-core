-- Index for neglect scheduler (only scans open incidents)
CREATE INDEX IF NOT EXISTS idx_incidents_open_updated
  ON incidents(severity, updated_at)
  WHERE status = 'open';

-- Patch event.lifecycle config with new fields (idempotent merge)
UPDATE psim_config
SET value = value
  || '{"reopen_window_hours":24,"neglect_multiplier":1.5,"max_reopen_per_event":1}'::jsonb
WHERE key = 'event.lifecycle'
  AND NOT (value ? 'reopen_window_hours');
