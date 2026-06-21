-- 027: evidence_artifacts — standardized output storage for all action results
-- artifact_type: image | video_clip | json | text | telemetry | document | ai_summary
-- retention_policy: short (7d) | medium (30d) | long (365d) | permanent

CREATE TABLE IF NOT EXISTS evidence_artifacts (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id         UUID        REFERENCES events(id) ON DELETE SET NULL,
    incident_id      UUID        REFERENCES incidents(id) ON DELETE SET NULL,
    execution_id     UUID        REFERENCES action_executions(id) ON DELETE SET NULL,
    artifact_type    VARCHAR(32) NOT NULL,                -- image | video_clip | json | text | telemetry | document | ai_summary
    entity_id        UUID        REFERENCES resource_entities(id) ON DELETE SET NULL,
    storage_uri      TEXT,                               -- SeaweedFS or external URL
    mime_type        VARCHAR(128),
    title            VARCHAR(255),
    summary          TEXT,
    metadata         JSONB       NOT NULL DEFAULT '{}',
    captured_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    retention_policy VARCHAR(16) NOT NULL DEFAULT 'medium',  -- short | medium | long | permanent
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS evidence_artifacts_event_idx     ON evidence_artifacts(event_id);
CREATE INDEX IF NOT EXISTS evidence_artifacts_incident_idx  ON evidence_artifacts(incident_id);
CREATE INDEX IF NOT EXISTS evidence_artifacts_execution_idx ON evidence_artifacts(execution_id);
CREATE INDEX IF NOT EXISTS evidence_artifacts_entity_idx    ON evidence_artifacts(entity_id);
CREATE INDEX IF NOT EXISTS evidence_artifacts_type_idx      ON evidence_artifacts(artifact_type);
CREATE INDEX IF NOT EXISTS evidence_artifacts_captured_idx  ON evidence_artifacts(captured_at DESC);
CREATE INDEX IF NOT EXISTS evidence_artifacts_meta_idx      ON evidence_artifacts USING GIN(metadata);
