-- Face recognition (MEGVII) → Incident + SOP + display templates

-- 1) Auto-create incident on face.match
INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Face Match → Incident',
  'Identified face match from FR systems (MEGVII etc.) creates an incident for operator review.',
  'face.match',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  55
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'face.match' AND action = 'create_incident'
);

-- Stranger optionally also creates incident (medium+)
INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Face Stranger → Incident',
  'Unrecognized face / stranger detection creates an incident.',
  'face.stranger',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  60
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'face.stranger' AND action = 'create_incident'
);

-- 2) Face Recognition SOP plan
INSERT INTO emergency_plans (title, category, description, content_md, timeline, is_default, is_active)
SELECT
  'Face Recognition Response',
  'security',
  'SOP for face match / stranger events from MEGVII and other FR systems.',
  E'## Face Recognition Response (SOP)\n\n### On Face Match\n1. Confirm person identity against watchlist / employee directory\n2. Verify zone access authorization for that person\n3. If unauthorized or watchlist hit — notify SOC lead and dispatch nearest officer\n4. Preserve snapshot evidence (do not delete SeaweedFS artifacts)\n5. Log disposition in Incident Management\n\n### On Stranger / Unknown\n1. Review face + panorama images\n2. Check nearby CCTV for context\n3. If intrusion suspected — escalate severity and activate security response\n4. If benign visitor — close with note\n\n### Evidence Checklist\n- Face crop URL\n- Scene / panorama URL\n- Device SN, zone, similarity score\n- Timestamp (device + PSIM ingest)',
  '[
    {"order":1,"time":"T+0min","action":"Review face + scene images in Live Events / Incident","role":"SOC Operator","is_ai_trigger":false},
    {"order":2,"time":"T+1min","action":"Verify identity vs directory / watchlist","role":"SOC Operator","is_ai_trigger":false},
    {"order":3,"time":"T+2min","action":"Check nearby CCTV for context","role":"SOC Operator","is_ai_trigger":true},
    {"order":4,"time":"T+3min","action":"Dispatch officer if unauthorized / watchlist","role":"SOC Manager","is_ai_trigger":false},
    {"order":5,"time":"T+5min","action":"Log disposition and close or escalate","role":"SOC Operator","is_ai_trigger":false}
  ]'::jsonb,
  TRUE,
  TRUE
WHERE NOT EXISTS (
  SELECT 1 FROM emergency_plans WHERE title = 'Face Recognition Response'
);

-- 3) Link SOP to face.match / face.stranger
INSERT INTO plan_triggers (plan_id, event_type, match_mode, exec_order, conditions)
SELECT id, 'face.match', 'exact', 1, '{}'
FROM emergency_plans WHERE title = 'Face Recognition Response'
AND NOT EXISTS (
  SELECT 1 FROM plan_triggers pt
  JOIN emergency_plans ep ON ep.id = pt.plan_id
  WHERE ep.title = 'Face Recognition Response' AND pt.event_type = 'face.match'
);

INSERT INTO plan_triggers (plan_id, event_type, match_mode, exec_order, conditions)
SELECT id, 'face.stranger', 'exact', 1, '{}'
FROM emergency_plans WHERE title = 'Face Recognition Response'
AND NOT EXISTS (
  SELECT 1 FROM plan_triggers pt
  JOIN emergency_plans ep ON ep.id = pt.plan_id
  WHERE ep.title = 'Face Recognition Response' AND pt.event_type = 'face.stranger'
);

-- 4) Append face display templates to psim_config (if key exists and templates missing)
DO $$
DECLARE
  cfg jsonb;
  has_face boolean;
  face_templates jsonb := '[
    {
      "id": "face-match",
      "name": "Face Match",
      "match": "exact",
      "event_type": "face.match",
      "visual": "face",
      "image_field": "image_url",
      "fields": [
        {"key": "person_name", "label": "Person", "primary": true},
        {"key": "similarity", "label": "Similarity", "format": "score", "badge": "success"},
        {"key": "device_name", "label": "Device"},
        {"key": "zone", "label": "Zone"},
        {"key": "is_match", "label": "Matched", "format": "bool", "badge": "success"}
      ]
    },
    {
      "id": "face-stranger",
      "name": "Face Stranger",
      "match": "exact",
      "event_type": "face.stranger",
      "visual": "face",
      "image_field": "image_url",
      "fields": [
        {"key": "person_name", "label": "Person", "primary": true},
        {"key": "similarity", "label": "Similarity", "format": "score", "badge": "warning"},
        {"key": "device_name", "label": "Device"},
        {"key": "zone", "label": "Zone"}
      ]
    },
    {
      "id": "face-generic",
      "name": "Face Event",
      "match": "prefix",
      "event_type": "face.",
      "visual": "face",
      "image_field": "image_url",
      "fields": [
        {"key": "person_name", "label": "Person", "primary": true},
        {"key": "similarity", "label": "Similarity", "format": "score"},
        {"key": "device_name", "label": "Device"},
        {"key": "zone", "label": "Zone"}
      ]
    }
  ]'::jsonb;
BEGIN
  SELECT value INTO cfg FROM psim_config WHERE key = 'event_display_templates';
  IF cfg IS NULL THEN
    INSERT INTO psim_config (key, value, updated_at)
    VALUES ('event_display_templates', jsonb_build_object('templates', face_templates), NOW())
    ON CONFLICT (key) DO NOTHING;
    RETURN;
  END IF;

  SELECT EXISTS (
    SELECT 1 FROM jsonb_array_elements(cfg->'templates') t WHERE t->>'id' = 'face-match'
  ) INTO has_face;

  IF NOT has_face THEN
    UPDATE psim_config
    SET value = jsonb_set(cfg, '{templates}', (cfg->'templates') || face_templates),
        updated_at = NOW()
    WHERE key = 'event_display_templates';
  END IF;
END $$;
