-- Links emergency plans to event types that should activate them.
-- One event can trigger multiple plans (ordered by exec_order = chaining).
-- match_mode follows the same prefix/exact pattern as event_rules.
CREATE TABLE IF NOT EXISTS plan_triggers (
    id         UUID         PRIMARY KEY DEFAULT uuid_generate_v4(),
    plan_id    UUID         NOT NULL REFERENCES emergency_plans(id) ON DELETE CASCADE,
    event_type VARCHAR(100) NOT NULL,
    match_mode VARCHAR(10)  NOT NULL DEFAULT 'prefix',   -- 'prefix' | 'exact'
    exec_order INT          NOT NULL DEFAULT 1,           -- chain order (1 runs first)
    conditions JSONB        DEFAULT '{}',                 -- e.g. {"severity":["critical","high"]}
    is_active  BOOLEAN      DEFAULT TRUE,
    created_at TIMESTAMPTZ  DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_plan_triggers_plan   ON plan_triggers(plan_id);
CREATE INDEX IF NOT EXISTS idx_plan_triggers_event  ON plan_triggers(event_type);
CREATE INDEX IF NOT EXISTS idx_plan_triggers_active ON plan_triggers(is_active, exec_order);

-- Seed: link default fire plans to alarm.fire events
INSERT INTO plan_triggers (plan_id, event_type, match_mode, exec_order, conditions)
SELECT id, 'alarm.fire', 'prefix', 1, '{"severity":["critical"]}'
FROM emergency_plans WHERE title = 'Fire Evacuation Plan' AND is_default = TRUE
ON CONFLICT DO NOTHING;

-- Seed: link security plan to camera.intrusion and alarm. events
INSERT INTO plan_triggers (plan_id, event_type, match_mode, exec_order, conditions)
SELECT id, 'camera.intrusion', 'prefix', 1, '{}'
FROM emergency_plans WHERE title = 'Active Shooter Response' AND is_default = TRUE
ON CONFLICT DO NOTHING;

INSERT INTO plan_triggers (plan_id, event_type, match_mode, exec_order, conditions)
SELECT id, 'alarm.', 'prefix', 2, '{"severity":["critical"]}'
FROM emergency_plans WHERE title = 'Active Shooter Response' AND is_default = TRUE
ON CONFLICT DO NOTHING;

-- Seed: medical
INSERT INTO plan_triggers (plan_id, event_type, match_mode, exec_order, conditions)
SELECT id, 'sensor.', 'prefix', 1, '{}'
FROM emergency_plans WHERE title = 'Medical Emergency' AND is_default = TRUE
ON CONFLICT DO NOTHING;

-- Seed: cyber plan to camera.weapon_detected
INSERT INTO plan_triggers (plan_id, event_type, match_mode, exec_order, conditions)
SELECT id, 'camera.weapon_detected', 'prefix', 1, '{}'
FROM emergency_plans WHERE title = 'Cyber Incident Response' AND is_default = TRUE
ON CONFLICT DO NOTHING;
