package provider

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const exchangeFixtureUID = "987654321234567891"

func exchangeFixture(t *testing.T, key string) *Exchange {
	t.Helper()
	cfg := map[string]string{"uid": exchangeFixtureUID, "asset": "USDC", "fixedRate": "7", "apiKey": fmt.Sprintf("fixture-%d", time.Now().UnixNano()), "secretKey": "fixture-credential", "passphrase": "fixture-phrase"}
	if key == payment.TypeOKX {
		cfg["region"] = "eea"
	}
	ex, err := NewExchange(key, "4", cfg)
	require.NoError(t, err)
	return ex
}

func verifyExchangeGET(t *testing.T, ex *Exchange, r *http.Request) {
	t.Helper()
	assert.Equal(t, http.MethodGet, r.Method)
	assert.Equal(t, ex.origin, "https://"+r.URL.Host)
	mac := hmac.New(sha256.New, []byte(ex.secret))
	if ex.key == payment.TypeBinance {
		assert.Equal(t, ex.apiKey, r.Header.Get("X-MBX-APIKEY"))
		query, signature, ok := strings.Cut(r.URL.RawQuery, "&signature=")
		assert.True(t, ok)
		assert.Equal(t, "5000", r.URL.Query().Get("recvWindow"))
		assert.Len(t, r.URL.Query().Get("timestamp"), 13)
		_, _ = mac.Write([]byte(query))
		assert.Equal(t, hex.EncodeToString(mac.Sum(nil)), signature)
	} else {
		assert.Equal(t, ex.apiKey, r.Header.Get("OK-ACCESS-KEY"))
		assert.Equal(t, ex.passphrase, r.Header.Get("OK-ACCESS-PASSPHRASE"))
		timestamp := r.Header.Get("OK-ACCESS-TIMESTAMP")
		_, err := time.Parse("2006-01-02T15:04:05.000Z", timestamp)
		assert.NoError(t, err)
		_, _ = mac.Write([]byte(timestamp + "GET" + r.URL.RequestURI()))
		assert.Equal(t, base64.StdEncoding.EncodeToString(mac.Sum(nil)), r.Header.Get("OK-ACCESS-SIGN"))
	}
}

func TestExchangeChecksAndSignedTransferHistory(t *testing.T) {
	for _, key := range []string{payment.TypeBinance, payment.TypeOKX} {
		t.Run(key, func(t *testing.T) {
			ex := exchangeFixture(t, key)
			var count atomic.Int32
			now := time.Now().Add(-time.Second)
			ex.client.Transport = cryptoRoundTrip(func(r *http.Request) (*http.Response, error) {
				count.Add(1)
				verifyExchangeGET(t, ex, r)
				switch r.URL.Path {
				case "/api/v3/account":
					return cryptoMockResponse(`{"uid":` + exchangeFixtureUID + `}`), nil
				case "/api/v5/account/config":
					return cryptoMockResponse(`{"code":"0","data":[{"uid":"` + exchangeFixtureUID + `","perm":"read_only"}]}`), nil
				case "/sapi/v1/pay/transactions":
					rows := []map[string]any{}
					for i, change := range []map[string]any{
						{"orderType": "PAY_REFUND"}, {"orderType": "PAYOUT"}, {"orderType": "PAY", "receiverInfo": map[string]string{"type": "MERCHANT", "binanceId": ex.uid}},
						{"transactionTime": now.Add(-time.Hour).UnixMilli()}, {"receiverInfo": map[string]string{"binanceId": "666"}},
						{"amount": "-10.000001"}, {"amount": "10.000002"}, {"currency": "USDT"}, {"transactionId": ""},
						{"transactionId": "M_P_123"},
					} {
						row := map[string]any{"transactionId": fmt.Sprint(i), "orderType": "C2C", "transactionTime": now.UnixMilli(),
							"currency": "USDC", "amount": "10.00000100", "receiverInfo": map[string]string{"binanceId": ex.uid},
							"fundsDetail": []map[string]string{{"currency": "USDC", "amount": "10.000001"}}}
						for k, v := range change {
							row[k] = v
						}
						rows = append(rows, row)
					}
					data, _ := json.Marshal(map[string]any{"code": "000000", "success": true, "data": rows})
					return cryptoMockResponse(string(data)), nil
				case "/api/v5/asset/bills":
					assert.Equal(t, "72", r.URL.Query().Get("type"))
					assert.Equal(t, "USDC", r.URL.Query().Get("ccy"))
					return cryptoMockResponse(fmt.Sprintf(`{"code":"0","data":[
       {"billId":"1","balChg":"10.000001","ccy":"USDC","ts":"%d","type":"1"},
       {"billId":"2","balChg":"-10.000001","ccy":"USDC","ts":"%d","type":"72"},
       {"billId":"3","balChg":"10.000001","ccy":"USDT","ts":"%d","type":"72"},
       {"billId":"4","balChg":"10.000001","ccy":"USDC","ts":"%d","type":"73"},
       {"billId":"5","balChg":"10.000002","ccy":"USDC","ts":"%d","type":"72"}
     ]}`, now.UnixMilli(), now.UnixMilli(), now.UnixMilli(), now.UnixMilli(), now.UnixMilli())), nil
				case "/api/v5/asset/deposit-history":
					assert.Equal(t, "3", r.URL.Query().Get("type"))
					assert.Equal(t, "2", r.URL.Query().Get("state"))
					return cryptoMockResponse(fmt.Sprintf(`{"code":"0","data":[
       {"depId":"6","amt":"10.000001","ccy":"USDC","ts":"%d","state":"2","to":"chain-address"},
       {"depId":"7","amt":"10.000001","ccy":"USDC","ts":"%d","state":"1","fromWdId":"first"},
       {"depId":"8","amt":"10.000001","ccy":"USDC","ts":"%d","state":"2","fromWdId":"second"}
     ]}`, now.UnixMilli(), now.UnixMilli(), now.UnixMilli())), nil
				default:
					t.Errorf("unexpected request path %q", r.URL.Path)
					return cryptoMockResponse("{}"), nil
				}
			})
			ctx := t.Context()
			q := payment.CryptoQuote{Asset: "USDC", Network: ex.Name(), Amount: "10.000001", Rate: "7", ReceiverID: exchangeFixtureUID}
			created, expires := now.Add(-time.Minute), now.Add(time.Minute)
			result, err := ex.CreatePayment(ctx, payment.CreatePaymentRequest{PaymentType: ex.settlement.Method, CryptoQuote: &q, ExpiresAt: expires})
			require.NoError(t, err)
			require.Empty(t, result.QRCode)
			require.Empty(t, result.PayURL)
			require.Equal(t, exchangeFixtureUID, result.CryptoQuote.ReceiverID)
			paid, err := ex.QueryWalletOrder(ctx, "order", q, created, expires)
			require.NoError(t, err)
			require.Equal(t, payment.ProviderStatusPaid, paid.Status)
			require.Equal(t, exchangeFixtureUID, paid.Metadata["receiver_id"])
			if key == payment.TypeOKX {
				require.Equal(t, "deposit-8", paid.TradeNo)
				require.EqualValues(t, 3, count.Load())
			} else {
				require.Equal(t, "M_P_123", paid.TradeNo)
				require.EqualValues(t, 2, count.Load())
			}
			calls := count.Load()
			q.Amount = "10"
			pending, err := ex.QueryWalletOrder(ctx, "order2", q, created, expires)
			require.NoError(t, err)
			require.Equal(t, payment.ProviderStatusPending, pending.Status)
			if key == payment.TypeOKX {
				q.Amount = "10.000002"
				paid, err = ex.QueryWalletOrder(ctx, "order3", q, created, expires)
				require.NoError(t, err)
				require.Equal(t, "bill-5", paid.TradeNo)
			}
			q.ReceiverID = "55"
			_, err = ex.QueryWalletOrder(ctx, "order4", q, created, expires)
			require.Error(t, err)
			require.Equal(t, calls, count.Load())
		})
	}
}

