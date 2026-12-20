package usecase

import (
	"context"
	"fmt"
	"log/slog"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/ent/paymentorder"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
)

// Creation can finish after a callback has accepted payment. Only the unpaid
// pending order may be changed; provider identity was pinned before the call.
func (s *PaymentService) savePaymentCreationDetails(ctx context.Context, order *dbent.PaymentOrder, response *payment.CreatePaymentResponse) error {
	if psStringValue(order.ProviderKey) == payment.TypeBEpusdt && order.PaymentType == payment.TRC20Method && response.CryptoQuote != nil {
		// The gateway can assign an address only after creation. Serialize its
		// assignment with direct reservations before handing out the payment URL.
		tx, err := s.entClient.Tx(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := guardTRC20Owner(ctx, tx.Client(), response.CryptoQuote.Address, payment.TypeBEpusdt); err != nil {
			return err
		}
		if err := persistCreationDetails(ctx, tx.Client(), order, response); err != nil {
			return err
		}
		return tx.Commit()
	}
	return persistCreationDetails(ctx, s.entClient, order, response)
}

func persistCreationDetails(ctx context.Context, client *dbent.Client, order *dbent.PaymentOrder, response *payment.CreatePaymentResponse) error {
	update := client.PaymentOrder.Update().
		Where(paymentorder.IDEQ(order.ID), paymentorder.StatusEQ(payment.OrderStatusPending), paymentorder.PaidAtIsNil()).
		SetNillablePaymentTradeNo(psNilIfEmpty(response.TradeNo)).
		SetNillablePayURL(psNilIfEmpty(response.PayURL)).
		SetNillableQrCode(psNilIfEmpty(response.QRCode))
	if response.CryptoQuote != nil {
		// Persist the actual assigned amount/address together with the trade ID.
		// A callback that beats this write is retried, never applied speculatively.
		order.ProviderSnapshot["crypto_quote"] = *response.CryptoQuote
		update.SetProviderSnapshot(order.ProviderSnapshot)
	}
	n, err := update.Save(ctx)
	if err == nil && n == 0 && response.CryptoQuote != nil {
		return fmt.Errorf("cryptocurrency order closed during checkout")
	}
	if err != nil {
		return fmt.Errorf("update order with payment details: %w", err)
	}
	return nil
}

func (s *PaymentService) markPaymentCreationFailed(ctx context.Context, orderID int64) {
	_, err := s.entClient.PaymentOrder.Update().
		Where(paymentorder.IDEQ(orderID), paymentorder.StatusEQ(payment.OrderStatusPending), paymentorder.PaidAtIsNil()).
		SetStatus(payment.OrderStatusFailed).
		Save(ctx)
	if err != nil {
		slog.Error("mark payment creation failed", "orderID", orderID, "error", err)
	}
}
