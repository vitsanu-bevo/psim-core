-- 023: event_context_bindings — result of context resolution per event
-- binding_type: source_device | source_camera | related_camera | related_device | related_site | related_zone | subject_entity | derived_entity | manual_override
-- source: rule | lookup | ai | manual

CREATE TABLE IF NOT EXISTS event_context_bindings (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id     UUID        NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    entity_id    UUID        NOT NULL REFERENCES resource_entities(id) ON DELETE CASCADE,
    binding_type VARCHAR(64) NOT NULL,
    confidence   FLOAT       NOT NULL DEFAULT 1.0 CHECK (confidence >= 0 AND confidence <= 1),
    source       VARCHAR(32) NOT NULL DEFAULT 'rule',  -- rule | lookup | ai | manual
    metadata     JSONB       NOT NULL DEFAULT '{}',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS event_context_bindings_event_idx   ON event_context_bindings(event_id);
CREATE INDEX IF NOT EXISTS event_context_bindings_entity_idx  ON event_context_bindings(entity_id);
CREATE INDEX IF NOT EXISTS event_context_bindings_type_idx    ON event_context_bindings(binding_type);
CREATE INDEX IF NOT EXISTS event_context_bindings_ev_type_idx ON event_context_bindings(event_id, binding_type);
