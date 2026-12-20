package provider

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
)

// BEpusdt implements the fixed-trade API. The hosted reselectable cashier
// could change the currency or network after the local quotation was frozen.
type BEpusdt struct {
	cryptoGateway
	base, token, notify, returnURL, address string
}

func NewBEpusdt(instanceID string, cfg map[string]string) (*BEpusdt, error) {
	gateway, err := newCryptoGateway(payment.TypeBEpusdt, instanceID, cfg)
	if err != nil {
		return nil, err
	}
	if err := cryptoRequired(cfg, "apiBase", "apiToken", "notifyUrl", "returnUrl"); err != nil {
		return nil, err
	}
	for _, k := range []string{"apiBase", "notifyUrl", "returnUrl"} {
		u, err := cryptoHTTPS(cfg[k])
		if err != nil || u.RawQuery != "" || u.ForceQuery || strings.ContainsAny(cfg[k], "&#") {
			return nil, fmt.Errorf("invalid BEpusdt %s", k)
		}
	}
	address := strings.TrimSpace(cfg["address"])
	if address != "" && !bepAddressPattern.MatchString(address) {
		return nil, errors.New("invalid BEpusdt address")
	}
	return &BEpusdt{cryptoGateway: gateway, base: strings.TrimRight(cfg["apiBase"], "/"), token: cfg["apiToken"], notify: cfg["notifyUrl"], returnURL: cfg["returnUrl"], address: address}, nil
}

func (*BEpusdt) Name() string { return "BEpusdt" }

