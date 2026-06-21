-- 025: action_policies — config-driven rules: event + context → execute action
-- event_matcher: {"event_type": ["license_plate_detected"], "severities": ["critical","high"]}
-- context_matcher: {"required_bindings": ["source_camera"], "min_confidence": 0.8}
-- target_resolver: {"binding_type": "source_camera"}
-- input_template: {"pre_sec": 10, "post_sec": 20, "label_from": "subject.key"}

CREATE TABLE IF NOT EXISTS action_policies (
    id                   UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name                 VARCHAR(255) NOT NULL,
    description          TEXT,
    enabled              BOOLEAN     NOT NULL DEFAULT TRUE,
    event_matcher        JSONB       NOT NULL DEFAULT '{}',
    context_matcher      JSONB       NOT NULL DEFAULT '{}',
    incident_matcher     JSONB       NOT NULL DEFAULT '{}',
    action_code          VARCHAR(64) NOT NULL REFERENCES action_definitions(action_code) ON DELETE RESTRICT,
    target_resolver      JSONB       NOT NULL DEFAULT '{}',
    input_template       JSONB       NOT NULL DEFAULT '{}',
    conditions           JSONB       NOT NULL DEFAULT '{}',
    exec_order           INT         NOT NULL DEFAULT 50,
    stop_on_match        BOOLEAN     NOT NULL DEFAULT FALSE,
    cooldown_sec         INT         NOT NULL DEFAULT 0,
    dedup_key_template   VARCHAR(255),
    created_by           VARCHAR(255),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS action_policies_code_idx    ON action_policies(action_code);
CREATE INDEX IF NOT EXISTS action_policies_order_idx   ON action_policies(exec_order);
CREATE INDEX IF NOT EXISTS action_policies_enabled_idx ON action_policies(enabled);
CREATE INDEX IF NOT EXISTS action_policies_matcher_idx ON action_policies USING GIN(event_matcher);

-- seed example policies
INSERT INTO action_policies (name, description, enabled, event_matcher, context_matcher, action_code, target_resolver, input_template, exec_order, dedup_key_template) VALUES
(
    'LPR Capture Snapshot',
    'When a license plate is detected, capture a snapshot from the source camera',
    true,
    '{"event_type": ["license_plate_detected"]}',
    '{"required_bindings": ["source_camera"]}',
    'capture_snapshot',
    '{"binding_type": "source_camera"}',
    '{"quality": "high", "label_from": "subject.key"}',
    10,
    'snapshot:{{.EventID}}'
),
(
    'LPR Record Video Clip',
    'When a license plate is detected, record a 30 second video clip (10s pre, 20s post)',
    true,
    '{"event_type": ["license_plate_detected"]}',
    '{"required_bindings": ["source_camera"]}',
    'record_video_clip',
    '{"binding_type": "source_camera"}',
    '{"pre_sec": 10, "post_sec": 20, "label_from": "subject.key"}',
    20,
    'clip:{{.EventID}}'
),
(
    'Intrusion Capture Snapshot',
    'When camera detects intrusion, capture snapshot from the triggering camera',
    true,
    '{"event_type_prefix": ["camera.intrusion", "camera.motion."], "severities": ["critical","high","medium"]}',
    '{"required_bindings": ["source_camera"]}',
    'capture_snapshot',
    '{"binding_type": "source_camera"}',
    '{"quality": "high"}',
    10,
    'snapshot:{{.EventID}}'
),
(
    'Alarm Fetch Device Status',
    'When alarm fires, fetch current device status for evidence',
    true,
    '{"event_type_prefix": ["alarm."]}',
    '{"required_bindings": ["source_device"]}',
    'fetch_device_status',
    '{"binding_type": "source_device"}',
    '{}',
    30,
    'status:{{.DeviceID}}:{{.EventType}}'
)
ON CONFLICT DO NOTHING;
