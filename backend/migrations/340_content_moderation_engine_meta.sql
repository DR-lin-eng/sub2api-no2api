-- Records which moderation engine, model and rule set produced each log row.
-- Nullable JSONB metadata column: no table rewrite, older rows stay NULL.
ALTER TABLE content_moderation_logs ADD COLUMN IF NOT EXISTS engine_meta JSONB;
