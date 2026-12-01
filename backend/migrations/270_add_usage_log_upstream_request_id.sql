-- Direct upstream request identifier, read only from the response header named
-- by accounts.extra.upstream_request_id_header. Diagnostic metadata; never an
-- idempotency key. Nullable without a default: metadata-only on PostgreSQL 11+.
-- No index: nothing filters on it, so an index would only add write cost.
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS upstream_request_id VARCHAR(128);
