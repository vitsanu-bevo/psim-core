-- psim_config: flexible key-value config with JSONB payload
CREATE TABLE IF NOT EXISTS psim_config (
    key        VARCHAR(100) PRIMARY KEY,
    value      JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Seed default SLA configs
INSERT INTO psim_config (key, value) VALUES
  ('sla.critical', '{"ack_min": 2, "resolve_min": 15}'),
  ('sla.high', '{"ack_min": 5, "resolve_min": 60}'),
  ('sla.medium', '{"ack_min": 15, "resolve_min": 240}'),
  ('sla.low', '{"ack_min": 30, "resolve_min": 480}'),
  ('event.lifecycle', '{"auto_close_min": 30, "auto_ack_on_assign": true, "reopen_on_new": false, "hide_resolved_min": 30}'),
  ('emergency.contacts', '[
    {"name": "Security Operations Center", "phone": "02-123-4567", "role": "SOC Manager", "available": "24/7"},
    {"name": "Fire Department", "phone": "199", "role": "Emergency", "available": "24/7"},
    {"name": "Police", "phone": "191", "role": "Emergency", "available": "24/7"},
    {"name": "Ambulance / EMS", "phone": "1669", "role": "Medical", "available": "24/7"},
    {"name": "Building Manager", "phone": "081-234-5678", "role": "Facility", "available": "08:00-18:00"},
    {"name": "IT Support Hotline", "phone": "02-987-6543", "role": "Technical", "available": "08:00-22:00"},
    {"name": "Executive On-Call", "phone": "089-111-2222", "role": "Management", "available": "After hours"}
  ]'),
  ('emergency.plans', '[
    {"name": "Fire Evacuation Plan", "category": "fire", "file_url": "", "updated": "2026-01-15"},
    {"name": "Active Shooter Response", "category": "security", "file_url": "", "updated": "2026-02-01"},
    {"name": "Bomb Threat Procedure", "category": "security", "file_url": "", "updated": "2026-01-20"},
    {"name": "Natural Disaster Protocol", "category": "disaster", "file_url": "", "updated": "2025-12-20"},
    {"name": "Chemical Spill Procedure", "category": "hazmat", "file_url": "", "updated": "2026-01-10"},
    {"name": "Power Failure Protocol", "category": "infrastructure", "file_url": "", "updated": "2025-11-30"},
    {"name": "Cyber Incident Response", "category": "cyber", "file_url": "", "updated": "2026-02-10"}
  ]'),
  ('ws.config', '{"max_clients": 100, "heartbeat_sec": 30, "broadcast_events": true}')
ON CONFLICT (key) DO NOTHING;
