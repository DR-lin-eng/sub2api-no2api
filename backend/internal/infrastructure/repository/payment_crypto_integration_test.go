//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	payapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment/usecase"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type cryptoCheckoutSettings struct{ ports.SettingRepository }

func (cryptoCheckoutSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{appsettings.SettingPaymentEnabled: "true", appsettings.SettingRechargeFeeRate: "9", appsettings.SettingBalanceRechargeMult: "2", appsettings.SettingSubscriptionUSDToCNYRate: "7"}, nil
}

// Two independently selected instances share a destination. These transactions
// must serialize across users even when the per-merchant row locks differ.
func TestCryptoWalletConcurrentCheckoutAndReceiptsPostgres(t *testing.T) {
	ctx := t.Context()
	client := testEntClient(t)
	key := make([]byte, payment.AES256KeySize)
	settings := payapp.NewPaymentConfigService(client, cryptoCheckoutSettings{}, key)
	users := NewUserRepository(client, integrationDB)
	groups := NewGroupRepository(client, integrationDB)
	subscriptions := service.NewSubscriptionService(groups, NewUserSubscriptionRepository(client), nil, client, nil)
	redeems := service.NewRedeemService(NewRedeemCodeRepository(client), users, subscriptions, nil, nil, client, nil, nil)
	svc := payapp.NewPaymentService(client, payment.NewRegistry(), payment.NewDefaultLoadBalancer(client, key), redeems, subscriptions, settings, users, groups, nil)
	const address = "TVqTEPUPiTxhzaSnD9xXEvarUQooLibkXM"
	cfg := map[string]string{"address": address, "fixedRate": "7", "currency": "CNY", "feeRate": "2.5", "tronGridKey": fmt.Sprintf("fixture-secret-%d", time.Now().UnixNano())}
	for i := 0; i < 2; i++ {
		inst, err := settings.CreateProviderInstance(ctx, payapp.CreateProviderInstanceRequest{
			ProviderKey: payment.TypeCrypto, Name: fmt.Sprintf("test wallet %d", i), Config: cfg, Enabled: true,
		})
		require.NoError(t, err)
		require.NotContains(t, inst.Config, "fixture-secret")
		t.Cleanup(func() { cleanupPaymentRecoveryFixture(inst.ID) })
	}
	const count = 6
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make([]*payapp.CreateOrderResponse, count)
	errs := make([]error, count)
	for i := range count {
		user, err := client.User.Create().SetEmail(fmt.Sprintf("crypto-%d-%d@fixture.invalid", time.Now().UnixNano(), i)).SetPasswordHash("fixture").Save(ctx)
		require.NoError(t, err)
		wg.Go(func() {
			<-start
			results[i], errs[i] = svc.CreateOrder(ctx, payapp.CreateOrderRequest{UserID: user.ID, Amount: 70, PaymentType: payment.TRC20Method, SrcHost: "fixture.invalid", ClientIP: "127.0.0.1"})
		})
	}
	close(start)
	wg.Wait()
	amounts := map[string]bool{}
	instances := map[string]bool{}
	orders := make([]*dbent.PaymentOrder, count)
	for i, res := range results {
		require.NoError(t, errs[i])
		require.NotNil(t, res.CryptoQuote)
		require.Equal(t, 71.75, res.PayAmount)
		require.Equal(t, 140.0, res.Amount)
		require.Equal(t, 2.5, res.FeeRate)
		require.Equal(t, address, res.QRCode)
		require.False(t, amounts[res.CryptoQuote.Amount])
		amounts[res.CryptoQuote.Amount] = true
		stored, err := client.PaymentOrder.Get(ctx, res.OrderID)
		require.NoError(t, err)
		require.Equal(t, res.CryptoQuote, payapp.PaymentOrderCryptoQuote(stored))
		require.Equal(t, "CNY", payapp.PaymentOrderCurrency(stored))
		instances[*stored.ProviderInstanceID] = true
		orders[i] = stored
	}
	require.Len(t, instances, 2)
	require.True(t, amounts["10.25"])
	require.True(t, amounts["10.250005"])
	// Caller-supplied metadata never suffices to credit a wallet.
	require.Error(t, svc.HandlePaymentNotification(ctx, &payment.PaymentNotification{
		Status: payment.NotificationStatusSuccess, OrderID: orders[0].OutTradeNo,
		TradeNo: strings.Repeat("a", 64), Metadata: map[string]string{"notification_source": "upstream_query"},
	}, payment.TypeCrypto))
	// A subscription converts USD to CNY once, then applies the gateway
	// fee and the frozen token rate. Ignore the supplied amount for plans.
	group, err := client.Group.Create().SetName(fmt.Sprintf("crypto-sub-%d", time.Now().UnixNano())).SetPlatform("openai").SetSubscriptionType(service.SubscriptionTypeSubscription).Save(ctx)
	require.NoError(t, err)
	plan, err := settings.CreatePlan(ctx, payapp.CreatePlanRequest{GroupID: group.ID, Name: "crypto sub", Price: 10, ValidityUnit: "day", ValidityDays: 30, ForSale: true})
	require.NoError(t, err)
	subOrder, err := svc.CreateOrder(ctx, payapp.CreateOrderRequest{UserID: orders[0].UserID, Amount: 0.01, PaymentType: payment.TRC20Method, OrderType: payment.OrderTypeSubscription, PlanID: plan.ID, SrcHost: "fixture.invalid", ClientIP: "127.0.0.1"})
	require.NoError(t, err)
	require.Equal(t, 71.75, subOrder.PayAmount)
	require.Equal(t, "10.250006", subOrder.CryptoQuote.Amount)
	storedSub, err := client.PaymentOrder.Get(ctx, subOrder.OrderID)
	require.NoError(t, err)
	// A transaction with two matching logs must be consumed only once.
	// A separate confirmed transaction pays for the subscription.
	require.Eventually(t, func() bool { return time.Now().UnixMilli() > storedSub.CreatedAt.UnixMilli() }, time.Second, 5*time.Millisecond)
	mockTronReceipts(t, []string{results[0].CryptoQuote.Amount, results[1].CryptoQuote.Amount, subOrder.CryptoQuote.Amount}, time.Now().UnixMilli())
	for _, tc := range []struct {
		order  *dbent.PaymentOrder
		status string
	}{
		{orders[2], payment.OrderStatusPending},
		{orders[0], payment.OrderStatusCompleted},
		{orders[0], payment.OrderStatusCompleted},
		{orders[1], payment.OrderStatusPending},
		{storedSub, payment.OrderStatusCompleted},
		{storedSub, payment.OrderStatusCompleted},
	} {
		got, err := svc.VerifyOrderByOutTradeNo(ctx, tc.order.OutTradeNo, tc.order.UserID)
		require.NoError(t, err)
		require.Equal(t, tc.status, got.Status)
	}
	other, err := client.User.Get(ctx, orders[1].UserID)
	require.NoError(t, err)
	require.Zero(t, other.Balance)
	subscription, err := subscriptions.GetActiveSubscription(ctx, storedSub.UserID, group.ID)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().AddDate(0, 0, 30), subscription.ExpiresAt, time.Minute)
	payer, err := client.User.Get(ctx, storedSub.UserID)
	require.NoError(t, err)
	require.Equal(t, 140.0, payer.Balance)
	id, err := strconv.ParseInt(*orders[0].ProviderInstanceID, 10, 64)
	require.NoError(t, err)
	_, err = settings.UpdateProviderInstance(ctx, id, payapp.UpdateProviderInstanceRequest{Config: map[string]string{"address": "TUoHaVjx7n5xz8LwPRDckgFrDWhMhuSuJM"}})
	require.Error(t, err)
}

