-- xAI server-side search tools (web/X/document search) billed per 1000 calls.
-- NULL uses the built-in default of 5 USD per 1000 calls; 0 is free.
ALTER TABLE groups ADD COLUMN IF NOT EXISTS search_price_per_1k DECIMAL(20,8);
