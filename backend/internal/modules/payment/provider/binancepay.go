package provider

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
)

const binancePayBase = "https://bpay.binanceapi.com/binancepay/openapi"

var binanceMerchantOrder = regexp.MustCompile(`^[a-zA-Z0-9]{1,32}$`)

type BinancePay struct {
	cryptoGateway
	apiKey, secret, notify, returnURL string
}

func NewBinancePay(instanceID string, cfg map[string]string) (*BinancePay, error) {
	gateway, err := newCryptoGateway(payment.TypeBinancePay, instanceID, cfg)
	if err != nil {
		return nil, err
	}
	if err := cryptoRequired(cfg, "apiKey", "secretKey", "notifyUrl", "returnUrl"); err != nil {
		return nil, err
	}
	for _, field := range []string{"notifyUrl", "returnUrl"} {
		if u, err := cryptoHTTPS(cfg[field]); err != nil || u.RawQuery != "" || u.ForceQuery || len(cfg[field]) > 220 {
			return nil, errors.New("invalid Binance Pay callback URL")
		}
	}
	return &BinancePay{cryptoGateway: gateway, apiKey: cfg["apiKey"], secret: cfg["secretKey"], notify: cfg["notifyUrl"], returnURL: cfg["returnUrl"]}, nil
}

func (*BinancePay) Name() string { return "Binance Pay" }

func binancePayload(ts, nonce, body string) []byte {
	return []byte(ts + "\n" + nonce + "\n" + body + "\n")
}

func (b *BinancePay) post(ctx context.Context, path string, params any, result any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	ts, random := strconv.FormatInt(time.Now().UnixMilli(), 10), hex.EncodeToString(nonce[:])
	mac := hmac.New(sha512.New, []byte(b.secret))
	_, _ = mac.Write(binancePayload(ts, random, string(body)))
	headers := map[string]string{"BinancePay-Timestamp": ts, "BinancePay-Nonce": random,
		"BinancePay-Certificate-SN": b.apiKey, "BinancePay-Signature": strings.ToUpper(hex.EncodeToString(mac.Sum(nil)))}
	var resp struct {
		Status string          `json:"status"`
		Code   string          `json:"code"`
		Data   json.RawMessage `json:"data"`
	}
	if err := b.do(ctx, http.MethodPost, binancePayBase+path, body, headers, &resp); err != nil {
		return err
	}
	if resp.Status != "SUCCESS" || resp.Code != "000000" {
		return errors.New("request rejected by Binance Pay")
	}
	if result != nil && json.Unmarshal(resp.Data, result) != nil {
		return errors.New("invalid Binance Pay response")
	}
	return nil
}

func binanceCheckoutURL(raw string) bool {
	u, err := cryptoHTTPS(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Host) {
	case "pay.binance.com", "app.binance.com", "www.binance.com":
		return true
	default:
		return false
	}
}

func (b *BinancePay) CreatePayment(ctx context.Context, req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	if err := b.validateQuote(req); err != nil {
		return nil, err
	}
	if !binanceMerchantOrder.MatchString(req.OrderID) {
		return nil, errors.New("invalid Binance Pay merchant trade number")
	}
	q := req.CryptoQuote
	// Price in USDT directly. Passing a fiatAmount here would let Binance
	// convert a second time and invalidate the already frozen exchange rate.
	params := map[string]any{
		"env": map[string]string{"terminalType": "WEB"}, "merchantTradeNo": req.OrderID,
		"orderAmount": json.Number(q.Amount), "currency": q.Asset, "orderExpireTime": req.ExpiresAt.UnixMilli(),
		"description":  "Sub2API " + req.OrderID,
		"goodsDetails": []map[string]string{{"goodsType": "02", "goodsCategory": "Z000", "referenceGoodsId": req.OrderID, "goodsName": "Sub2API service"}},
		"webhookUrl":   b.notify, "returnUrl": b.returnURL + "?out_trade_no=" + req.OrderID,
	}
	var result struct {
		ID        json.Number `json:"prepayId"`
		Checkout  string      `json:"checkoutUrl"`
		QRContent string      `json:"qrContent"`
		Currency  string      `json:"currency"`
		Total     json.Number `json:"totalFee"`
		Expires   int64       `json:"expireTime"`
	}
	if err := b.post(ctx, "/v3/order", params, &result); err != nil {
		return nil, err
	}
	if !validBinanceID(result.ID.String()) || !binanceCheckoutURL(result.Checkout) ||
		(result.Expires != 0 && result.Expires < req.ExpiresAt.Add(-15*time.Second).UnixMilli()) {
		return nil, errors.New("unexpected Binance Pay checkout")
	}
	// Some checkout responses only contain the prepay ID and links. Verify
	// the missing price fields on the signed order endpoint before display.
	if result.Total == "" || result.Currency == "" {
		verified, err := b.readOrder(ctx, result.ID.String())
		if err != nil {
			return nil, err
		}
		if verified.OrderID != req.OrderID || (verified.Status != "INITIAL" && verified.Status != "PENDING") ||
			verified.Currency != q.Asset || !binancePriceMatches(verified.Amount, q.Amount) {
			return nil, errors.New("unconfirmed Binance Pay quote")
		}
	}
	if (result.Total != "" && !binancePriceMatches(result.Total, q.Amount)) || (result.Currency != "" && result.Currency != q.Asset) {
		return nil, errors.New("unexpected Binance Pay price")
	}
	qr := result.QRContent
	if !binanceCheckoutURL(qr) {
		qr = result.Checkout
	}
	return &payment.CreatePaymentResponse{TradeNo: result.ID.String(), Currency: b.settlement.Currency, PayURL: result.Checkout, QRCode: qr, CryptoQuote: q}, nil
}

