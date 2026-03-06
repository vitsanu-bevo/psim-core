-- Clean incidents table: remove UI-specific columns
-- These values are computed at API layer, not stored in DB
ALTER TABLE incidents DROP COLUMN IF EXISTS sla_clock;
ALTER TABLE incidents DROP COLUMN IF EXISTS mtta;
ALTER TABLE incidents DROP COLUMN IF EXISTS age;
ALTER TABLE incidents DROP COLUMN IF EXISTS camera_id;
ALTER TABLE incidents DROP COLUMN IF EXISTS snapshot_url;
ALTER TABLE incidents DROP COLUMN IF EXISTS lat;
ALTER TABLE incidents DROP COLUMN IF EXISTS lng;

-- Clean existing data
TRUNCATE incidents CASCADE;
TRUNCATE events CASCADE;
