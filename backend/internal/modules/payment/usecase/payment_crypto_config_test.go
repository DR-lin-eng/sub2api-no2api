//go:build unit

package usecase

import (
	"encoding/json"
	"maps"
	"strconv"
	"testing"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/stretchr/testify/require"
)

func TestCryptoProviderSettingsAndLimits(t *testing.T) {
	ctx := t.Context()
	client := newPaymentConfigServiceTestClient(t)
	key := []byte(webhookProviderTestEncryptionKey)
	svc := NewPaymentConfigService(client, nil, key)
	for _, tc := range []struct {
		key, method string
		config      map[string]string
		secrets     []string
	}{
		{payment.TypeCrypto, payment.TRC20Method, map[string]string{"address": "TVqTEPUPiTxhzaSnD9xXEvarUQooLibkXM", "tronGridKey": "fixture-tron-key"}, []string{"tronGridKey"}},
		{payment.TypeBinancePay, payment.TypeBinancePay, map[string]string{"notifyUrl": "https://site.example.org/notify", "returnUrl": "https://site.example.org/return", "apiKey": "fixture-merchant-key", "secretKey": "fixture-secret"}, []string{"apiKey", "secretKey"}},
		{payment.TypeBEpusdt, "crypto_usdc_bep20", map[string]string{"notifyUrl": "https://site.example.org/notify", "returnUrl": "https://site.example.org/return", "tradeType": "usdc.bep20", "apiBase": "https://checkout.example.org", "apiToken": "fixture-token"}, []string{"apiToken"}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			cfg := maps.Clone(tc.config)
			cfg["currency"] = "USD"
			cfg["feeRate"] = "0"
			cfg["fixedRate"] = "1.25"
			req := CreateProviderInstanceRequest{ProviderKey: tc.key, Config: cfg, Name: tc.key, Enabled: true}
			inst, err := svc.CreateProviderInstance(ctx, req)
			require.NoError(t, err)
			require.Equal(t, tc.method, inst.SupportedTypes)
			legacy, err := payment.DecodeProviderConfig(inst.Config, key)
			require.NoError(t, err)
			require.Len(t, legacy, 1)
			for _, secret := range tc.secrets {
				require.NotContains(t, legacy, secret)
			}
			providers, err := svc.ListProviderInstancesWithConfig(ctx)
			require.NoError(t, err)
			data, err := json.Marshal(providers)
			require.NoError(t, err)
			merged := map[string]string{"fixedRate": "", "feeRate": ""}
			for _, secret := range tc.secrets {
				require.NotContains(t, string(data), cfg[secret])
				require.NotContains(t, inst.Config, cfg[secret])
				merged[secret] = ""
			}
			limits, err := svc.GetAvailableMethodLimits(ctx)
			require.NoError(t, err)
			info := limits.Methods[tc.method]
			require.Equal(t, "USD", info.Currency)
			require.NotNil(t, info.Crypto)
			require.Equal(t, "1.25", info.Crypto.FixedRate)
			require.NotNil(t, info.Crypto.FeeRate)
			require.Zero(t, *info.Crypto.FeeRate)
			s, fee, err := svc.cryptoCheckout(ctx, tc.method, 3)
			require.NoError(t, err)
			require.Zero(t, fee)
			require.Equal(t, tc.method, s.Method)
			bad := req
			bad.SupportedTypes = []string{"alipay"}
			_, err = svc.CreateProviderInstance(ctx, bad)
			require.Error(t, err)
			bad = req
			bad.RefundEnabled = true
			_, err = svc.CreateProviderInstance(ctx, bad)
			require.Error(t, err)
			bad = req
			bad.Config = maps.Clone(cfg)
			bad.Config["feeRate"] = "3"
			_, err = svc.CreateProviderInstance(ctx, bad)
			require.Error(t, err)
			_, err = svc.UpdateProviderInstance(ctx, inst.ID, UpdateProviderInstanceRequest{Config: map[string]string{"privateKey": "do-not-store"}})
			require.Error(t, err)
			updated, err := svc.UpdateProviderInstance(ctx, inst.ID, UpdateProviderInstanceRequest{Config: merged})
			require.NoError(t, err)
			stored, err := svc.decryptInstanceConfig(updated)
			require.NoError(t, err)
			for _, secret := range tc.secrets {
				require.Equal(t, tc.config[secret], stored[secret])
			}
			s, fee, err = svc.cryptoCheckout(ctx, tc.method, 3)
			require.NoError(t, err)
			require.Empty(t, s.FixedRate)
			require.Equal(t, 3.0, fee)
			require.NoError(t, svc.DeleteProviderInstance(ctx, inst.ID))
		})
	}
}

