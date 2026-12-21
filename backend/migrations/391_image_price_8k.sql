-- Nullable override. Keep the existing video exemptions and avoid a table scan.
ALTER TABLE groups ADD COLUMN IF NOT EXISTS image_price_8k DECIMAL(20,8);
ALTER TABLE usage_logs
    DROP CONSTRAINT IF EXISTS usage_logs_image_billing_size_check,
    ADD CONSTRAINT usage_logs_image_billing_size_check CHECK (
        image_count <= 0
        OR billing_mode = 'video'
        OR COALESCE(video_count, 0) > 0
        OR (image_size IS NOT NULL AND image_size IN ('1K', '2K', '4K', '8K', 'mixed'))
    ) NOT VALID;
