-- Devices (cameras, sensors, controllers, doors, etc.)
CREATE TABLE IF NOT EXISTS devices (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    site_id     UUID REFERENCES sites(id),
    code        VARCHAR(100) UNIQUE NOT NULL,
    name        VARCHAR(200) NOT NULL,
    type        VARCHAR(50) NOT NULL,  -- camera, sensor, controller, door, barrier, iot
    protocol    VARCHAR(50),           -- onvif, bacnet, modbus, mqtt, rtsp, http
    status      VARCHAR(20) DEFAULT 'offline',  -- online, offline, warning, error
    location    GEOGRAPHY(Point, 4326),
    zone        VARCHAR(100),
    floor       VARCHAR(50),
    ip_address  VARCHAR(45),
    config      JSONB DEFAULT '{}',
    metadata    JSONB DEFAULT '{}',
    last_seen   TIMESTAMPTZ,
    is_active   BOOLEAN DEFAULT TRUE,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_devices_site ON devices(site_id);
CREATE INDEX idx_devices_type ON devices(type);
CREATE INDEX idx_devices_status ON devices(status);
CREATE INDEX idx_devices_code ON devices(code);
CREATE INDEX idx_devices_location ON devices USING GIST(location);
