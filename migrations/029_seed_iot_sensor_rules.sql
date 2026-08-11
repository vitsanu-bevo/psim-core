-- Seed IoT / sensor alert event rules + display templates (idempotent)

-- ── Event rules: sensor.*_alert → create_incident ─────────────────────────────
INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'PM2.5 Alert → Incident',
  'PM2.5 threshold exceeded events auto-create incidents.',
  'sensor.pm25_alert',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  55
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'sensor.pm25_alert' AND name = 'PM2.5 Alert → Incident'
);

INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Air Quality Alert → Incident',
  'Air quality / AQI threshold exceeded events auto-create incidents.',
  'sensor.air_quality_alert',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  55
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'sensor.air_quality_alert' AND name = 'Air Quality Alert → Incident'
);

INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Wind Alert → Incident',
  'High wind speed events auto-create incidents.',
  'sensor.wind_alert',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  50
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'sensor.wind_alert' AND name = 'Wind Alert → Incident'
);

INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Temperature Alert → Incident',
  'Temperature anomaly events auto-create incidents.',
  'sensor.temperature_alert',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  50
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'sensor.temperature_alert' AND name = 'Temperature Alert → Incident'
);

INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Water Leak → Incident',
  'Water leak sensor events auto-create incidents.',
  'sensor.water_leak',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  50
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules WHERE event_type = 'sensor.water_leak' AND name = 'Water Leak → Incident'
);

-- ── Display templates: prepend IoT-specific templates before sensor-generic ───
DO $$
DECLARE
  cfg jsonb;
  tpl jsonb;
  new_templates jsonb := '[
    {
      "id": "sensor-pm25-alert",
      "name": "PM2.5 Alert",
      "match": "exact",
      "event_type": "sensor.pm25_alert",
      "visual": "sensor",
      "fields": [
        {"key": "pm25_ugm3", "label": "PM2.5", "primary": true},
        {"key": "threshold_ugm3", "label": "Threshold"},
        {"key": "aqi", "label": "AQI"},
        {"key": "unit", "label": "Unit"},
        {"key": "sensor_id", "label": "Sensor"},
        {"key": "status", "label": "Status", "badge": "danger", "format": "capitalize"}
      ]
    },
    {
      "id": "sensor-air-quality-alert",
      "name": "Air Quality Alert",
      "match": "exact",
      "event_type": "sensor.air_quality_alert",
      "visual": "sensor",
      "fields": [
        {"key": "aqi", "label": "AQI", "primary": true},
        {"key": "threshold_aqi", "label": "Threshold"},
        {"key": "pm25_ugm3", "label": "PM2.5"},
        {"key": "co2_ppm", "label": "CO2 ppm"},
        {"key": "humidity_pct", "label": "Humidity %"},
        {"key": "sensor_id", "label": "Sensor"},
        {"key": "status", "label": "Status", "badge": "danger", "format": "capitalize"}
      ]
    },
    {
      "id": "sensor-wind-alert",
      "name": "Wind Speed Alert",
      "match": "exact",
      "event_type": "sensor.wind_alert",
      "visual": "sensor",
      "fields": [
        {"key": "wind_speed_kmh", "label": "Wind", "primary": true},
        {"key": "threshold_kmh", "label": "Threshold"},
        {"key": "direction", "label": "Direction"},
        {"key": "unit", "label": "Unit"},
        {"key": "sensor_id", "label": "Sensor"},
        {"key": "status", "label": "Status", "badge": "warning", "format": "capitalize"}
      ]
    }
  ]'::jsonb;
  existing_ids text[];
  t jsonb;
BEGIN
  SELECT value INTO cfg FROM psim_config WHERE key = 'event_display_templates';
  IF cfg IS NULL THEN
    INSERT INTO psim_config (key, value, updated_at)
    VALUES ('event_display_templates', jsonb_build_object('templates', new_templates), NOW())
    ON CONFLICT (key) DO NOTHING;
    RETURN;
  END IF;

  SELECT array_agg(x->>'id') INTO existing_ids
  FROM jsonb_array_elements(COALESCE(cfg->'templates', '[]'::jsonb)) AS x;

  tpl := COALESCE(cfg->'templates', '[]'::jsonb);

  FOR t IN SELECT * FROM jsonb_array_elements(new_templates)
  LOOP
    IF existing_ids IS NULL OR NOT (t->>'id' = ANY(existing_ids)) THEN
      -- Insert before sensor-generic if present, else append
      tpl := tpl || jsonb_build_array(t);
    END IF;
  END LOOP;

  UPDATE psim_config
  SET value = jsonb_set(cfg, '{templates}', tpl),
      updated_at = NOW()
  WHERE key = 'event_display_templates';
END $$;
