-- Seed additional IoT sensor alert rules (humidity, fire, gas, heat)
-- temperature_alert / water_leak already seeded in 029

INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Humidity Alert → Incident',
  'High humidity events auto-create incidents.',
  'sensor.humidity_alert',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  48
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'sensor.humidity_alert'
);

INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Fire Alert → Incident',
  'Fire / smoke detection events auto-create incidents.',
  'sensor.fire_alert',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  95
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'sensor.fire_alert'
);

INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Gas Alert → Incident',
  'Gas leak / high concentration events auto-create incidents.',
  'sensor.gas_alert',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  90
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'sensor.gas_alert'
);

INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Heat Alert → Incident',
  'Thermal / heat excess events auto-create incidents.',
  'sensor.heat_alert',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  70
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'sensor.heat_alert'
);
