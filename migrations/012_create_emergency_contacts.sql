CREATE TABLE IF NOT EXISTS emergency_contacts (
    id         UUID         PRIMARY KEY DEFAULT uuid_generate_v4(),
    group_name VARCHAR(100) NOT NULL DEFAULT 'General',
    name       VARCHAR(200) NOT NULL,
    role       VARCHAR(100),
    phone      VARCHAR(50),
    email      VARCHAR(200),
    line_id    VARCHAR(100),
    available  VARCHAR(100),
    is_default BOOLEAN      DEFAULT FALSE,
    priority   INT          DEFAULT 0,
    is_active  BOOLEAN      DEFAULT TRUE,
    created_at TIMESTAMPTZ  DEFAULT NOW(),
    updated_at TIMESTAMPTZ  DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_contacts_group    ON emergency_contacts(group_name);
CREATE INDEX IF NOT EXISTS idx_contacts_active   ON emergency_contacts(is_active);
CREATE INDEX IF NOT EXISTS idx_contacts_priority ON emergency_contacts(priority DESC);

-- Default seed contacts
INSERT INTO emergency_contacts
    (group_name, name, role, phone, email, available, is_default, priority)
VALUES
    ('Internal', 'Security Operations Center', 'SOC Manager',    '02-123-4567', 'soc@company.com',    '24/7',          TRUE, 100),
    ('External', 'Fire Department',            'Emergency',       '199',          NULL,                '24/7',          TRUE,  90),
    ('External', 'Police',                     'Emergency',       '191',          NULL,                '24/7',          TRUE,  85),
    ('External', 'Ambulance / EMS',            'Medical',         '1669',         NULL,                '24/7',          TRUE,  80),
    ('Internal', 'Building Manager',           'Facility',        '081-234-5678', 'bm@company.com',   '08:00-18:00',   TRUE,  70),
    ('Internal', 'IT Support Hotline',         'Technical',       '02-987-6543',  'it@company.com',   '08:00-22:00',   TRUE,  60),
    ('Internal', 'Executive On-Call',          'Management',      '089-111-2222', 'exec@company.com', 'After hours',   TRUE,  50)
ON CONFLICT DO NOTHING;
