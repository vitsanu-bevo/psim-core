-- 021: resource_entities — central registry for all entities an event may relate to
-- entity_type: camera | nvr | access_panel | door | alarm_zone | vehicle | license_plate | person | badge | sensor | site | floor | device

CREATE TABLE IF NOT EXISTS resource_entities (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type  VARCHAR(64) NOT NULL,
    entity_key   VARCHAR(255) NOT NULL,        -- external reference key (camera_code, plate_no, device_sn)
    display_name VARCHAR(255),
    site_id      UUID        REFERENCES sites(id) ON DELETE SET NULL,
    metadata     JSONB       NOT NULL DEFAULT '{}',
    status       VARCHAR(32) NOT NULL DEFAULT 'active',  -- active | inactive | unknown
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS resource_entities_type_key_idx ON resource_entities(entity_type, entity_key);
CREATE INDEX IF NOT EXISTS resource_entities_type_idx   ON resource_entities(entity_type);
CREATE INDEX IF NOT EXISTS resource_entities_site_idx   ON resource_entities(site_id);
CREATE INDEX IF NOT EXISTS resource_entities_meta_idx   ON resource_entities USING GIN(metadata);