// Exercise the complete path from account verification to the database-backed
// redemption service. Only exchange HTTP responses are local fixtures.
func TestCryptoExchangeSettlementPostgres(t *testing.T) {
	for _, platform := range []string{payment.TypeBinance, payment.TypeOKX} {
		t.Run(platform, func(t *testing.T) {
			ctx := t.Context()
			client := testEntClient(t)
			key := make([]byte, payment.AES256KeySize)
			settings := payapp.NewPaymentConfigService(client, cryptoCheckoutSettings{}, key)
			users := NewUserRepository(client, integrationDB)
			redeems := service.NewRedeemService(NewRedeemCodeRepository(client), users, nil, nil, nil, client, nil, nil)
			svc := payapp.NewPaymentService(client, payment.NewRegistry(), payment.NewDefaultLoadBalancer(client, key), redeems, nil, settings, users, nil, nil)
			user, err := client.User.Create().SetEmail(fmt.Sprintf("exchange-%d@fixture.invalid", time.Now().UnixNano())).SetPasswordHash("fixture").Save(ctx)
			require.NoError(t, err)
			const uid = "912345678987654321"
			cfg := map[string]string{"uid": uid, "asset": "USDC", "currency": "USD", "apiKey": fmt.Sprintf("fixture-%d", time.Now().UnixNano()), "secretKey": "fixture-secret", "fixedRate": "1", "feeRate": "0"}
			host := "api.binance.com"
			if platform == payment.TypeOKX {
				host = "www.okx.com"
				cfg["passphrase"] = "fixture-passphrase"
			}
			var when atomic.Int64
			attachMockMerchant(t, host, false, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					w.WriteHeader(400)
					return
				}
				switch r.URL.Path {
				case "/api/v3/account":
					_, _ = fmt.Fprintf(w, `{"uid":%s}`, uid)
				case "/api/v5/account/config":
					_, _ = fmt.Fprintf(w, `{"code":"0","data":[{"uid":"%s","perm":"read_only"}]}`, uid)
				case "/sapi/v1/pay/transactions":
					_, _ = fmt.Fprintf(w, `{"success":true,"code":"000000","data":[{"transactionId":"M_P_101","orderType":"C2C","amount":"25.00000100","currency":"USDC","receiverInfo":{"binanceId":"%s"},"transactionTime":%d}]}`, uid, when.Load())
				case "/api/v5/asset/bills":
					_, _ = fmt.Fprintf(w, `{"code":"0","data":[{"billId":"101","type":"72","balChg":"25.000001","ccy":"USDC","ts":"%d"}]}`, when.Load())
				case "/api/v5/asset/deposit-history":
					_, _ = fmt.Fprint(w, `{"code":"0","data":[]}`)
				default:
					w.WriteHeader(404)
				}
			})
			create := payapp.CreateProviderInstanceRequest{ProviderKey: platform, Name: "fixture", Enabled: true, Config: cfg}
			cfg["uid"] = "10000"
			_, err = settings.CreateProviderInstance(ctx, create)
			require.Error(t, err)
			cfg["uid"] = uid
			inst, err := settings.CreateProviderInstance(ctx, create)
			require.NoError(t, err)
			t.Cleanup(func() { cleanupPaymentRecoveryFixture(inst.ID) })
			require.Equal(t, "crypto_"+platform+"_usdc", inst.SupportedTypes)
			providers, err := settings.ListProviderInstancesWithConfig(ctx)
			require.NoError(t, err)
			for _, item := range providers {
				if item.ID == inst.ID {
					require.NotContains(t, item.Config, "apiKey")
					require.NotContains(t, item.Config, "secretKey")
					require.NotContains(t, item.Config, "passphrase")
				}
			}
			checkout, err := settings.GetAvailableMethodLimits(ctx)
			require.NoError(t, err)
			require.Equal(t, "USDC", checkout.Methods[inst.SupportedTypes].Crypto.Asset)
			request := payapp.CreateOrderRequest{UserID: user.ID, Amount: 25, PaymentType: inst.SupportedTypes, SrcHost: "fixture.invalid", ClientIP: "127.0.0.1"}
			first, err := svc.CreateOrder(ctx, request)
			require.NoError(t, err)
			require.Empty(t, first.QRCode)
			require.Equal(t, "25", first.CryptoQuote.Amount)
			second, err := svc.CreateOrder(ctx, request)
			require.NoError(t, err)
			require.Equal(t, "25.000001", second.CryptoQuote.Amount)
			require.Equal(t, uid, second.CryptoQuote.ReceiverID)
			require.Empty(t, second.CryptoQuote.Address)
			// A transfer posted after checkout but before expiry, with millisecond precision.
			require.Eventually(t, func() bool {
				tms := time.Now().UnixMilli()
				if tms <= second.ExpiresAt.Add(-30*time.Minute).UnixMilli()+5 {
					return false
				}
				when.Store(tms)
				return true
			}, time.Second, 10*time.Millisecond)
			order, err := svc.VerifyOrderByOutTradeNo(ctx, first.OutTradeNo, user.ID)
			require.NoError(t, err)
			require.Equal(t, payment.OrderStatusPending, order.Status)
			for range 2 {
				order, err = svc.VerifyOrderByOutTradeNo(ctx, second.OutTradeNo, user.ID)
				require.NoError(t, err)
				require.Equal(t, payment.OrderStatusCompleted, order.Status)
				require.Equal(t, 25.0, order.PayAmount)
				require.NotEmpty(t, order.PaymentTradeNo)
			}
			final, err := client.User.Get(ctx, user.ID)
			require.NoError(t, err)
			require.Equal(t, 50.0, final.Balance)
			_, _, err = svc.PrepareRefund(ctx, order.ID, 25, "fixture", true, true)
			require.Error(t, err)
		})
	}
}

