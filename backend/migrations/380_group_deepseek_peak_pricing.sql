-- DeepSeek default prices follow the official peak/off-peak schedule unless
-- the group turns it off; then the off-peak price applies all day.
ALTER TABLE groups ADD COLUMN IF NOT EXISTS deepseek_peak_pricing_enabled BOOLEAN NOT NULL DEFAULT TRUE;
