-- 026: action_executions — log every action execution attempt
-- status: pending | running | success | failed | partial | skipped

CREATE TABLE IF NOT EXISTS action_executions (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id         UUID        NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    incident_id      UUID        REFERENCES incidents(id) ON DELETE SET NULL,
    policy_id        UUID        REFERENCES action_policies(id) ON DELETE SET NULL,
    action_code      VARCHAR(64) NOT NULL,
    target_entity_id UUID        REFERENCES resource_entities(id) ON DELETE SET NULL,
    status           VARCHAR(16) NOT NULL DEFAULT 'pending',  -- pending | running | success | failed | partial | skipped
    request_payload  JSONB       NOT NULL DEFAULT '{}',
    result_payload   JSONB,
    error_message    TEXT,
    dedup_key        VARCHAR(255),
    started_at       TIMESTAMPTZ,
    finished_at      TIMESTAMPTZ,
    duration_ms      INT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS action_executions_event_idx    ON action_executions(event_id);
CREATE INDEX IF NOT EXISTS action_executions_incident_idx ON action_executions(incident_id);
CREATE INDEX IF NOT EXISTS action_executions_policy_idx   ON action_executions(policy_id);
CREATE INDEX IF NOT EXISTS action_executions_status_idx   ON action_executions(status);
CREATE INDEX IF NOT EXISTS action_executions_dedup_idx    ON action_executions(dedup_key) WHERE dedup_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS action_executions_code_idx     ON action_executions(action_code);
