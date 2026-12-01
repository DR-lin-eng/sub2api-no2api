-- Client-requested reasoning effort before group policy rewriting.
-- Written only when it differs from reasoning_effort, so most rows stay NULL.
-- Nullable without a default: metadata-only on PostgreSQL 11+, no table rewrite.
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS requested_reasoning_effort VARCHAR(20);
