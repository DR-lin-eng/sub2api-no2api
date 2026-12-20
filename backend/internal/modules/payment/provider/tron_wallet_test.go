package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/stretchr/testify/require"
)

func TestTronWalletConfirmedTransfersOnly(t *testing.T) {
	ctx := t.Context()
	for _, addr := range []string{"", "0xnotTron", tronUSDT, testTronDestination[:33] + "Q", "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb"} {
		_, err := NewTronWallet("3", map[string]string{"address": addr})
		require.Error(t, err, addr)
	}
	require.Equal(t, "a614f803b6fd780986a42c78ec9c7f77e6ded13c", tronHexAddress(tronUSDT))
	wallet, err := NewTronWallet("3", map[string]string{"address": testTronDestination, "tronGridKey": "fixture-key", "fixedRate": "1"})
	require.NoError(t, err)
	q, err := QuoteCrypto(ctx, wallet.settlement, "4.250001")
	require.NoError(t, err)
	q.Address = testTronDestination
	start := time.Now().Add(-time.Minute)
	deadline := start.Add(10 * time.Minute)
	created, err := wallet.CreatePayment(ctx, payment.CreatePaymentRequest{PaymentType: payment.TRC20Method, CryptoQuote: q, ExpiresAt: deadline})
	require.NoError(t, err)
	require.Equal(t, q.Address, created.QRCode)
	_, err = wallet.VerifyNotification(ctx, "", nil)
	require.Error(t, err)
	hash := strings.Repeat("a", 64)
	tx := tronTransfer{ID: hash, At: start.Add(20 * time.Second).UnixMilli(), Type: "Transfer", To: testTronDestination, From: testTronSender, Value: "4250001"}
	tx.Token.Address = tronUSDT
	tx.Token.Decimals = 6
	transfer := tx
	receiptState := "SUCCESS"
	destination := fmt.Sprintf("%064s", tronHexAddress(testTronDestination))
	calls := 0
	wallet.index = nil // mutate the upstream response on each check
	wallet.client.Transport = cryptoRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "api.trongrid.io", req.URL.Host)
		require.Equal(t, "fixture-key", req.Header.Get("TRON-PRO-API-KEY"))
		switch req.URL.Path {
		case "/v1/accounts/" + testTronDestination + "/transactions/trc20":
			require.Equal(t, "GET", req.Method)
			require.Equal(t, "true", req.URL.Query().Get("only_confirmed"))
			require.Equal(t, "true", req.URL.Query().Get("only_to"))
			require.Equal(t, tronUSDT, req.URL.Query().Get("contract_address"))
			if req.URL.Query().Get("fingerprint") == "" {
				return cryptoMockResponse(`{"success":true,"data":[],"meta":{"fingerprint":"page2","links":{"next":"https://invalid.example/"}}}`), nil
			}
			require.Equal(t, "page2", req.URL.Query().Get("fingerprint"))
			body, _ := json.Marshal(map[string]any{"success": true, "data": []tronTransfer{transfer}})
			return cryptoMockResponse(string(body)), nil
		case "/walletsolidity/gettransactioninfobyid":
			body, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.JSONEq(t, `{"value":"`+hash+`"}`, string(body))
			info := map[string]any{"id": hash, "blockTimeStamp": tx.At, "receipt": map[string]string{"result": receiptState},
				"log": []map[string]any{{"address": tronHexAddress(tronUSDT), "topics": []string{transferTopic, fmt.Sprintf("%064s", tronHexAddress(testTronSender)), destination}, "data": fmt.Sprintf("%064x", 4250001)}}}
			wire, _ := json.Marshal(info)
			return cryptoMockResponse(string(wire)), nil
		default:
			t.Fatalf("unexpected path %s", req.URL.Path)
			return nil, nil
		}
	})
	lookup := func() (*payment.QueryOrderResponse, error) {
		return wallet.QueryWalletOrder(ctx, "sub2_42", *q, start, deadline)
	}
	paid, err := lookup()
	require.NoError(t, err)
	require.Equal(t, 3, calls)
	require.Equal(t, payment.ProviderStatusPaid, paid.Status)
	require.Equal(t, hash, paid.TradeNo)
	require.Equal(t, q.Amount, paid.Metadata["crypto_amount"])
	require.Equal(t, "sub2_42", paid.Metadata["order_id"])
	for _, mutate := range []func(*tronTransfer){
		func(r *tronTransfer) { r.Type = "Approval" },
		func(r *tronTransfer) { r.Token.Address = testTronSender },
		func(r *tronTransfer) { r.Token.Decimals = 18 },
		func(r *tronTransfer) { r.At = start.Add(-time.Second).UnixMilli() },
		func(r *tronTransfer) { r.At = deadline.Add(time.Minute).UnixMilli() },
		func(r *tronTransfer) { r.Value = "4250000" },
		func(r *tronTransfer) { r.Value = "4250002" },
		func(r *tronTransfer) { r.To = testTronSender },
		func(r *tronTransfer) { r.From = testTronDestination },
		func(r *tronTransfer) { r.ID = "invalid" },
	} {
		transfer = tx
		mutate(&transfer)
		pending, err := lookup()
		require.NoError(t, err)
		require.Equal(t, payment.ProviderStatusPending, pending.Status)
	}
	transfer = tx
	receiptState = "REVERT"
	_, err = lookup()
	require.Error(t, err)
	receiptState = "SUCCESS"
	destination = strings.Repeat("1", 64)
	_, err = lookup()
	require.Error(t, err)
}
