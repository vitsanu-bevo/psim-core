-- Seed default event rules (idempotent — skip if rules already exist)
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM event_rules LIMIT 1) THEN

    -- Also ensure match_mode column exists in conditions (no schema change needed;
    -- we store _match_mode inside the conditions JSONB field)

    INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority) VALUES
      ('Alarm Events → Incident',
       'All alarm.* events (fire, panic, fence tamper, drone, etc.) auto-create incidents.',
       'alarm.',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       TRUE, 100),

      ('Incident Events → Incident',
       'incident.* events such as patrol_missed auto-create incidents.',
       'incident.',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       TRUE, 90),

      ('Access Denied → Incident',
       'access.denied events (after-hours, restricted zone) auto-create incidents.',
       'access.denied',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       TRUE, 80),

      ('Access Restricted Zone → Incident',
       'Person entered restricted zone.',
       'access.restricted_zone',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       TRUE, 80),

      ('Camera LPR Alert → Incident',
       'LPR blacklisted vehicle detected.',
       'camera.lpr_alert',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       TRUE, 75),

      ('Camera Weapon Detected → Incident',
       'Armed person / weapon detected by AI camera.',
       'camera.weapon_detected',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       TRUE, 75),

      ('Camera Intrusion → Incident',
       'camera.intrusion events auto-create incidents.',
       'camera.intrusion',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       TRUE, 70),

      ('Camera Loitering → Incident',
       'Suspicious loitering detected.',
       'camera.loitering',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       TRUE, 65),

      ('Camera Tailgating → Incident',
       'Vehicle tailgating at gate.',
       'camera.tailgating',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       TRUE, 65),

      ('Camera Abandoned Object → Incident',
       'Abandoned / suspicious object detected.',
       'camera.abandoned_object',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       TRUE, 65),

      ('Camera Motion → Incident',
       'camera.motion_detected / camera.motion events auto-create incidents. Disabled by default.',
       'camera.motion',
       '{"_match_mode":"prefix"}',
       'create_incident',
       '{"severity_inherit":true}',
       FALSE, 60);

  END IF;
END
$$;
