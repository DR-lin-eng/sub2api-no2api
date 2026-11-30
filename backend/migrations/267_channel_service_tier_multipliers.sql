-- Optional channel-level OpenAI service-tier multipliers (upstream #5851/#8914).
-- NULL keeps the default tier multiplier (Fast 2x, Flex 0.5x, model Ultrafast
-- card), so existing channel pricing bills unchanged during a rolling upgrade.
ALTER TABLE channel_model_pricing
    ADD COLUMN IF NOT EXISTS fast_multiplier NUMERIC(12,6),
    ADD COLUMN IF NOT EXISTS flex_multiplier NUMERIC(12,6),
    ADD COLUMN IF NOT EXISTS ultrafast_multiplier NUMERIC(12,6);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'channel_model_pricing_tier_multipliers_positive'
          AND conrelid = 'channel_model_pricing'::regclass
    ) THEN
        ALTER TABLE channel_model_pricing
            ADD CONSTRAINT channel_model_pricing_tier_multipliers_positive
            CHECK ((fast_multiplier IS NULL OR fast_multiplier > 0)
               AND (flex_multiplier IS NULL OR flex_multiplier > 0)
               AND (ultrafast_multiplier IS NULL OR ultrafast_multiplier > 0)) NOT VALID;
    END IF;
END $$;

COMMENT ON COLUMN channel_model_pricing.fast_multiplier IS
    'Optional OpenAI Fast (priority) multiplier on Standard channel prices; NULL uses the default';
COMMENT ON COLUMN channel_model_pricing.flex_multiplier IS
    'Optional OpenAI Flex multiplier on Standard channel prices; NULL uses the default';
COMMENT ON COLUMN channel_model_pricing.ultrafast_multiplier IS
    'Optional OpenAI Ultrafast multiplier on Standard channel prices; NULL uses the model default';
