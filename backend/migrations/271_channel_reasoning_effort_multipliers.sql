-- Optional per-reasoning-effort billing multipliers for channel token pricing
-- (upstream #7412). The constant default is metadata-only on PostgreSQL 11+, so
-- the column is added without rewriting the table. An empty map bills every
-- effort at 1x, which keeps existing channel pricing unchanged after upgrade.
ALTER TABLE channel_model_pricing
    ADD COLUMN IF NOT EXISTS reasoning_effort_multipliers JSONB NOT NULL DEFAULT '{}'::jsonb;

COMMENT ON COLUMN channel_model_pricing.reasoning_effort_multipliers IS
    'Billing multipliers keyed by the final forwarded reasoning effort; omitted efforts bill at 1x';
