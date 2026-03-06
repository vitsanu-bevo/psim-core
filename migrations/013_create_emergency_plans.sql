CREATE TABLE IF NOT EXISTS emergency_plans (
    id               UUID         PRIMARY KEY DEFAULT uuid_generate_v4(),
    title            VARCHAR(300) NOT NULL,
    category         VARCHAR(100) NOT NULL DEFAULT 'general',
    description      TEXT,
    content_md       TEXT         DEFAULT '',
    files            JSONB        DEFAULT '[]',
    timeline         JSONB        DEFAULT '[]',
    contact_ids      JSONB        DEFAULT '[]',
    ai_context       TEXT         DEFAULT '',
    ai_instructions  TEXT         DEFAULT '',
    is_default       BOOLEAN      DEFAULT FALSE,
    is_active        BOOLEAN      DEFAULT TRUE,
    version          INT          DEFAULT 1,
    created_at       TIMESTAMPTZ  DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_plans_category ON emergency_plans(category);
CREATE INDEX IF NOT EXISTS idx_plans_active   ON emergency_plans(is_active);

-- Default seed plans
INSERT INTO emergency_plans (title, category, description, content_md, timeline, is_default)
VALUES
    (
        'Fire Evacuation Plan',
        'fire',
        'Standard fire evacuation procedure for all building occupants.',
        E'## Overview\nEvacuate all personnel immediately upon fire alarm activation.\n\n## Key Actions\n1. Activate nearest fire alarm pull station\n2. Call 199 immediately\n3. Guide all occupants to nearest exit\n4. Do not use elevators\n5. Assemble at designated muster point',
        '[
            {"order":1,"time":"T+0min","action":"Sound fire alarm","role":"Any Staff","is_ai_trigger":false},
            {"order":2,"time":"T+1min","action":"Call Fire Department (199)","role":"SOC Manager","is_ai_trigger":true},
            {"order":3,"time":"T+2min","action":"Begin evacuation via nearest exits","role":"Floor Wardens","is_ai_trigger":false},
            {"order":4,"time":"T+5min","action":"Account for all personnel at muster point","role":"Building Manager","is_ai_trigger":false},
            {"order":5,"time":"T+10min","action":"Report status to SOC","role":"Floor Wardens","is_ai_trigger":true}
        ]',
        TRUE
    ),
    (
        'Active Shooter Response',
        'security',
        'RUN HIDE FIGHT protocol for active shooter incidents.',
        E'## RUN — HIDE — FIGHT\n\n### RUN\nEvacuate immediately if safe to do so.\n\n### HIDE\nLock doors, silence phones, stay away from windows.\n\n### FIGHT\nLast resort — use available objects as weapons.',
        '[
            {"order":1,"time":"T+0min","action":"Activate lockdown — notify all floors","role":"SOC Manager","is_ai_trigger":true},
            {"order":2,"time":"T+1min","action":"Call Police (191)","role":"SOC Manager","is_ai_trigger":false},
            {"order":3,"time":"T+2min","action":"Lock down all access control points","role":"Security Team","is_ai_trigger":true}
        ]',
        TRUE
    ),
    (
        'Medical Emergency',
        'medical',
        'Response procedure for medical emergencies on premises.',
        E'## Immediate Steps\n1. Call 1669 (EMS)\n2. Do not move the patient\n3. Perform CPR if trained\n4. Clear the area\n5. Send someone to meet ambulance at entrance',
        '[
            {"order":1,"time":"T+0min","action":"Assess patient condition","role":"First Responder","is_ai_trigger":false},
            {"order":2,"time":"T+1min","action":"Call Ambulance (1669)","role":"Any Staff","is_ai_trigger":false},
            {"order":3,"time":"T+2min","action":"Begin CPR if no pulse","role":"Trained Staff","is_ai_trigger":false}
        ]',
        TRUE
    ),
    (
        'Power Failure Protocol',
        'infrastructure',
        'Procedures for extended power outage.',
        E'## Steps\n1. Verify UPS systems activated\n2. Notify building management\n3. Activate backup generators\n4. Switch critical systems to backup power',
        '[]',
        TRUE
    ),
    (
        'Cyber Incident Response',
        'cyber',
        'Response to cybersecurity incidents and breaches.',
        E'## Immediate Actions\n1. Isolate affected systems\n2. Notify IT Security team\n3. Preserve evidence (do not reboot)\n4. Document timeline of events',
        '[
            {"order":1,"time":"T+0min","action":"Isolate affected system from network","role":"IT Security","is_ai_trigger":true},
            {"order":2,"time":"T+5min","action":"Notify CISO and management","role":"IT Security","is_ai_trigger":false}
        ]',
        TRUE
    )
ON CONFLICT DO NOTHING;
