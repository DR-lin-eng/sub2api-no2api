package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/ent/paymentorder"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment/provider"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

func prepareCryptoQuote(ctx context.Context, sel *payment.InstanceSelection, settings payment.CryptoSettlement, amount string, timeout int) error {
	current, err := payment.CryptoSettings(sel.ProviderKey, sel.Config)
	if err != nil || current != settings || sel.SupportedTypes != current.Method {
		return cryptoSettingsConflict()
	}
	if sel.ProviderKey == payment.TypeBEpusdt && timeout > 0 && (timeout < 3 || timeout > 60) {
		return infraerrors.BadRequest("BEPUSDT_TIMEOUT", "BEpusdt requires an order timeout between 3 and 60 minutes")
	}
	if payment.IsExchange(sel.ProviderKey) {
		if err := verifyExchangeAccount(ctx, sel.ProviderKey, sel.Config); err != nil {
			return err
		}
	}
	q, err := provider.QuoteCrypto(ctx, current, amount)
	if err != nil {
		return infraerrors.ServiceUnavailable("CRYPTO_RATE_UNAVAILABLE", "cryptocurrency exchange rate unavailable")
	}
	if sel.ProviderKey == payment.TypeCrypto {
		q.Address = strings.TrimSpace(sel.Config["address"])
	}
	if payment.IsExchange(sel.ProviderKey) {
		q.ReceiverID = sel.Config["uid"]
	}
	sel.CryptoQuote = q
	return nil
}

func sameCryptoSelection(current map[string]string, sel *payment.InstanceSelection) bool {
	cfg := maps.Clone(sel.Config)
	delete(cfg, "paymentMode")
	return maps.Equal(current, cfg)
}

// PaymentOrderCryptoQuote is an explicit allowlist projection, never the raw
// provider snapshot. JSONB loads as a map, newly created orders retain a struct.
func PaymentOrderCryptoQuote(o *dbent.PaymentOrder) *payment.CryptoQuote {
	if o == nil || !payment.IsCryptoProvider(psStringValue(o.ProviderKey)) {
		return nil
	}
	var quote payment.CryptoQuote
	switch raw := o.ProviderSnapshot["crypto_quote"].(type) {
	case payment.CryptoQuote:
		quote = raw
	case map[string]any:
		data, err := json.Marshal(raw)
		if err != nil || json.Unmarshal(data, &quote) != nil {
			return nil
		}
	default:
		return nil
	}
	if quote.Asset == "" || quote.Network == "" || quote.Amount == "" || quote.Rate == "" {
		return nil
	}
	return &quote
}

// A fiat tolerance is never valid for a token transfer. Only after exact
// settlement in the frozen crypto units may the original fiat pay amount be
// used by the common limits, accounting and fulfillment code.
func validateCryptoReceipt(o *dbent.PaymentOrder, n *payment.PaymentNotification, key string, verified bool) error {
	q := PaymentOrderCryptoQuote(o)
	snapshot := psOrderProviderSnapshot(o)
	md := n.Metadata
	if q == nil || snapshot == nil || snapshot.ProviderKey != key || snapshot.MerchantID == "" || md["merchant_id"] != snapshot.MerchantID ||
		snapshot.ProviderInstanceID == "" || md["instance_id"] != snapshot.ProviderInstanceID || md["order_id"] != o.OutTradeNo || n.TradeNo == "" ||
		md["currency"] != snapshot.Currency || md["asset"] != q.Asset || md["network"] != q.Network || md["address"] != q.Address ||
		md["crypto_amount"] != q.Amount || (!verified && md["notification_source"] != "upstream_query") {
		return errors.New("cryptocurrency receipt does not match the reserved order")
	}
	if payment.IsDirectTransfer(key) {
		if payment.IsExchange(key) && (q.ReceiverID == "" || md["receiver_id"] != q.ReceiverID) {
			return errors.New("exchange receiver mismatch")
		}
		if verified || (key == payment.TypeCrypto && q.Address == "") || (o.PaymentTradeNo != "" && n.TradeNo != o.PaymentTradeNo) {
			return errors.New("invalid wallet confirmation")
		}
		return nil
	}
	if n.TradeNo != o.PaymentTradeNo || o.PaymentTradeNo == "" {
		return errors.New("cryptocurrency trade ID mismatch")
	}
	if key == payment.TypeBEpusdt && (q.Address == "" || n.Amount != o.PayAmount) {
		return errors.New("BEpusdt fiat amount or destination mismatch")
	}
	return nil
}

const cryptoReconcileBatchSize = 100

// Rotate through a bounded batch independently of Alipay/WeChat. Wallet
// receipts can become solid after expiry, even if broadcast before checkout
// ended. Keep looking during the normal recovery window, never extend the
// transfer window itself.
func (s *PaymentService) reconcileCryptoOrders(ctx context.Context) error {
	now := time.Now()
	orders, err := s.entClient.PaymentOrder.Query().Where(
		paymentorder.IDGT(s.cryptoReconcileCursor.Load()),
		paymentorder.Or(paymentorder.ProviderKeyIn(payment.TypeCrypto, payment.TypeBEpusdt, payment.TypeBinancePay),
			paymentorder.ProviderKeyIn(payment.TypeBinance, payment.TypeOKX)),
		paymentorder.PaidAtIsNil(),
		paymentorder.Or(
			paymentorder.And(paymentorder.StatusEQ(payment.OrderStatusPending), paymentorder.ExpiresAtGT(now)),
			paymentorder.And(paymentorder.StatusIn(payment.OrderStatusCancelled, payment.OrderStatusExpired), paymentorder.ExpiresAtGT(now.Add(-payment.OrderRecoveryWindow))),
		)).Order(dbent.Asc(paymentorder.FieldID)).Limit(cryptoReconcileBatchSize).All(ctx)
	if err != nil {
		return err
	}
	for _, order := range orders {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.cryptoReconcileCursor.Store(order.ID)
		s.reconcilePaid(ctx, order)
	}
	if len(orders) < cryptoReconcileBatchSize {
		s.cryptoReconcileCursor.Store(0)
	}
	return nil
}
