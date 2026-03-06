-- Events — all raw events from agents (high volume, partitioned by month)
CREATE TABLE IF NOT EXISTS events (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    event_type  VARCHAR(100) NOT NULL,  -- incident.created, alarm.triggered, access.granted, sensor.reading
    source      VARCHAR(100) NOT NULL,  -- agent name: cctv-agent, alarm-agent, iot-agent
    severity    VARCHAR(20),            -- critical, high, medium, low, info
    device_id   UUID REFERENCES devices(id),
    site_id     UUID REFERENCES sites(id),
    location    GEOGRAPHY(Point, 4326),
    payload     JSONB NOT NULL DEFAULT '{}',
    metadata    JSONB DEFAULT '{}',
    timestamp   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_events_type ON events(event_type);
CREATE INDEX idx_events_source ON events(source);
CREATE INDEX idx_events_severity ON events(severity);
CREATE INDEX idx_events_device ON events(device_id);
CREATE INDEX idx_events_site ON events(site_id);
CREATE INDEX idx_events_timestamp ON events(timestamp DESC);
CREATE INDEX idx_events_type_ts ON events(event_type, timestamp DESC);
CREATE INDEX idx_events_payload ON events USING GIN(payload);
