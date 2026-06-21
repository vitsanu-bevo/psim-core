-- 028: Extend psim-core devices table with integration fields.
-- Adds integration_ref to link devices to psim-device-hub,
-- and capability_flags to know what actions are available
-- without querying the hub every time.
--
-- design: psim-core stays "thin" — it stores identity and capability summary,
--         the hub stores driver credentials and vendor-specific config.

ALTER TABLE devices
    ADD COLUMN IF NOT EXISTS integration_ref   VARCHAR(255),  -- dh_devices.id in psim-device-hub
    ADD COLUMN IF NOT EXISTS hub_driver        VARCHAR(64),   -- onvif | hikvision | rtsp_generic | mqtt | http_generic
    ADD COLUMN IF NOT EXISTS hub_synced_at     TIMESTAMPTZ,   -- last time capabilities were synced from hub
    ADD COLUMN IF NOT EXISTS capabilities      JSONB NOT NULL DEFAULT '{}',
    -- capabilities JSONB: {snapshot, recording, ptz, audio, events, face, analytics, lock_unlock, arm_disarm, reboot, telemetry}
    ADD COLUMN IF NOT EXISTS stream_slug       VARCHAR(255),  -- bevo-streaming stream slug for HLS
    ADD COLUMN IF NOT EXISTS streaming_id      VARCHAR(255);  -- bevo-streaming stream UUID

COMMENT ON COLUMN devices.integration_ref IS 'ID of corresponding record in psim-device-hub dh_devices table';
COMMENT ON COLUMN devices.hub_driver       IS 'Driver name in psim-device-hub: onvif | hikvision | rtsp_generic | mqtt | http_generic';
COMMENT ON COLUMN devices.capabilities     IS 'Capability flags synced from device-hub: {snapshot,recording,ptz,audio,face,events,...}';
COMMENT ON COLUMN devices.stream_slug      IS 'bevo-streaming stream slug for HLS playback';
COMMENT ON COLUMN devices.streaming_id     IS 'bevo-streaming stream UUID for API calls';

CREATE INDEX IF NOT EXISTS devices_integration_ref_idx ON devices(integration_ref) WHERE integration_ref IS NOT NULL;
CREATE INDEX IF NOT EXISTS devices_capabilities_idx    ON devices USING GIN(capabilities);

-- Seed default empty capabilities for existing devices
UPDATE devices SET capabilities = '{"snapshot":false,"recording":false,"ptz":false,"audio":false,"events":true,"face":false,"analytics":false,"lock_unlock":false,"arm_disarm":false,"reboot":false,"telemetry":false}'
WHERE capabilities = '{}';
