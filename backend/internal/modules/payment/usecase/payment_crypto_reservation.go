package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/sqljson"
	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/ent/paymentorder"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/shopspring/decimal"
)

const transferReuseDelay = 24 * time.Hour

func lockTransferDestination(ctx context.Context, tx *dbent.Client, identity string) error {
	if tx.Driver().Dialect() == dialect.Postgres {
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(172668312, hashtext($1::text))", identity); err != nil {
			return fmt.Errorf("lock transfer destination: %w", err)
		}
	}
	return nil
}

// BEpusdt can assign an address dynamically. Never monitor the same TRC20
// destination simultaneously through two independent sources of receipts.
func guardTRC20Owner(ctx context.Context, tx *dbent.Client, address, key string) error {
	if address == "" {
		return errors.New("missing TRC20 receiving address")
	}
	if err := lockTransferDestination(ctx, tx, address); err != nil {
		return err
	}
	other := payment.TypeBEpusdt
	if key == payment.TypeBEpusdt {
		other = payment.TypeCrypto
	}
	conflict, err := tx.PaymentOrder.Query().Where(paymentorder.ProviderKeyEQ(other), paymentorder.PaymentTypeEQ(payment.TRC20Method),
		paymentorder.QrCodeEQ(address), paymentorder.ExpiresAtGTE(time.Now().Add(-transferReuseDelay))).Exist(ctx)
	if err != nil {
		return fmt.Errorf("check TRC20 address owner: %w", err)
	}
	if conflict {
		return infraerrors.Conflict("CRYPTO_ADDRESS_CONFLICT", "TRC20 wallet must be dedicated to a single payment channel")
	}
	return nil
}

// Called inside checkout after the user and merchant row locks. A single UID
// or destination may be configured on multiple instances. Cancelled and paid
// quotes also retain their amounts, reducing late-transfer ambiguity.
func reserveTransferAmount(ctx context.Context, tx *dbent.Client, sel *payment.InstanceSelection) error {
	q := sel.CryptoQuote
	if q == nil || (q.Address == "" && q.ReceiverID == "") {
		return errors.New("missing transfer reservation")
	}
	amount, err := payment.ParseCryptoDecimal(q.Amount)
	if err != nil || !amount.IsPositive() {
		return errors.New("invalid transfer amount")
	}
	query := tx.PaymentOrder.Query().Where(paymentorder.ProviderKeyEQ(sel.ProviderKey),
		paymentorder.PaymentTypeEQ(sel.SupportedTypes), paymentorder.ExpiresAtGTE(time.Now().Add(-transferReuseDelay)))
	if payment.IsExchange(sel.ProviderKey) {
		identity := payment.CryptoMerchantIdentity(sel.ProviderKey, sel.Config)
		if err := lockTransferDestination(ctx, tx, identity); err != nil {
			return err
		}
		query.Where(func(s *sql.Selector) {
			s.Where(sqljson.ValueEQ(paymentorder.FieldProviderSnapshot, identity, sqljson.Path("merchant_id")))
		})
	} else {
		if err := guardTRC20Owner(ctx, tx, q.Address, payment.TypeCrypto); err != nil {
			return err
		}
		query.Where(paymentorder.QrCodeEQ(q.Address))
	}

	// Only select the overlapping range, never thousands of full snapshots.
	// An unreadable numeric value is a storage error, not a free reservation.
	const maxSuffix = 999
	upper := amount.Add(decimal.New(maxSuffix, -6))
	amountExpr := func(s *sql.Selector) string {
		snapshot := s.C(paymentorder.FieldProviderSnapshot)
		if s.Dialect() == dialect.SQLite {
			return "json_extract(" + snapshot + ",'$.crypto_quote.amount')"
		}
		return "(" + snapshot + "->'crypto_quote'->>'amount')"
	}
	query.Where(func(s *sql.Selector) {
		expr := "CAST(" + amountExpr(s) + " AS numeric)"
		s.Where(sql.P(func(b *sql.Builder) {
			b.WriteString(expr + " BETWEEN CAST(").Arg(amount.String()).WriteString(" AS numeric) AND CAST(").Arg(upper.String()).WriteString(" AS numeric)")
		}))
	})
	var reserved []struct {
		Amount string `json:"amount"`
	}
	err = query.Limit(maxSuffix+1).Select().Aggregate(func(s *sql.Selector) string { return sql.As(amountExpr(s), "amount") }).Scan(ctx, &reserved)
	if err != nil {
		return fmt.Errorf("read transfer reservations: %w", err)
	}
	used := make(map[string]struct{}, len(reserved))
	for _, r := range reserved {
		used[r.Amount] = struct{}{}
	}
	// Both exchange and TRC20 amounts have six decimal places. Only add a
	// suffix on collision, capped at 0.000999 units and 1% of the base amount.
	for suffix := int64(0); suffix <= maxSuffix; suffix++ {
		extra := decimal.New(suffix, -6)
		if extra.GreaterThan(amount.Shift(-2)) {
			break
		}
		candidate := amount.Add(extra).String()
		if _, exists := used[candidate]; !exists {
			q.Amount = candidate
			return nil
		}
	}
	return infraerrors.TooManyRequests("CRYPTO_WALLET_BUSY", "no unique transfer amount available")
}
