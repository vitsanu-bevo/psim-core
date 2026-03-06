-- Enhance incident_activities for FTS, reports, and future AI embedding.

-- 1. Full-text search column (PostgreSQL 12+ GENERATED STORED)
ALTER TABLE incident_activities
  ADD COLUMN IF NOT EXISTS search_vec tsvector
  GENERATED ALWAYS AS (
    to_tsvector('simple',
      COALESCE(content,'') || ' ' || COALESCE(actor,'')
    )
  ) STORED;

CREATE INDEX IF NOT EXISTS idx_activities_fts
  ON incident_activities USING GIN(search_vec);

-- 2. Metadata GIN index (for filtering by type, mentions, etc.)
CREATE INDEX IF NOT EXISTS idx_activities_meta
  ON incident_activities USING GIN(metadata);

-- 3. Monthly bucketing index (for date-range report queries)
CREATE INDEX IF NOT EXISTS idx_activities_month
  ON incident_activities (date_trunc('month', created_at), incident_id);

-- 4. ai_embedding_id — placeholder for future Qdrant vector ID
--    Stored here so we can skip re-embedding already-indexed comments.
ALTER TABLE incident_activities
  ADD COLUMN IF NOT EXISTS ai_embedding_id VARCHAR(100);

-- 5. Materialized view: one row per incident, pre-aggregated for reports.
--    REFRESH with: REFRESH MATERIALIZED VIEW CONCURRENTLY incident_report_summary
CREATE MATERIALIZED VIEW IF NOT EXISTS incident_report_summary AS
SELECT
  i.id                                                             AS incident_id,
  i.title,
  i.severity,
  i.status,
  i.source,
  i.assignee,
  i.tags,
  i.created_at,

  -- Comment metrics
  COUNT(a.id)  FILTER (WHERE a.type = 'comment')                  AS comment_count,
  COUNT(a.id)  FILTER (WHERE a.type = 'alert_sent')               AS call_count,
  COUNT(a.id)  FILTER (WHERE a.type = 'status_change')            AS status_change_count,

  -- Time-to-acknowledge (MTTA) in minutes
  ROUND(
    EXTRACT(EPOCH FROM (
      MIN(a.created_at) FILTER (
        WHERE a.type = 'status_change'
        AND   a.metadata->>'to' = 'acknowledged'
      ) - i.created_at
    )) / 60
  )                                                                AS mtta_minutes,

  -- Time-to-resolve (MTTR) in minutes
  ROUND(
    EXTRACT(EPOCH FROM (
      MIN(a.created_at) FILTER (
        WHERE a.type = 'status_change'
        AND   a.metadata->>'to' = 'resolved'
      ) - i.created_at
    )) / 60
  )                                                                AS mttr_minutes,

  -- Concatenated comment narrative (for AI summarisation / report body)
  STRING_AGG(
    '[' || TO_CHAR(a.created_at AT TIME ZONE 'UTC', 'HH24:MI') || '] '
    || a.actor || ': ' || a.content,
    E'\n' ORDER BY a.created_at
  ) FILTER (WHERE a.type = 'comment')                             AS comment_narrative,

  -- All actors who participated
  ARRAY_AGG(DISTINCT a.actor) FILTER (WHERE a.actor <> 'system') AS participants

FROM incidents i
LEFT JOIN incident_activities a ON a.incident_id = i.id
GROUP BY i.id, i.title, i.severity, i.status, i.source, i.assignee, i.tags, i.created_at;

-- Unique index required for CONCURRENTLY refresh
CREATE UNIQUE INDEX IF NOT EXISTS uidx_report_summary_incident
  ON incident_report_summary(incident_id);
