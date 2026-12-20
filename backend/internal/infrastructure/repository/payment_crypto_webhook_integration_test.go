//go:build integration

package repository

import (
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	payapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment/usecase"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/httpclient"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// The repository integration harness runs these tests serially. Substitute
// only the merchant transport, so no fixture requests leave the test process.
// Production certificate validation and request parsing remain in the adapter.
type mockMerchantTransport struct {
	target    *url.URL
	host      string
	transport http.RoundTripper
}

func (m mockMerchantTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != m.host || req.URL.Scheme != "https" {
		return nil, fmt.Errorf("unexpected merchant origin %s", req.URL.Host)
	}
	clone := req.Clone(req.Context())
	clone.URL.Host = m.target.Host
	return m.transport.RoundTrip(clone)
}

func attachMockMerchant(t *testing.T, host string, custom bool, handle http.HandlerFunc) {
	t.Helper()
	upstream := httptest.NewTLSServer(handle)
	t.Cleanup(upstream.Close)
	target, err := url.Parse(upstream.URL)
	require.NoError(t, err)
	client, err := httpclient.GetClient(httpclient.Options{Timeout: 8 * time.Second, ValidateResolvedIP: custom, MaxConnsPerHost: 12})
	require.NoError(t, err)
	original := client.Transport
	client.Transport = mockMerchantTransport{target: target, host: host, transport: upstream.Client().Transport}
	t.Cleanup(func() { client.Transport = original })
}

type testMerchantOrders struct {
	mu     sync.Mutex
	orders map[string]string
	paid   bool
	cert   string
}

const bepTestReceiver = "0x0000000000000000000000000000000000000042"

func (m *testMerchantOrders) serve(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var params map[string]any
	if json.NewDecoder(r.Body).Decode(&params) != nil {
		w.WriteHeader(400)
		return
	}
	var result any
	switch r.URL.Path {
	case "/api/v1/order/create-transaction":
		if params["fiat"] != "CNY" || params["trade_type"] != "usdc.polygon" || params["amount"] != 70.0 || params["rate"] != "7" || params["signature"] == nil {
			w.WriteHeader(400)
			return
		}
		n := strconv.Itoa(len(m.orders) + 1)
		m.orders[n] = fmt.Sprint(params["order_id"])
		result = map[string]any{"trade_id": n, "order_id": m.orders[n], "amount": "70.00", "actual_amount": "10.01", "trade_type": "usdc.polygon",
			"status": 1, "fiat": "CNY", "token": bepTestReceiver, "expiration_time": 1799, "payment_url": "https://merchant.example.org/checkout/" + n}
	case "/api/v1/pay/info":
		n := fmt.Sprint(params["trade_id"])
		status := 1
		if m.paid {
			status = 2
		}
		result = map[string]any{"trade_id": n, "order_id": m.orders[n], "money": "70.00", "actual_amount": "10.01", "trade_type": "usdc.polygon",
			"status": status, "fiat": "CNY", "token": bepTestReceiver}
	case "/binancepay/openapi/v3/order":
		if params["currency"] != "USDT" || params["orderAmount"] != 10.0 || r.Header.Get("BinancePay-Signature") == "" {
			w.WriteHeader(400)
			return
		}
		n := strconv.Itoa(len(m.orders) + 1)
		m.orders[n] = fmt.Sprint(params["merchantTradeNo"])
		result = map[string]any{"prepayId": n, "checkoutUrl": "https://pay.binance.com/checkout/" + n, "currency": "USDT", "totalFee": "10.00000000"}
	case "/binancepay/openapi/certificates":
		result = []map[string]string{{"certPublic": m.cert, "certSerial": "mock-platform"}}
	case "/binancepay/openapi/v2/order/query":
		n := fmt.Sprint(params["prepayId"])
		status := "PENDING"
		if m.paid {
			status = "PAID"
		}
		result = map[string]any{"prepayId": n, "merchantTradeNo": m.orders[n], "orderAmount": "10", "currency": "USDT", "status": status}
	default:
		w.WriteHeader(404)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "SUCCESS", "code": "000000", "status_code": 200, "data": result})
}

func (tg *testMerchantOrders) setPaid() { tg.mu.Lock(); defer tg.mu.Unlock(); tg.paid = true }

