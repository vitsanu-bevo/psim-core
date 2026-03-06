-- Sites / Physical Locations
CREATE TABLE IF NOT EXISTS sites (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    code        VARCHAR(50) UNIQUE NOT NULL,
    name        VARCHAR(200) NOT NULL,
    description TEXT,
    address     TEXT,
    location    GEOGRAPHY(Point, 4326),
    timezone    VARCHAR(50) DEFAULT 'Asia/Bangkok',
    metadata    JSONB DEFAULT '{}',
    is_active   BOOLEAN DEFAULT TRUE,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_sites_code ON sites(code);
CREATE INDEX idx_sites_location ON sites USING GIST(location);
