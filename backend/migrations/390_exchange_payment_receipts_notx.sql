-- Transaction and bill IDs are independent across exchanges. One statement
-- row must not settle multiple orders even across merchants or currencies.
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS payment_orders_exchange_receipt_uidx
    ON payment_orders (provider_key, payment_trade_no)
    WHERE provider_key IN ('binance', 'okx')
      AND paid_at IS NOT NULL AND payment_trade_no <> '';

CREATE INDEX CONCURRENTLY IF NOT EXISTS payment_orders_exchange_reservations_idx
    ON payment_orders (provider_key, payment_type, (provider_snapshot->>'merchant_id'), expires_at)
    WHERE provider_key IN ('binance', 'okx');

CREATE INDEX CONCURRENTLY IF NOT EXISTS payment_orders_exchange_pending_idx
    ON payment_orders (id, expires_at)
    WHERE provider_key IN ('binance', 'okx') AND paid_at IS NULL;