func validBinanceID(id string) bool {
	return id != "" && len(id) <= 64 && strings.Trim(id, "0123456789") == "" && id[0] != '0'
}

func binancePriceMatches(raw json.Number, expected string) bool {
	amount, err := payment.ParseCryptoDecimal(raw.String())
	return err == nil && amount.IsPositive() && amount.String() == expected
}

type binanceOrder struct {
	ID       json.Number `json:"prepayId"`
	OrderID  string      `json:"merchantTradeNo"`
	Status   string      `json:"status"`
	Currency string      `json:"currency"`
	Amount   json.Number `json:"orderAmount"`
}

func (b *BinancePay) readOrder(ctx context.Context, id string) (*binanceOrder, error) {
	if !validBinanceID(id) {
		return nil, errors.New("invalid Binance Pay prepay ID")
	}
	var result binanceOrder
	if err := b.post(ctx, "/v2/order/query", map[string]string{"prepayId": id}, &result); err != nil {
		return nil, err
	}
	if id != result.ID.String() || !binanceMerchantOrder.MatchString(result.OrderID) {
		return nil, errors.New("unexpected Binance Pay order")
	}
	return &result, nil
}

func (b *BinancePay) QueryOrder(ctx context.Context, id string) (*payment.QueryOrderResponse, error) {
	result, err := b.readOrder(ctx, id)
	if err != nil {
		return nil, err
	}
	switch result.Status {
	case "INITIAL", "PENDING", "PROCESSING":
		return &payment.QueryOrderResponse{Status: payment.ProviderStatusPending}, nil
	case "CLOSED", "CANCELED", "CANCELLED", "EXPIRED", "ERROR", "REFUNDED", "REFUNDING", "REFUND_FAILED", "PARTIALLY_REFUNDED":
		return &payment.QueryOrderResponse{Status: payment.ProviderStatusFailed}, nil
	case "PAID":
	default:
		return nil, errors.New("unknown Binance Pay order status")
	}
	amount, err := payment.ParseCryptoDecimal(result.Amount.String())
	if err != nil || !amount.IsPositive() || result.Currency != b.settlement.Asset {
		return nil, errors.New("invalid Binance Pay settlement")
	}
	return &payment.QueryOrderResponse{Status: payment.ProviderStatusPaid, TradeNo: id, Metadata: b.metadata(result.OrderID, amount.String(), "")}, nil
}

func (b *BinancePay) CancelPayment(ctx context.Context, id string) error {
	if !validBinanceID(id) {
		return errors.New("invalid Binance Pay prepay ID")
	}
	return b.post(ctx, "/order/close", map[string]string{"prepayId": id}, nil)
}

func (b *BinancePay) ConfirmNotification(ctx context.Context, n *payment.PaymentNotification) error {
	return confirmCryptoNotification(ctx, b, n)
}

type binanceCertificate struct {
	Serial string `json:"certSerial"`
	Public string `json:"certPublic"`
}

var binanceCertificates cryptoFetchCache[[]binanceCertificate]

