package provider

import (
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
	"io"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/stretchr/testify/require"
)

func TestBinancePaySignedOrdersAndCallbacks(t *testing.T) {
	ctx := t.Context()
	// Keep each test's ephemeral platform certificate isolated on -count runs.
	binanceCertificates.mu.Lock()
	binanceCertificates.entries = nil
	binanceCertificates.mu.Unlock()
	cfg := map[string]string{"apiKey": "merchant-id", "secretKey": "fixture-secret", "fixedRate": "3",
		"notifyUrl": "https://shop.example.org/notify", "returnUrl": "https://shop.example.org/payment/result"}
	b, err := NewBinancePay("8", cfg)
	require.NoError(t, err)
	platform, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	key, err := x509.MarshalPKIXPublicKey(&platform.PublicKey)
	require.NoError(t, err)
	certificate := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: key}))
	const id = "21469793756545878977"
	linksOnly := false
	state := "PAID"
	actual := "3.33333334"
	currency := "USDT"
	checkout := "https://pay.binance.com/en/checkout?id=123"
	b.client.Transport = cryptoRoundTrip(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "bpay.binanceapi.com", req.URL.Host)
		require.Equal(t, http.MethodPost, req.Method)
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.NotContains(t, string(body), "fixture-secret")
		require.Equal(t, cfg["apiKey"], req.Header.Get("BinancePay-Certificate-SN"))
		nonce := req.Header.Get("BinancePay-Nonce")
		require.Len(t, nonce, 32)
		mac := hmac.New(sha512.New, []byte(cfg["secretKey"]))
		_, _ = io.WriteString(mac, req.Header.Get("BinancePay-Timestamp")+"\n"+nonce+"\n"+string(body)+"\n")
		require.Equal(t, strings.ToUpper(hex.EncodeToString(mac.Sum(nil))), req.Header.Get("BinancePay-Signature"))
		var data any
		switch req.URL.Path {
		case "/binancepay/openapi/v3/order":
			require.Contains(t, string(body), `"orderAmount":3.33333334`)
			require.Contains(t, string(body), `"merchantTradeNo":"sub2123"`)
			require.Contains(t, string(body), `"currency":"USDT"`)
			require.NotContains(t, string(body), "fiatAmount")
			data = map[string]any{"prepayId": id, "totalFee": actual, "currency": currency, "checkoutUrl": checkout, "qrContent": "javascript:invalid"}
			if linksOnly {
				data = map[string]any{"prepayId": id, "checkoutUrl": checkout}
			}
		case "/binancepay/openapi/v2/order/query":
			require.JSONEq(t, `{"prepayId":"`+id+`"}`, string(body))
			data = map[string]any{"prepayId": json.Number(id), "merchantTradeNo": "sub2123", "currency": currency, "orderAmount": actual, "status": state}
		case "/binancepay/openapi/certificates":
			data = []map[string]string{{"certSerial": "old", "certPublic": "unused"}, {"certSerial": "new", "certPublic": certificate}}
		case "/binancepay/openapi/order/close":
			data = true
		default:
			t.Fatalf("unexpected path %s", req.URL.Path)
		}
		wire, err := json.Marshal(map[string]any{"code": "000000", "status": "SUCCESS", "data": data})
		require.NoError(t, err)
		return cryptoMockResponse(string(wire)), nil
	})
	quote, err := QuoteCrypto(ctx, b.settlement, "10.00")
	require.NoError(t, err)
	req := payment.CreatePaymentRequest{OrderID: "sub2123", Amount: "10.00", PaymentType: b.ProviderKey(), CryptoQuote: quote, ExpiresAt: time.Now().Add(10 * time.Minute)}
	order, err := b.CreatePayment(ctx, req)
	require.NoError(t, err)
	require.Equal(t, id, order.TradeNo)
	require.Equal(t, checkout, order.QRCode)
	state, linksOnly = "INITIAL", true
	_, err = b.CreatePayment(ctx, req)
	require.NoError(t, err)
	actual = "3.33333333"
	_, err = b.CreatePayment(ctx, req)
	require.Error(t, err)
	state, linksOnly, actual = "PAID", false, "3.33333334"
	checkout = "https://pay.binance.com.other.example/checkout"
	_, err = b.CreatePayment(ctx, req)
	require.Error(t, err)
	const raw = `{"bizType":"PAY","bizStatus":"PAY_SUCCESS","bizId":21469793756545878977,"data":"{\"merchantTradeNo\":\"sub2123\",\"currency\":\"USDT\",\"totalFee\":3.33333334}"}`
	require.Equal(t, "sub2123", BinanceOrderHint(raw))
	sign := func(body string) map[string]string {
		ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
		digest := sha256.Sum256([]byte(ts + "\nrandom-nonce\n" + body + "\n"))
		signature, err := rsa.SignPKCS1v15(rand.Reader, platform, crypto.SHA256, digest[:])
		require.NoError(t, err)
		return map[string]string{"binancepay-timestamp": ts, "binancepay-nonce": "random-nonce", "binancepay-certificate-sn": "new", "binancepay-signature": base64.StdEncoding.EncodeToString(signature)}
	}
	headers := sign(raw)
	n, err := b.VerifyNotification(ctx, raw, headers)
	require.NoError(t, err)
	require.Equal(t, "sub2123", n.OrderID)
	require.Equal(t, id, n.TradeNo)
	require.Equal(t, "3.33333334", n.Metadata["crypto_amount"])
	require.NoError(t, b.ConfirmNotification(ctx, n))
	require.NoError(t, b.CancelPayment(ctx, id))
	state = "PENDING"
	require.Error(t, b.ConfirmNotification(ctx, n))
	state = "PAID"
	actual = "3.33333333"
	require.Error(t, b.ConfirmNotification(ctx, n))
	currency = "USDC"
	require.Error(t, b.ConfirmNotification(ctx, n))
	_, err = b.VerifyNotification(ctx, raw+" ", headers)
	require.Error(t, err)
	for key, value := range map[string]string{"binancepay-certificate-sn": "other", "binancepay-timestamp": "1000000000000", "binancepay-nonce": "forged", "binancepay-signature": "bad"} {
		bad := maps.Clone(headers)
		bad[key] = value
		_, err := b.VerifyNotification(ctx, raw, bad)
		require.Error(t, err)
	}
	failed := strings.Replace(raw, "PAY_SUCCESS", "PAY_CLOSED", 1)
	notification, err := b.VerifyNotification(ctx, failed, sign(failed))
	require.NoError(t, err)
	require.Nil(t, notification)
}
