-- Event Rules — auto-create incidents from event patterns
CREATE TABLE IF NOT EXISTS event_rules (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name        VARCHAR(200) NOT NULL,
    description TEXT,
    event_type  VARCHAR(100) NOT NULL,    -- match events of this type
    conditions  JSONB NOT NULL DEFAULT '{}',  -- e.g. {"severity": "critical", "count_threshold": 3, "window_seconds": 300}
    action      VARCHAR(50) NOT NULL DEFAULT 'create_incident',  -- create_incident, escalate, notify
    action_config JSONB DEFAULT '{}',     -- e.g. {"severity": "critical", "title_template": "Auto: {event_type} at {device}"}
    is_active   BOOLEAN DEFAULT TRUE,
    priority    INT DEFAULT 0,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_event_rules_type ON event_rules(event_type);
CREATE INDEX idx_event_rules_active ON event_rules(is_active);