func mockTronReceipts(t *testing.T, amounts []string, at int64) {
	t.Helper()
	const contract = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
	const destination = "TVqTEPUPiTxhzaSnD9xXEvarUQooLibkXM"
	const sender = "TUoHaVjx7n5xz8LwPRDckgFrDWhMhuSuJM"
	events := map[string][]map[string]any{}
	var transfers []map[string]any
	for i, amount := range amounts {
		id := strings.Repeat("a", 64)
		if i == 2 {
			id = strings.Repeat("b", 64)
		}
		units := decimal.RequireFromString(amount).Shift(6).IntPart()
		transfers = append(transfers, map[string]any{
			"transaction_id": id, "type": "Transfer", "from": sender, "to": destination, "block_timestamp": at, "value": strconv.FormatInt(units, 10),
			"token_info": map[string]any{"address": contract, "decimals": 6},
		})
		events[id] = append(events[id], map[string]any{"address": "a614f803b6fd780986a42c78ec9c7f77e6ded13c", "data": fmt.Sprintf("%064x", units), "topics": []string{
			"ddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef",
			"000000000000000000000000ce8a0cf0c16d48bcf22825f6053248df653c89ca",
			"000000000000000000000000d9eb1101ba37f55c436cc668ed1ac18d23d6c663",
		}})
	}
	attachMockMerchant(t, "api.trongrid.io", false, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/accounts/" + destination + "/transactions/trc20":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": transfers})
		case "/walletsolidity/gettransactioninfobyid":
			var q map[string]string
			if json.NewDecoder(r.Body).Decode(&q) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			id := q["value"]
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "blockTimeStamp": at, "receipt": map[string]string{"result": "SUCCESS"}, "log": events[id]})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}