func TestCryptoReceiptMatchesOnlyOriginalQuote(t *testing.T) {
	for _, key := range []string{payment.TypeBEpusdt, payment.TypeBinancePay, payment.TypeCrypto} {
		cfg := map[string]string{"apiKey": "offline-key", "apiBase": "https://gateway.example.org", "currency": "USD", "address": "test-address"}
		settings, err := payment.CryptoSettings(key, cfg)
		require.NoError(t, err)
		quote := &payment.CryptoQuote{Asset: settings.Asset, Network: settings.Network, Amount: "4.250001", Rate: "1", RateSource: "fixed", RateTime: time.Now().UTC(), Address: cfg["address"]}
		if key == payment.TypeBinancePay {
			quote.Address = ""
		}
		sel := &payment.InstanceSelection{InstanceID: "9", ProviderKey: key, Config: cfg, CryptoQuote: quote}
		snapshot := buildPaymentOrderProviderSnapshot(sel, CreateOrderRequest{})
		raw, err := json.Marshal(snapshot)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "offline-key")
		require.NotContains(t, string(raw), "gateway.example.org")
		require.NoError(t, json.Unmarshal(raw, &snapshot))
		order := &dbent.PaymentOrder{ProviderKey: &key, ProviderSnapshot: snapshot, PaymentTradeNo: "123", OutTradeNo: "sub2123", PayAmount: 4.25}
		md := map[string]string{"notification_source": "upstream_query", "instance_id": "9", "merchant_id": payment.CryptoMerchantIdentity(key, cfg),
			"order_id": order.OutTradeNo, "currency": "USD", "address": quote.Address, "asset": quote.Asset, "network": quote.Network, "crypto_amount": quote.Amount}
		n := &payment.PaymentNotification{TradeNo: "123", Amount: order.PayAmount, Metadata: md}
		require.NoError(t, validateCryptoReceipt(order, n, key, false))
		for field := range md {
			changed := maps.Clone(md)
			changed[field] = "wrong"
			n.Metadata = changed
			require.Error(t, validateCryptoReceipt(order, n, key, false), field)
		}
		n.Metadata = md
		n.TradeNo = strconv.Itoa(456)
		require.Error(t, validateCryptoReceipt(order, n, key, false))
		if key == payment.TypeBEpusdt {
			n.TradeNo = "123"
			n.Amount = 4.2499
			require.Error(t, validateCryptoReceipt(order, n, key, true))
		}
	}
}

func TestTRC20ReservationRejectsSharedGatewayAddress(t *testing.T) {
	ctx := t.Context()
	client := newPaymentConfigServiceTestClient(t)
	const address = "TVqTEPUPiTxhzaSnD9xXEvarUQooLibkXM"
	user, err := client.User.Create().SetEmail("wallet@fixture.invalid").SetPasswordHash("fixture").Save(ctx)
	require.NoError(t, err)
	for i, key := range []string{payment.TypeCrypto, payment.TypeBEpusdt} {
		other := payment.TypeCrypto
		if key == payment.TypeCrypto {
			other = payment.TypeBEpusdt
		}
		order, err := client.PaymentOrder.Create().SetUserID(user.ID).SetUserName("wallet").SetUserEmail(user.Email).
			SetAmount(10).SetPayAmount(70).SetRechargeCode("unused-" + key).SetOutTradeNo("test-" + key).
			SetProviderKey(key).SetPaymentType(payment.TRC20Method).SetPaymentTradeNo("").SetQrCode(address).
			SetStatus(payment.OrderStatusCancelled).SetExpiresAt(time.Now().Add(time.Minute)).
			SetClientIP("127.0.0.1").SetSrcHost("fixture.invalid").SetProviderSnapshot(map[string]any{
			"crypto_quote": map[string]any{"asset": "USDT", "network": "TRC20", "amount": "10", "rate": "7", "address": address},
		}).Save(ctx)
		require.NoError(t, err)
		require.Error(t, guardTRC20Owner(ctx, client, address, other))
		require.NoError(t, guardTRC20Owner(ctx, client, address, key))
		if i == 0 {
			selection := &payment.InstanceSelection{ProviderKey: key, SupportedTypes: payment.TRC20Method, CryptoQuote: &payment.CryptoQuote{Address: address, Amount: "10"}}
			require.NoError(t, reserveTransferAmount(ctx, client, selection))
			require.Equal(t, "10.000001", selection.CryptoQuote.Amount)
		}
		_, err = client.PaymentOrder.UpdateOneID(order.ID).SetExpiresAt(time.Now().Add(-25 * time.Hour)).Save(ctx)
		require.NoError(t, err)
		require.NoError(t, guardTRC20Owner(ctx, client, address, other))
	}
}

func TestCryptoLimitKeysAndBounds(t *testing.T) {
	require.NoError(t, validateCryptoLimits(`{"crypto_usdt_trc20":{"singleMax":100}}`, payment.TRC20Method))
	for _, raw := range []string{
		`{"crypto_usdt_erc20":{"singleMax":1}}`, `{"crypto_usdt_trc20":{"dailyLimit":-1}}`,
		`{"crypto_usdt_trc20":{"singleMin":20,"singleMax":10}}`, `not-json`,
	} {
		require.Error(t, validateCryptoLimits(raw, payment.TRC20Method))
	}
}
