package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/stretchr/testify/require"
)

const testTronDestination = "TVqTEPUPiTxhzaSnD9xXEvarUQooLibkXM"
const testTronSender = "TUoHaVjx7n5xz8LwPRDckgFrDWhMhuSuJM"

func TestBEpusdtWireAndSettlement(t *testing.T) {
	ctx := t.Context()
	// Published protocol vector, including omission of empty fields.
	require.Equal(t, "1cd4b52df5587cfb1968b0c0c6e156cd", bepSignature(map[string]any{
		"order_id": "20220201030210321", "amount": 42, "notify_url": "http://example.com/notify", "redirect_url": "http://example.com/redirect", "address": "",
	}, "epusdt_password_xasddawqe"))
	b, err := NewBEpusdt("3", map[string]string{
		"apiBase": "https://bep.example.com/", "apiToken": "token-fixture", "fixedRate": "7",
		"notifyUrl": "https://shop.example.com/notify", "returnUrl": "https://shop.example.com/payment/result",
	})
	require.NoError(t, err)
	q, err := QuoteCrypto(ctx, b.settlement, "29.75")
	require.NoError(t, err)
	require.Equal(t, "4.25", q.Amount)
	nextStatus := "2"
	nextAmount := "4.250001"
	b.client.Transport = cryptoRoundTrip(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "bep.example.com", r.URL.Host)
		require.Equal(t, "POST", r.Method)
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "token-fixture")
		var payload map[string]any
		require.NoError(t, json.Unmarshal(raw, &payload))
		if r.URL.Path != "/api/v1/pay/info" {
			require.Equal(t, bepSignature(payload, b.token), payload["signature"])
		}
		switch r.URL.Path {
		case "/api/v1/order/create-transaction":
			require.Equal(t, "7", payload["rate"])
			require.Equal(t, "usdt.trc20", payload["trade_type"])
			require.Equal(t, "CNY", payload["fiat"])
			require.Equal(t, 29.75, payload["amount"])
			require.Equal(t, "https://shop.example.com/payment/result?out_trade_no=sub2_123", payload["redirect_url"])
			return cryptoMockResponse(`{"status_code":200,"data":{"trade_id":"tx123","order_id":"sub2_123","status":1,"trade_type":"usdt.trc20","fiat":"CNY","amount":"29.75","actual_amount":"` + nextAmount + `","token":"` + testTronDestination + `","expiration_time":599,"payment_url":"https://bep.example.com/pay/tx123"}}`), nil
		case "/api/v1/pay/info":
			require.Equal(t, "tx123", payload["trade_id"])
			return cryptoMockResponse(`{"status_code":200,"data":{"trade_id":"tx123","order_id":"sub2_123","trade_type":"usdt.trc20","status":` + nextStatus + `,"money":29.75,"fiat":"CNY","actual_amount":"` + nextAmount + `","token":"` + testTronDestination + `"}}`), nil
		case "/api/v1/order/cancel-transaction":
			return cryptoMockResponse(`{"status_code":200,"data":{"trade_id":"tx123"}}`), nil
		default:
			t.Fatalf("unexpected route %s", r.URL.Path)
			return nil, nil
		}
	})
	req := payment.CreatePaymentRequest{OrderID: "sub2_123", PaymentType: payment.TRC20Method, Amount: "29.75", CryptoQuote: q, ExpiresAt: time.Now().Add(10 * time.Minute)}
	got, err := b.CreatePayment(ctx, req)
	require.NoError(t, err)
	require.Equal(t, "4.250001", got.CryptoQuote.Amount)
	require.Equal(t, testTronDestination, got.QRCode)
	require.Equal(t, "https://bep.example.com/pay/tx123", got.PayURL)
	const raw = `{"order_id":"sub2_123","trade_id":"tx123","amount":29.75,"actual_amount":"4.250001","token":"TVqTEPUPiTxhzaSnD9xXEvarUQooLibkXM","block_transaction_id":"abc123","signature":"3ff4d5abab4720eb4c1bab06fa13f353","status":2}`
	n, err := b.VerifyNotification(ctx, raw, nil)
	require.NoError(t, err)
	require.Equal(t, "tx123", n.TradeNo)
	require.Equal(t, 29.75, n.Amount)
	require.Equal(t, "4.250001", n.Metadata["crypto_amount"])
	require.NoError(t, b.ConfirmNotification(ctx, n))
	nextStatus = "5"
	require.Error(t, b.ConfirmNotification(ctx, n))
	nextStatus = "2"
	nextAmount = "4.25"
	require.Error(t, b.ConfirmNotification(ctx, n))
	nextAmount = "7"
	_, err = b.CreatePayment(ctx, req)
	require.Error(t, err)
	require.NoError(t, b.CancelPayment(ctx, "tx123"))
	for _, bad := range []string{
		strings.Replace(raw, "4.250001", "4.25", 1),
		strings.Replace(raw, `"status":2`, `"status":1,"status":2`, 1),
		strings.Replace(raw, "abc123", "abc123&status=2", 1),
		raw + "{}", `{"status":2}`, `{"order_id":{}}`,
	} {
		_, err := b.VerifyNotification(ctx, bad, nil)
		require.Error(t, err)
	}
	for _, status := range []int{1, 3, 4, 5} {
		data := map[string]any{"status": status, "order_id": "sub2_123"}
		data["signature"] = bepSignature(data, b.token)
		wire, _ := json.Marshal(data)
		ignored, err := b.VerifyNotification(ctx, string(wire), nil)
		require.NoError(t, err)
		require.Nil(t, ignored)
	}
}
