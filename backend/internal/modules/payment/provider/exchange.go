package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
)

// Exchange collects peer-to-peer transfers using read-only account history.
// Binance Pay merchant checkout has an independent protocol and credentials.
type Exchange struct {
	cryptoGateway
	uid, apiKey, secret, passphrase, origin string
	cacheKey                                string
}

var (
	exchangeUID       = regexp.MustCompile(`^[1-9][0-9]{0,31}$`)
	exchangeReceiptID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,112}$`)
	exchangeAccounts  cryptoFetchCache[string]
	exchangeHistory   cryptoFetchCache[[]exchangeReceipt]
)

type exchangeReceipt struct {
	id     string
	asset  string
	amount string
	at     time.Time
}

func NewExchange(key, id string, cfg map[string]string) (*Exchange, error) {
	if !payment.IsExchange(key) || !exchangeUID.MatchString(cfg["uid"]) {
		return nil, errors.New("invalid exchange UID")
	}
	if err := cryptoRequired(cfg, "apiKey", "secretKey"); err != nil {
		return nil, err
	}
	gateway, err := newCryptoGateway(key, id, cfg)
	if err != nil {
		return nil, err
	}
	origin := "https://api.binance.com"
	if key == payment.TypeOKX {
		if err := cryptoRequired(cfg, "passphrase"); err != nil {
			return nil, err
		}
		switch cfg["region"] {
		case "", "global":
			origin = "https://www.okx.com"
		case "us":
			origin = "https://us.okx.com"
		case "eea":
			origin = "https://eea.okx.com"
		default:
			return nil, errors.New("unsupported OKX region")
		}
	}
	digest := sha256.Sum256([]byte(origin + "\x00" + cfg["uid"] + "\x00" + cfg["apiKey"] + "\x00" + cfg["secretKey"] + "\x00" + cfg["passphrase"]))
	return &Exchange{cryptoGateway: gateway, uid: cfg["uid"], apiKey: cfg["apiKey"], secret: cfg["secretKey"],
		passphrase: cfg["passphrase"], origin: origin, cacheKey: hex.EncodeToString(digest[:])}, nil
}

func (e *Exchange) Name() string { return e.settlement.Network }

func (e *Exchange) CheckAccount(ctx context.Context) error {
	uid, err := exchangeAccounts.fetch(ctx, e.cacheKey, time.Minute, 8*time.Second, func(ctx context.Context) (*string, error) {
		if e.key == payment.TypeOKX {
			return e.okxUID(ctx)
		}
		return e.binanceUID(ctx)
	})
	if err != nil {
		return err
	}
	if *uid != e.uid {
		return errors.New("exchange UID does not match account credentials")
	}
	return nil
}

func (e *Exchange) CreatePayment(ctx context.Context, req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	if err := e.validateQuote(req); err != nil {
		return nil, err
	}
	if req.CryptoQuote.ReceiverID != e.uid || req.CryptoQuote.Address != "" {
		return nil, errors.New("exchange receiver mismatch")
	}
	if err := e.CheckAccount(ctx); err != nil {
		return nil, err
	}
	return &payment.CreatePaymentResponse{Currency: e.settlement.Currency, CryptoQuote: req.CryptoQuote}, nil
}

func (*Exchange) VerifyNotification(context.Context, string, map[string]string) (*payment.PaymentNotification, error) {
	return nil, errors.New("exchange transfers do not accept inbound callbacks")
}

func (*Exchange) QueryOrder(context.Context, string) (*payment.QueryOrderResponse, error) {
	return nil, errors.New("exchange lookup requires a reserved quote")
}

func (e *Exchange) QueryWalletOrder(ctx context.Context, orderID string, q payment.CryptoQuote, created, expires time.Time) (*payment.QueryOrderResponse, error) {
	if q.ReceiverID != e.uid || q.Asset != e.settlement.Asset || q.Network != e.settlement.Network || q.Address != "" || !expires.After(created) {
		return nil, errors.New("invalid exchange transfer order")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if err := e.CheckAccount(ctx); err != nil {
		return nil, err
	}
	// Fetch once per account and order-hour. Local matching always uses the
	// original millisecond order boundaries, even across overlapping batches.
	start := created.UTC().Truncate(time.Hour)
	end := expires.UTC().Truncate(time.Hour).Add(time.Hour)
	key := e.cacheKey + start.Format(time.RFC3339) + end.Format(time.RFC3339)
	if e.key == payment.TypeOKX {
		key += q.Asset
	}
	rows, err := exchangeHistory.fetch(ctx, key, 20*time.Second, 10*time.Second, func(ctx context.Context) (*[]exchangeReceipt, error) {
		var transfers []exchangeReceipt
		var err error
		until := time.Now()
		if end.Before(until) {
			until = end
		}
		if e.key == payment.TypeOKX {
			transfers, err = e.okxHistory(ctx, q.Asset, start.UnixMilli(), until.UnixMilli())
		} else {
			transfers, err = e.binanceHistory(ctx, start.UnixMilli(), until.UnixMilli())
		}
		return &transfers, err
	})
	if err != nil {
		return nil, err
	}
	for _, row := range *rows {
		if row.asset != q.Asset || row.amount != q.Amount || row.at.Before(created) || row.at.After(expires) || row.at.After(time.Now()) {
			continue
		}
		md := e.metadata(orderID, q.Amount, "")
		md["receiver_id"] = e.uid
		return &payment.QueryOrderResponse{TradeNo: row.id, Status: payment.ProviderStatusPaid, Metadata: md, PaidAt: row.at.UTC().Format(time.RFC3339Nano)}, nil
	}
	return &payment.QueryOrderResponse{Status: payment.ProviderStatusPending}, nil
}

func newExchangeReceipt(id, asset, rawAmount string, millis int64) (exchangeReceipt, bool) {
	if !exchangeReceiptID.MatchString(id) || (asset != "USDT" && asset != "USDC") || millis <= 0 {
		return exchangeReceipt{}, false
	}
	amount, err := payment.ParseCryptoDecimal(rawAmount)
	if err != nil || !amount.IsPositive() {
		return exchangeReceipt{}, false
	}
	return exchangeReceipt{id: id, asset: asset, amount: amount.String(), at: time.UnixMilli(millis)}, true
}
