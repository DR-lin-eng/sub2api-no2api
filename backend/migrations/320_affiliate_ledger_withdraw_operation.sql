-- 管理员登记线下提现的幂等标识：同一 operation_id 只对应一条流水。
-- 新列可空且无默认值，ADD COLUMN 不重写表；部分唯一索引只覆盖非空行，存量行全部为 NULL。
ALTER TABLE user_affiliate_ledger
    ADD COLUMN IF NOT EXISTS operation_id VARCHAR(64);

COMMENT ON COLUMN user_affiliate_ledger.operation_id IS '管理员登记线下提现的幂等标识（Idempotency-Key 派生的 SHA-256 十六进制串）；其他流水为 NULL';
COMMENT ON COLUMN user_affiliate_ledger.action IS 'accrue|transfer|refund|withdraw';

CREATE UNIQUE INDEX IF NOT EXISTS idx_user_affiliate_ledger_operation_id
    ON user_affiliate_ledger (operation_id)
    WHERE operation_id IS NOT NULL;
