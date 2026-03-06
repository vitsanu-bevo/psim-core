-- Seed WebSocket server connection config (idempotent)
INSERT INTO psim_config (key, value, updated_at)
VALUES (
  'ws.server',
  '{
    "auto_detect": true,
    "protocol":    "ws",
    "host":        "",
    "port":        3400,
    "path":        "/ws",
    "username":    "",
    "password":    ""
  }',
  NOW()
)
ON CONFLICT (key) DO NOTHING;
