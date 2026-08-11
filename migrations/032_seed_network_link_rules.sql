-- Seed network link event rules + display templates (idempotent)
-- Used by PortWatch / psim-monitor → POST /api/v1/events

-- ── Event rules ───────────────────────────────────────────────────────────────
INSERT INTO event_rules (name, description, event_type, conditions, action, action_config, is_active, priority)
SELECT
  'Network Link Down → Incident',
  'Switch port link-down (cable pull / interface down) auto-creates incidents.',
  'network.link_down',
  '{"_match_mode":"exact"}'::jsonb,
  'create_incident',
  '{"severity_inherit":true}'::jsonb,
  TRUE,
  60
WHERE NOT EXISTS (
  SELECT 1 FROM event_rules
  WHERE event_type = 'network.link_down' AND name = 'Network Link Down → Incident'
);

-- link_up is visible in Live Events but does not create a new incident by default
-- (reopen_on_new may reopen a recent link_down incident when configured).

-- ── Display templates ─────────────────────────────────────────────────────────
DO $$
DECLARE
  cfg jsonb;
  tpl jsonb;
  new_templates jsonb := '[
    {
      "id": "network-link-down",
      "name": "Network Link Down",
      "match": "exact",
      "event_type": "network.link_down",
      "visual": "sensor",
      "fields": [
        {"key": "port", "label": "Port", "primary": true},
        {"key": "asset_code", "label": "Asset"},
        {"key": "switch_ip", "label": "Switch"},
        {"key": "if_index", "label": "IfIndex"},
        {"key": "channel", "label": "Channel"},
        {"key": "message", "label": "Detail"},
        {"key": "to_state", "label": "State", "badge": "danger", "format": "capitalize"}
      ]
    },
    {
      "id": "network-link-up",
      "name": "Network Link Up",
      "match": "exact",
      "event_type": "network.link_up",
      "visual": "sensor",
      "fields": [
        {"key": "port", "label": "Port", "primary": true},
        {"key": "asset_code", "label": "Asset"},
        {"key": "switch_ip", "label": "Switch"},
        {"key": "if_index", "label": "IfIndex"},
        {"key": "channel", "label": "Channel"},
        {"key": "message", "label": "Detail"},
        {"key": "to_state", "label": "State", "badge": "vip", "format": "capitalize"}
      ]
    },
    {
      "id": "network-generic",
      "name": "Network Event",
      "match": "prefix",
      "event_type": "network.",
      "visual": "sensor",
      "fields": [
        {"key": "port", "label": "Port", "primary": true},
        {"key": "switch_ip", "label": "Switch"},
        {"key": "message", "label": "Detail"}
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
      tpl := jsonb_build_array(t) || tpl;
    END IF;
  END LOOP;

  UPDATE psim_config
  SET value = jsonb_set(cfg, '{templates}', tpl),
      updated_at = NOW()
  WHERE key = 'event_display_templates';
END $$;
