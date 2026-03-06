-- Alarm Zones
CREATE TABLE IF NOT EXISTS alarm_zones (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    site_id     UUID REFERENCES sites(id),
    code        VARCHAR(100) UNIQUE NOT NULL,
    name        VARCHAR(200) NOT NULL,
    type        VARCHAR(50) NOT NULL,  -- intrusion, fire, panic, perimeter
    status      VARCHAR(20) DEFAULT 'disarmed',  -- armed, disarmed, triggered, fault
    floor       VARCHAR(50),
    sensors     INT DEFAULT 0,
    config      JSONB DEFAULT '{}',
    metadata    JSONB DEFAULT '{}',
    last_triggered TIMESTAMPTZ,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_alarm_zones_site ON alarm_zones(site_id);
CREATE INDEX idx_alarm_zones_status ON alarm_zones(status);
