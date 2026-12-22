-- SQL-owned video ledger. Keep the original token reservation with the
-- amount and currency so later price or provider changes cannot reprice it.
-- Existing rows and older writers retain the legacy estimator (zero).
ALTER TABLE video_balance_holds
    ADD COLUMN IF NOT EXISTS reserved_output_tokens INTEGER NOT NULL DEFAULT 0;
