-- 022: entity_links — relationships between entities
-- link_type: located_at | monitored_by | owned_by | captured_by | connected_to | part_of | assigned_to | watches

CREATE TABLE IF NOT EXISTS entity_links (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    src_entity_id UUID        NOT NULL REFERENCES resource_entities(id) ON DELETE CASCADE,
    dst_entity_id UUID        NOT NULL REFERENCES resource_entities(id) ON DELETE CASCADE,
    link_type     VARCHAR(64) NOT NULL,
    priority      INT         NOT NULL DEFAULT 0,
    metadata      JSONB       NOT NULL DEFAULT '{}',
    valid_from    TIMESTAMPTZ,
    valid_to      TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT entity_links_no_self CHECK (src_entity_id != dst_entity_id)
);

CREATE INDEX IF NOT EXISTS entity_links_src_idx  ON entity_links(src_entity_id);
CREATE INDEX IF NOT EXISTS entity_links_dst_idx  ON entity_links(dst_entity_id);
CREATE INDEX IF NOT EXISTS entity_links_type_idx ON entity_links(link_type);
-- composite for traversal queries
CREATE INDEX IF NOT EXISTS entity_links_src_type_idx ON entity_links(src_entity_id, link_type);