// Certificate serials identify platform keys. Never trust a key carried by
// the callback itself or retrieve certificates from a user-provided URL.
func (b *BinancePay) platformKey(ctx context.Context, serial string) (*rsa.PublicKey, error) {
	certs, err := binanceCertificates.fetch(ctx, b.merchantID, time.Minute, 8*time.Second, func(fetchCtx context.Context) (*[]binanceCertificate, error) {
		var list []binanceCertificate
		if err := b.post(fetchCtx, "/certificates", struct{}{}, &list); err != nil {
			return nil, err
		}
		if len(list) == 0 || len(list) > 32 {
			return nil, errors.New("invalid Binance Pay certificate list")
		}
		return &list, nil
	})
	if err != nil {
		return nil, err
	}
	for _, cert := range *certs {
		if serial != cert.Serial {
			continue
		}
		block, _ := pem.Decode([]byte(cert.Public))
		if block == nil {
			break
		}
		key, err := x509.ParsePKIXPublicKey(block.Bytes)
		pk, ok := key.(*rsa.PublicKey)
		if err == nil && ok && pk.N.BitLen() >= 2048 {
			return pk, nil
		}
	}
	return nil, errors.New("unknown Binance Pay certificate")
}

type binanceEvent struct {
	Type   string          `json:"bizType"`
	Status string          `json:"bizStatus"`
	ID     json.Number     `json:"bizId"`
	Data   json.RawMessage `json:"data"`
}

type binancePaymentData struct {
	OrderID  string      `json:"merchantTradeNo"`
	Amount   json.Number `json:"totalFee"`
	Currency string      `json:"currency"`
}

func parseBinanceEvent(raw string) (binanceEvent, binancePaymentData, error) {
	var event binanceEvent
	var data binancePaymentData
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		return event, data, errors.New("invalid Binance Pay event")
	}
	payload := event.Data
	if len(payload) > 0 && payload[0] == '"' {
		var nested string
		if err := json.Unmarshal(payload, &nested); err != nil {
			return event, data, errors.New("invalid Binance Pay event data")
		}
		payload = []byte(nested)
	}
	if err := json.Unmarshal(payload, &data); err != nil {
		return event, data, errors.New("invalid Binance Pay payment data")
	}
	return event, data, nil
}

// BinanceOrderHint is only used to select the original provider instance.
func BinanceOrderHint(raw string) string {
	_, data, err := parseBinanceEvent(raw)
	if err != nil || !binanceMerchantOrder.MatchString(data.OrderID) {
		return ""
	}
	return data.OrderID
}

func (b *BinancePay) VerifyNotification(ctx context.Context, raw string, headers map[string]string) (*payment.PaymentNotification, error) {
	ts, nonce := headers["binancepay-timestamp"], headers["binancepay-nonce"]
	serial := headers["binancepay-certificate-sn"]
	millis, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || len(ts) != 13 || time.Since(time.UnixMilli(millis)).Abs() > 5*time.Minute || nonce == "" || len(nonce) > 128 || serial == "" || len(serial) > 256 || strings.ContainsAny(nonce, "\r\n") {
		return nil, errors.New("invalid Binance Pay notification headers")
	}
	sig, err := base64.StdEncoding.DecodeString(headers["binancepay-signature"])
	if err != nil || len(sig) < 256 || len(sig) > 1024 {
		return nil, errors.New("invalid Binance Pay signature")
	}
	pk, err := b.platformKey(ctx, serial)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(binancePayload(ts, nonce, raw))
	if rsa.VerifyPKCS1v15(pk, crypto.SHA256, digest[:], sig) != nil {
		return nil, errors.New("invalid Binance Pay signature")
	}
	event, d, err := parseBinanceEvent(raw)
	if err != nil {
		return nil, err
	}
	if event.Type != "PAY" || event.Status != "PAY_SUCCESS" {
		return nil, nil
	}
	amount, err := payment.ParseCryptoDecimal(d.Amount.String())
	if err != nil || !amount.IsPositive() || d.Currency != b.settlement.Asset || !validBinanceID(event.ID.String()) || !binanceMerchantOrder.MatchString(d.OrderID) {
		return nil, errors.New("invalid Binance Pay success event")
	}
	return &payment.PaymentNotification{OrderID: d.OrderID, TradeNo: event.ID.String(), Status: payment.NotificationStatusSuccess,
		Metadata: b.metadata(d.OrderID, amount.String(), "")}, nil
}
