-- 024: action_definitions — catalog of all actions the system can execute
-- action_group: observation | command
-- target_type: camera | device | incident | site | entity | none

CREATE TABLE IF NOT EXISTS action_definitions (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    action_code     VARCHAR(64) NOT NULL UNIQUE,
    name            VARCHAR(255) NOT NULL,
    description     TEXT,
    action_group    VARCHAR(32) NOT NULL DEFAULT 'observation',  -- observation | command
    target_type     VARCHAR(32) NOT NULL DEFAULT 'none',
    input_schema    JSONB       NOT NULL DEFAULT '{}',
    output_schema   JSONB       NOT NULL DEFAULT '{}',
    timeout_sec     INT         NOT NULL DEFAULT 30,
    retry_policy    JSONB       NOT NULL DEFAULT '{"max_attempts": 1, "backoff_sec": 0}',
    is_async        BOOLEAN     NOT NULL DEFAULT FALSE,
    enabled         BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS action_definitions_code_idx  ON action_definitions(action_code);
CREATE INDEX IF NOT EXISTS action_definitions_group_idx ON action_definitions(action_group);

-- seed MVP action definitions
INSERT INTO action_definitions (action_code, name, description, action_group, target_type, timeout_sec, is_async) VALUES
    ('capture_snapshot',    'Capture Snapshot',     'Capture a still image from camera at the time of the event',           'observation', 'camera',   15,  false),
    ('record_video_clip',   'Record Video Clip',    'Record a pre/post video clip around the event timestamp',               'observation', 'camera',   60,  true),
    ('fetch_device_status', 'Fetch Device Status',  'Retrieve current status and telemetry from a device',                  'observation', 'device',   10,  false),
    ('create_incident_note','Create Incident Note', 'Auto-append a note to the related incident with event context',         'observation', 'incident', 5,   false),
    ('run_ai_analysis',     'Run AI Analysis',      'Submit event payload and artifacts for AI analysis and summarization',  'observation', 'entity',   120, true),
    ('lock_door',           'Lock Door',            'Send lock command to access control door device',                       'command',     'device',   10,  false),
    ('unlock_door',         'Unlock Door',          'Send unlock command to access control door device',                     'command',     'device',   10,  false),
    ('arm_zone',            'Arm Alarm Zone',       'Arm the alarm zone associated with the event',                         'command',     'device',   10,  false),
    ('disarm_zone',         'Disarm Alarm Zone',    'Disarm the alarm zone associated with the event',                      'command',     'device',   10,  false),
    ('activate_siren',      'Activate Siren',       'Trigger siren/audible alert on the alarm panel',                       'command',     'device',   10,  false),
    ('send_webhook',        'Send Webhook',         'POST event data and context to an external webhook URL',                'observation', 'none',     30,  true)
ON CONFLICT (action_code) DO NOTHING;
