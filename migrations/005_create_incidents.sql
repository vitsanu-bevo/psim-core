-- Incidents — correlated security events
CREATE TABLE IF NOT EXISTS incidents (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    title       VARCHAR(500) NOT NULL,
    description TEXT,
    severity    VARCHAR(20) NOT NULL DEFAULT 'medium',  -- critical, high, medium, low
    status      VARCHAR(30) NOT NULL DEFAULT 'open',     -- open, investigating, resolved, closed, escalated
    source      VARCHAR(100),
    site_id     UUID REFERENCES sites(id),
    device_id   UUID REFERENCES devices(id),
    location    GEOGRAPHY(Point, 4326),
    assignee    VARCHAR(200),
    tags        TEXT[] DEFAULT '{}',
    payload     JSONB DEFAULT '{}',
    metadata    JSONB DEFAULT '{}',
    sla_deadline TIMESTAMPTZ,
    sla_breached BOOLEAN DEFAULT FALSE,
    resolved_at TIMESTAMPTZ,
    closed_at   TIMESTAMPTZ,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

-- Link events to incidents (many-to-many)
CREATE TABLE IF NOT EXISTS incident_events (
    incident_id UUID REFERENCES incidents(id) ON DELETE CASCADE,
    event_id    UUID REFERENCES events(id) ON DELETE CASCADE,
    PRIMARY KEY (incident_id, event_id)
);

CREATE INDEX idx_incidents_severity ON incidents(severity);
CREATE INDEX idx_incidents_status ON incidents(status);
CREATE INDEX idx_incidents_site ON incidents(site_id);
CREATE INDEX idx_incidents_created ON incidents(created_at DESC);
CREATE INDEX idx_incidents_assignee ON incidents(assignee);
CREATE INDEX idx_incidents_tags ON incidents USING GIN(tags);