func TestCryptoMerchantWebhooksPostgres(t *testing.T) {
	for _, key := range []string{payment.TypeBinancePay, payment.TypeBEpusdt} {
		t.Run(key, func(t *testing.T) {
			ctx := t.Context()
			client := testEntClient(t)
			encryption := make([]byte, payment.AES256KeySize)
			settings := payapp.NewPaymentConfigService(client, cryptoCheckoutSettings{}, encryption)
			users := NewUserRepository(client, integrationDB)
			redeems := service.NewRedeemService(NewRedeemCodeRepository(client), users, nil, nil, nil, client, nil, nil)
			registry := payment.NewRegistry()
			svc := payapp.NewPaymentService(client, registry, payment.NewDefaultLoadBalancer(client, encryption), redeems, nil, settings, users, nil, nil)
			user, err := client.User.Create().SetEmail(fmt.Sprintf("merchant-%d@fixture.invalid", time.Now().UnixNano())).SetPasswordHash("fixture").Save(ctx)
			require.NoError(t, err)
			mock := &testMerchantOrders{orders: map[string]string{}}
			privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
			require.NoError(t, err)
			pk, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
			require.NoError(t, err)
			mock.cert = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pk}))
			router := gin.New()
			hooks := handler.NewPaymentWebhookHandler(svc, registry)
			router.POST("/binancepay", hooks.BinancePayNotify)
			router.POST("/bepusdt", hooks.BEpusdtNotify)
			config := map[string]string{"notifyUrl": "https://shop.example.org/notify", "returnUrl": "https://shop.example.org/payment/result", "currency": "CNY", "fixedRate": "7", "feeRate": "0"}
			expected := "10"
			if key == payment.TypeBEpusdt {
				attachMockMerchant(t, "merchant.example.org", true, mock.serve)
				config["tradeType"], config["apiToken"], config["apiBase"] = "usdc.polygon", "fixture-token", "https://merchant.example.org"
				expected = "10.01"
			} else {
				attachMockMerchant(t, "bpay.binanceapi.com", false, mock.serve)
				config["apiKey"], config["secretKey"] = fmt.Sprintf("fixture-%d", time.Now().UnixNano()), "fixture-key"
			}
			inst, err := settings.CreateProviderInstance(ctx, payapp.CreateProviderInstanceRequest{ProviderKey: key, Name: "fixture", Config: config, Enabled: true})
			require.NoError(t, err)
			t.Cleanup(func() { cleanupPaymentRecoveryFixture(inst.ID) })
			create := func() *payapp.CreateOrderResponse {
				order, err := svc.CreateOrder(ctx, payapp.CreateOrderRequest{UserID: user.ID, Amount: 70, PaymentType: inst.SupportedTypes, SrcHost: "shop.example.org", ClientIP: "127.0.0.1"})
				require.NoError(t, err)
				require.Equal(t, expected, order.CryptoQuote.Amount)
				stored, err := client.PaymentOrder.Get(ctx, order.OrderID)
				require.NoError(t, err)
				require.Equal(t, order.CryptoQuote, payapp.PaymentOrderCryptoQuote(stored))
				return order
			}
			first := create()
			second := create()
			_, err = settings.UpdateProviderInstance(ctx, inst.ID, payapp.UpdateProviderInstanceRequest{Config: map[string]string{"fixedRate": "12", "feeRate": "8"}})
			require.NoError(t, err)
			notify := func(amount string, tamper bool) *httptest.ResponseRecorder {
				var body string
				headers := http.Header{}
				if key == payment.TypeBEpusdt {
					digest := md5.Sum([]byte("actual_amount=" + amount + "&amount=70&block_transaction_id=hash1&order_id=" + first.OutTradeNo + "&status=2&token=" + bepTestReceiver + "&trade_id=1fixture-token"))
					body = fmt.Sprintf(`{"trade_id":"1","order_id":"%s","amount":70,"actual_amount":"%s","status":2,"token":"%s","block_transaction_id":"hash1","signature":"%x"}`, first.OutTradeNo, amount, bepTestReceiver, digest)
				} else {
					data, _ := json.Marshal(map[string]string{"merchantTradeNo": first.OutTradeNo, "currency": "USDT", "totalFee": amount})
					raw, _ := json.Marshal(map[string]any{"bizId": "1", "bizType": "PAY", "bizStatus": "PAY_SUCCESS", "data": string(data)})
					body = string(raw)
					ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
					digest := sha256.Sum256([]byte(ts + "\nnonce\n" + body + "\n"))
					signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, digest[:])
					require.NoError(t, err)
					headers.Set("BinancePay-Timestamp", ts)
					headers.Set("BinancePay-Nonce", "nonce")
					headers.Set("BinancePay-Certificate-SN", "mock-platform")
					headers.Set("BinancePay-Signature", base64.StdEncoding.EncodeToString(signature))
				}
				if tamper {
					if key == payment.TypeBEpusdt {
						body = strings.Replace(body, "hash1", "tampered", 1)
					} else {
						body += " "
					}
				}
				r := httptest.NewRequest(http.MethodPost, "/"+key, strings.NewReader(body))
				r.Header = headers
				w := httptest.NewRecorder()
				router.ServeHTTP(w, r)
				return w
			}
			require.Equal(t, 400, notify(expected, true).Code)
			require.NotEqual(t, 200, notify("9.99999999", false).Code)
			require.Equal(t, 502, notify(expected, false).Code)
			before, err := client.User.Get(ctx, user.ID)
			require.NoError(t, err)
			require.Zero(t, before.Balance)
			mock.setPaid()
			for range 2 {
				result := notify(expected, false)
				require.Equal(t, 200, result.Code)
				if key == payment.TypeBEpusdt {
					require.Equal(t, "success", result.Body.String())
				} else {
					require.JSONEq(t, `{"returnCode":"SUCCESS","returnMessage":null}`, result.Body.String())
				}
			}
			after, err := client.User.Get(ctx, user.ID)
			require.NoError(t, err)
			require.Equal(t, 140.0, after.Balance)
			// The second order sees no webhook and must recover by upstream lookup.
			recovered, err := svc.VerifyOrderByOutTradeNo(ctx, second.OutTradeNo, user.ID)
			require.NoError(t, err)
			require.Equal(t, payment.OrderStatusCompleted, recovered.Status)
			require.Equal(t, 70.0, recovered.PayAmount)
			final, err := client.User.Get(ctx, user.ID)
			require.NoError(t, err)
			require.Equal(t, 280.0, final.Balance)
		})
	}
}
