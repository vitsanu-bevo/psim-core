-- Add incident rule for VIP LPR detections (idempotent)
INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Camera LPR VIP → Incident',
  'VIP vehicle arrival detected by LPR.',
  'camera.lpr_vip',
  '{"_match_mode":"prefix"}',
  'create_incident',
  '{"severity_inherit":true}',
  TRUE,
  74
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'camera.lpr_vip'
);
