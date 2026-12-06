package usecase

import (
	"context"
	"math"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/stretchr/testify/require"
)

func TestPaymentMultiplierPreservesSixDecimalsAndCurrencySettlement(t *testing.T) {
	repo := &paymentConfigSettingRepoStub{}
	svc := &PaymentConfigService{settingRepo: repo}
	multiplier := 0.140845
	require.NoError(t, svc.UpdatePaymentConfig(context.Background(), UpdatePaymentConfigRequest{BalanceRechargeMultiplier: &multiplier}))
	require.Equal(t, "0.140845", repo.values[appsettings.SettingBalanceRechargeMult])
	cfg := svc.parsePaymentConfig(repo.values)
	require.Equal(t, multiplier, cfg.BalanceRechargeMultiplier)
	require.Equal(t, 14.08, quoteRechargeBonus(cfg, 100, "CNY").Credited)
	for _, bad := range []float64{0, -1, 0.1408451, 1e-13, math.SmallestNonzeroFloat64, math.NaN(), math.Inf(1)} {
		require.Error(t, svc.UpdatePaymentConfig(context.Background(), UpdatePaymentConfigRequest{BalanceRechargeMultiplier: &bad}))
	}
	minimum := 0.000001
	require.NoError(t, svc.UpdatePaymentConfig(context.Background(), UpdatePaymentConfigRequest{BalanceRechargeMultiplier: &minimum}))
	require.Equal(t, "0.000001", repo.values[appsettings.SettingBalanceRechargeMult])
	large := math.MaxFloat64
	require.NoError(t, svc.UpdatePaymentConfig(context.Background(), UpdatePaymentConfigRequest{BalanceRechargeMultiplier: &large}))
	require.Equal(t, large, svc.parsePaymentConfig(repo.values).BalanceRechargeMultiplier)
}