var (
	bepAddressPattern    = regexp.MustCompile(`^[A-Za-z0-9_:\-]{16,128}$`)
	bepIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,128}$`)
)

// BEpusdt signs the sorted, non-empty wire fields with an appended token.
// This legacy digest is only for protocol compatibility. Success also needs
// an independent HTTPS lookup of the exact trade pinned during creation.
func bepSignature(values map[string]any, token string) string {
	keys := make([]string, 0, len(values))
	for k, v := range values {
		if k != "signature" && v != nil && v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var payload strings.Builder
	for i, k := range keys {
		if i > 0 {
			_ = payload.WriteByte('&')
		}
		fmt.Fprintf(&payload, "%s=%v", k, values[k])
	}
	_, _ = payload.WriteString(token)
	sum := md5.Sum([]byte(payload.String())) //nolint:gosec // Required by the BEpusdt wire protocol.
	return hex.EncodeToString(sum[:])
}

type bepTrade struct {
	ID        string      `json:"trade_id"`
	OrderID   string      `json:"order_id"`
	TradeType string      `json:"trade_type"`
	Fiat      string      `json:"fiat"`
	Amount    json.Number `json:"amount"`
	Money     json.Number `json:"money"`
	Actual    json.Number `json:"actual_amount"`
	Address   string      `json:"token"`
	Status    json.Number `json:"status"`
	ExpiresIn int64       `json:"expiration_time"`
	URL       string      `json:"payment_url"`
}

func (b *BEpusdt) post(ctx context.Context, path string, params map[string]any) (*bepTrade, error) {
	if path != "/pay/info" {
		params["signature"] = bepSignature(params, b.token)
	}
	body, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Code int      `json:"status_code"`
		Data bepTrade `json:"data"`
	}
	if err := b.do(ctx, http.MethodPost, b.base+"/api/v1"+path, body, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 200 || !bepIdentifierPattern.MatchString(resp.Data.ID) {
		return nil, errors.New("BEpusdt request rejected")
	}
	return &resp.Data, nil
}

func (b *BEpusdt) CreatePayment(ctx context.Context, req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	if err := b.validateQuote(req); err != nil {
		return nil, err
	}
	// BEpusdt falls back to its own default outside this range.
	seconds := int64(math.Ceil(time.Until(req.ExpiresAt).Seconds()))
	if seconds < 180 || seconds > 3600 {
		return nil, errors.New("BEpusdt requires an order timeout between 3 and 60 minutes")
	}
	fiat, err := payment.ParseCryptoDecimal(req.Amount)
	if err != nil || !fiat.IsPositive() {
		return nil, errors.New("invalid BEpusdt fiat amount")
	}
	params := map[string]any{
		"order_id": req.OrderID, "notify_url": b.notify, "redirect_url": b.returnURL + "?out_trade_no=" + url.QueryEscape(req.OrderID),
		"amount": fiat.InexactFloat64(), "trade_type": b.settlement.TradeType, "fiat": b.settlement.Currency,
		"rate": req.CryptoQuote.Rate, "timeout": seconds,
	}
	if b.address != "" {
		params["address"] = b.address
	}
	t, err := b.post(ctx, "/order/create-transaction", params)
	if err != nil {
		return nil, err
	}
	got, err := payment.ParseCryptoDecimal(t.Amount.String())
	if err != nil || !got.Equal(fiat) || t.Status != "1" || t.OrderID != req.OrderID || t.Fiat != b.settlement.Currency ||
		(t.TradeType != "" && t.TradeType != b.settlement.TradeType) || !bepAddressPattern.MatchString(t.Address) ||
		(b.address != "" && t.Address != b.address) || t.ExpiresIn < seconds-15 || t.ExpiresIn > seconds+5 {
		return nil, errors.New("BEpusdt checkout does not match order")
	}
	actual, err := payment.ParseCryptoDecimal(t.Actual.String())
	expected, _ := payment.ParseCryptoDecimal(req.CryptoQuote.Amount)
	// The gateway rounds to its configured quantum and may allocate a suffix
	// to distinguish another pending transfer. Refuse material repricing.
	if err != nil || !actual.IsPositive() || actual.Sub(expected).Abs().GreaterThan(expected.Shift(-2)) {
		return nil, errors.New("BEpusdt assigned amount outside 1% price bound")
	}
	q := *req.CryptoQuote
	q.Amount, q.Address = actual.String(), t.Address
	result := &payment.CreatePaymentResponse{TradeNo: t.ID, Currency: t.Fiat, QRCode: q.Address, CryptoQuote: &q}
	if u, err := cryptoHTTPS(t.URL); err == nil {
		base, _ := url.Parse(b.base)
		if strings.EqualFold(u.Host, base.Host) {
			result.PayURL = u.String()
		}
	}
	return result, nil
}

func (b *BEpusdt) QueryOrder(ctx context.Context, id string) (*payment.QueryOrderResponse, error) {
	t, err := b.post(ctx, "/pay/info", map[string]any{"trade_id": id})
	if err != nil {
		return nil, err
	}
	if t.ID != id {
		return nil, errors.New("BEpusdt trade mismatch")
	}
	if t.Status != "2" {
		switch t.Status {
		case "1", "5":
			return &payment.QueryOrderResponse{Status: payment.ProviderStatusPending}, nil
		case "3", "4", "6":
			return &payment.QueryOrderResponse{Status: payment.ProviderStatusFailed}, nil
		default:
			return nil, errors.New("unexpected BEpusdt state")
		}
	}
	fiat, err := payment.ParseCryptoDecimal(t.Money.String())
	if err != nil || !fiat.IsPositive() || t.Fiat != b.settlement.Currency || t.TradeType != b.settlement.TradeType || t.OrderID == "" || t.Address == "" {
		return nil, errors.New("BEpusdt settlement mismatch")
	}
	actual, err := payment.ParseCryptoDecimal(t.Actual.String())
	if err != nil || !actual.IsPositive() {
		return nil, errors.New("invalid BEpusdt settlement amount")
	}
	return &payment.QueryOrderResponse{Status: payment.ProviderStatusPaid, TradeNo: t.ID, Amount: fiat.InexactFloat64(),
		Metadata: b.metadata(t.OrderID, actual.String(), t.Address)}, nil
}

func (b *BEpusdt) CancelPayment(ctx context.Context, id string) error {
	t, err := b.post(ctx, "/order/cancel-transaction", map[string]any{"trade_id": id})
	if err != nil {
		return err
	}
	if t.ID != id {
		return errors.New("BEpusdt cancellation mismatch")
	}
	return nil
}

func (b *BEpusdt) ConfirmNotification(ctx context.Context, n *payment.PaymentNotification) error {
	return confirmCryptoNotification(ctx, b, n)
}

func (b *BEpusdt) VerifyNotification(_ context.Context, raw string, _ map[string]string) (*payment.PaymentNotification, error) {
	fields, err := bepCallbackFields(raw)
	if err != nil {
		return nil, err
	}
	signature, _ := fields["signature"].(string)
	if !hmac.Equal([]byte(signature), []byte(bepSignature(fields, b.token))) {
		return nil, errors.New("invalid BEpusdt signature")
	}
	if fmt.Sprint(fields["status"]) != "2" {
		return nil, nil
	}
	orderID, _ := fields["order_id"].(string)
	tradeID, _ := fields["trade_id"].(string)
	address, _ := fields["token"].(string)
	tx, _ := fields["block_transaction_id"].(string)
	fiat, err := payment.ParseCryptoDecimal(fmt.Sprint(fields["amount"]))
	if err != nil || !fiat.IsPositive() || !bepIdentifierPattern.MatchString(orderID) || !bepIdentifierPattern.MatchString(tradeID) || !bepAddressPattern.MatchString(address) || !bepIdentifierPattern.MatchString(tx) {
		return nil, errors.New("invalid BEpusdt payment identity")
	}
	amount, err := payment.ParseCryptoDecimal(fmt.Sprint(fields["actual_amount"]))
	if err != nil || !amount.IsPositive() {
		return nil, errors.New("invalid BEpusdt payment amount")
	}
	return &payment.PaymentNotification{OrderID: orderID, TradeNo: tradeID, Status: payment.NotificationStatusSuccess,
		Amount: fiat.InexactFloat64(), Metadata: b.metadata(orderID, amount.String(), address)}, nil
}

// Reject ambiguity in the legacy key=value signature, including duplicate
// keys and non-scalar values. Match the gateway's numeric JSON formatting.
func bepCallbackFields(raw string) (map[string]any, error) {
	invalid := errors.New("invalid BEpusdt notification")
	d := json.NewDecoder(strings.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil, invalid
	}
	m := make(map[string]any, 8)
	for d.More() {
		name, err := d.Token()
		k, _ := name.(string)
		if _, ok := m[k]; err != nil || ok {
			return nil, invalid
		}
		switch k {
		case "order_id", "trade_id", "amount", "actual_amount", "token", "status", "block_transaction_id", "signature":
		default:
			return nil, invalid
		}
		val, err := d.Token()
		if err != nil {
			return nil, invalid
		}
		switch v := val.(type) {
		case string:
			if len(v) > 256 || strings.ContainsAny(v, "&=\r\n") {
				return nil, invalid
			}
		case float64:
		default:
			return nil, invalid
		}
		m[k] = val
	}
	if _, err := d.Token(); err != nil {
		return nil, invalid
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, invalid
	}
	return m, nil
}
