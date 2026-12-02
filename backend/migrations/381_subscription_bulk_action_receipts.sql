-- The batch response may expire or fail to persist independently of these
-- receipts. Keep each successful item and its receipt in the same transaction.
CREATE TABLE IF NOT EXISTS subscription_bulk_action_receipts (
    operation_id VARCHAR(64) NOT NULL,
    subscription_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (operation_id, subscription_id)
);
