-- incident_assignees: multi-assignee support for incidents
-- Supports both individual user and group assignments.
-- Groups are expanded to individual records (one per group member).
CREATE TABLE IF NOT EXISTS incident_assignees (
    id               UUID         PRIMARY KEY DEFAULT uuid_generate_v4(),
    incident_id      UUID         NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,

    -- Who is assigned
    assignee_type    VARCHAR(20)  NOT NULL, -- 'user' | 'group'
    assignee_ref     VARCHAR(200) NOT NULL, -- auth-service user_id or assignment_group.id
    assignee_name    VARCHAR(200) NOT NULL, -- cached display name (avoid auth service calls on every read)
    assignee_role    VARCHAR(200),          -- cached role code

    -- Group tracking (so we know which group expansion this came from)
    source_group_id  VARCHAR(200),          -- group.id if this was from group assignment
    source_group_name VARCHAR(200),

    -- Assignment role within the incident
    role             VARCHAR(20)  NOT NULL DEFAULT 'support', -- 'primary' | 'support'

    -- Who made the assignment
    assigned_by      VARCHAR(200) NOT NULL DEFAULT 'system', -- user display name or 'system'
    assigned_at      TIMESTAMPTZ  DEFAULT NOW(),

    -- Status lifecycle
    status           VARCHAR(20)  NOT NULL DEFAULT 'active',
    -- 'active' | 'removed' | 'transferred'
    removed_by       VARCHAR(200),
    removed_at       TIMESTAMPTZ,
    removed_reason   TEXT,

    -- Transfer chain (when primary is transferred to someone else)
    transferred_from UUID REFERENCES incident_assignees(id),

    created_at       TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ia_incident  ON incident_assignees(incident_id, status);
CREATE INDEX IF NOT EXISTS idx_ia_ref       ON incident_assignees(assignee_ref, status);
CREATE INDEX IF NOT EXISTS idx_ia_group_src ON incident_assignees(source_group_id);

-- Backfill: create an 'active primary user' row for every incident
-- that already has a non-empty assignee string.
INSERT INTO incident_assignees
    (incident_id, assignee_type, assignee_ref, assignee_name, role, assigned_by, status)
SELECT
    id,
    'user',
    -- Use the name as ref (best we can do without auth service IDs here)
    assignee,
    assignee,
    'primary',
    'system',
    'active'
FROM incidents
WHERE assignee IS NOT NULL
  AND assignee <> ''
  AND assignee <> 'Unassigned'
ON CONFLICT DO NOTHING;

-- assignment_policy config
INSERT INTO psim_config (key, value, updated_at)
VALUES ('assignment_policy', '{
    "on_operator_leave":          "auto_reassign_group",
    "auto_reassign_strategy":     "round_robin",
    "notify_admin_on_unassigned": true,
    "allow_self_assign":          true,
    "max_concurrent_incidents":   0
}', NOW())
ON CONFLICT (key) DO NOTHING;
