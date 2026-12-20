-- A chain transaction or gateway order may settle at most one local order.
-- Existing fiat providers and pending orders are outside this index.
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS payment_orders_crypto_receipt_uidx
    ON payment_orders (provider_key, payment_trade_no)
    WHERE provider_key IN ('crypto', 'bepusdt', 'binancepay')
      AND paid_at IS NOT NULL AND payment_trade_no <> '';

CREATE INDEX CONCURRENTLY IF NOT EXISTS payment_orders_wallet_reservations_idx
    ON payment_orders (qr_code, expires_at)
    WHERE provider_key = 'crypto';

CREATE INDEX CONCURRENTLY IF NOT EXISTS payment_orders_crypto_pending_idx
    ON payment_orders (id, expires_at)
    WHERE provider_key IN ('crypto', 'bepusdt', 'binancepay') AND paid_at IS NULL;