func TestExchangeRejectsMismatchedAccountsAndErrors(t *testing.T) {
	for _, key := range []string{payment.TypeBinance, payment.TypeOKX} {
		_, err := NewExchange(key, "1", map[string]string{"uid": "secret", "apiKey": "k", "secretKey": "test"})
		require.Error(t, err)
		for _, resp := range []string{`{"uid":123}`, `{"code":"0","data":[{"uid":"` + exchangeFixtureUID + `","perm":"read_only,withdraw"}]}`, `{"code":"50000","msg":"fixture-secret"}`} {
			ex := exchangeFixture(t, key)
			ex.client.Transport = cryptoRoundTrip(func(*http.Request) (*http.Response, error) { return cryptoMockResponse(resp), nil })
			err := ex.CheckAccount(t.Context())
			require.Error(t, err)
			require.NotContains(t, err.Error(), "fixture-secret")
		}
	}
}

func TestBinanceHistorySplitsFullWindow(t *testing.T) {
	ex := exchangeFixture(t, payment.TypeBinance)
	var windows []string
	ex.client.Transport = cryptoRoundTrip(func(r *http.Request) (*http.Response, error) {
		first, last := r.URL.Query().Get("startTime"), r.URL.Query().Get("endTime")
		windows = append(windows, first+"-"+last)
		if len(windows) == 1 {
			return cryptoMockResponse(`{"code":"000000","success":true,"data":[` + strings.Repeat("{},", 99) + "{}]}"), nil
		}
		return cryptoMockResponse(`{"code":"000000","success":true,"data":[]}`), nil
	})
	_, err := ex.binanceHistory(t.Context(), 1000, 1999)
	require.NoError(t, err)
	require.Equal(t, []string{"1000-1999", "1000-1499", "1500-1999"}, windows)
}

func TestOKXHistoryUsesOverlappingCursor(t *testing.T) {
	ex := exchangeFixture(t, payment.TypeOKX)
	var calls int
	ex.client.Transport = cryptoRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v5/asset/deposit-history" {
			return cryptoMockResponse(`{"code":"0","data":[]}`), nil
		}
		calls++
		rows := []okxTransfer{}
		if calls == 1 {
			for i := range 100 {
				rows = append(rows, okxTransfer{Type: "72", BillID: strconv.Itoa(i + 1), Amount: "10", Currency: "USDC", At: "1100"})
			}
		} else {
			require.Equal(t, "1101", r.URL.Query().Get("after"))
			rows = append(rows, okxTransfer{Type: "72", BillID: "1", Amount: "10", Currency: "USDC", At: "1100"}, okxTransfer{Type: "72", BillID: "101", Amount: "20", Currency: "USDC", At: "1010"})
		}
		data, _ := json.Marshal(map[string]any{"code": "0", "data": rows})
		return cryptoMockResponse(string(data)), nil
	})
	receipts, err := ex.okxHistory(t.Context(), "USDC", 1000, 1999)
	require.NoError(t, err)
	require.Len(t, receipts, 101)
}
