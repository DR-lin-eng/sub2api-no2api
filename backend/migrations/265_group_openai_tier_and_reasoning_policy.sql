-- Group-level OpenAI service-tier forcing, Fast-at-Standard billing and the
-- reasoning ceiling over-limit action (upstream #6443/#6444/#6447/#8812).
-- Defaults keep the previous behaviour for existing groups: no forced tier,
-- Fast billed at its own price, and explicit efforts above the ceiling are
-- downgraded. Columns are NOT NULL with constant defaults so the ALTER is a
-- metadata-only change on PostgreSQL 11+ and old replicas can keep running.
ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS max_reasoning_effort_over_limit VARCHAR(20) NOT NULL DEFAULT 'downgrade',
    ADD COLUMN IF NOT EXISTS force_openai_fast BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS force_openai_ultrafast BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS free_openai_fast BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN groups.max_reasoning_effort_over_limit IS
    'Action when an explicit reasoning effort exceeds max_reasoning_effort: downgrade or deny';
COMMENT ON COLUMN groups.force_openai_fast IS
    'Force OpenAI gateway requests in this group to use service_tier=priority before global Fast/Flex policy evaluation';
COMMENT ON COLUMN groups.force_openai_ultrafast IS
    'Force service_tier=ultrafast for models that support Ultrafast; takes precedence over force_openai_fast';
COMMENT ON COLUMN groups.free_openai_fast IS
    'Bill OpenAI Fast/Ultrafast requests at the Standard tier price for users while keeping upstream cost accounting';
