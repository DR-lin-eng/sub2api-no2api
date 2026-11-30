-- OpenAI cache-write lifetimes (upstream #8606/#8174) and per-lifetime channel
-- cache-write prices. Usage buckets default to 0 so old rows keep billing from
-- the aggregate cache_creation_tokens; NULL prices keep the flat
-- cache_write_price, so existing channel cards bill unchanged.
ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS cache_creation_30m_tokens INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS cache_creation_12h_tokens INTEGER NOT NULL DEFAULT 0;

ALTER TABLE channel_model_pricing
    ADD COLUMN IF NOT EXISTS cache_write_1h_price NUMERIC(20,12),
    ADD COLUMN IF NOT EXISTS cache_write_12h_price NUMERIC(20,12);

ALTER TABLE channel_pricing_intervals
    ADD COLUMN IF NOT EXISTS cache_write_1h_price NUMERIC(20,12),
    ADD COLUMN IF NOT EXISTS cache_write_12h_price NUMERIC(20,12);

ALTER TABLE channel_account_stats_model_pricing
    ADD COLUMN IF NOT EXISTS cache_write_1h_price NUMERIC(20,12),
    ADD COLUMN IF NOT EXISTS cache_write_12h_price NUMERIC(20,12);

ALTER TABLE channel_account_stats_pricing_intervals
    ADD COLUMN IF NOT EXISTS cache_write_1h_price NUMERIC(20,12),
    ADD COLUMN IF NOT EXISTS cache_write_12h_price NUMERIC(20,12);

COMMENT ON COLUMN channel_model_pricing.cache_write_1h_price IS
    'Anthropic 1h cache write price per token; NULL keeps cache_write_price';
COMMENT ON COLUMN channel_model_pricing.cache_write_12h_price IS
    'OpenAI 12h cache write price per token; NULL keeps cache_write_price';
