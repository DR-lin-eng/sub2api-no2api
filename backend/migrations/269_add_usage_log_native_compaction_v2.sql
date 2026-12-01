-- Native OpenAI remote compaction v2 marker, orthogonal to request_type.
-- A constant default is metadata-only on PostgreSQL 11+, so existing rows are not rewritten.
-- No index: the flag is only used as an extra predicate inside time-range queries.
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS native_compaction_v2 BOOLEAN NOT NULL DEFAULT FALSE;
