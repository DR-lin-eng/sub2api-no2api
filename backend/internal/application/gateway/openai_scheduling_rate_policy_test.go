package gateway

import (
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func schedulingRatePolicyTestAccount(id int64, typ string, rate float64) *domain.Account {
	return &domain.Account{ID: id, Platform: domain.PlatformOpenAI, Type: typ, RateMultiplier: &rate}
}

func TestOpenAISchedulingRatePolicyDefaultsPreserveCurrentBehavior(t *testing.T) {
	now := time.Now()
	apiKey := schedulingRatePolicyTestAccount(1, domain.AccountTypeAPIKey, 0.2)
	oauth := schedulingRatePolicyTestAccount(2, domain.AccountTypeOAuth, 0.3)
	policy := gatewayprotocol.DefaultOpenAISchedulingRatePolicy()

	_, ok := gatewayprotocol.OpenAISchedulingRate(apiKey, now, policy)
	require.False(t, ok, "API Key without valid probe stays unranked by default")
	rate, ok := gatewayprotocol.OpenAISchedulingRate(oauth, now, policy)
	require.True(t, ok)
	require.Equal(t, appsettings.DefaultOpenAIOAuthSchedulingRateMultiplier, rate)
	_, ok = gatewayprotocol.OpenAISchedulingRate(nil, now, policy)
	require.False(t, ok)
}

func TestOpenAISchedulingRatePolicyAccountRateFallback(t *testing.T) {
	now := time.Now()
	probed := testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute)
	unprobed := schedulingRatePolicyTestAccount(2, domain.AccountTypeAPIKey, 0.5)
	oauth := schedulingRatePolicyTestAccount(3, domain.AccountTypeOAuth, 0.7)

	policy := gatewayprotocol.OpenAISchedulingRatePolicy{OauthMultiplier: 0.05, AccountRateFallback: true}
	rate, ok := gatewayprotocol.OpenAISchedulingRate(probed, now, policy)
	require.True(t, ok)
	require.Equal(t, 0.03, rate, "valid probe still wins over account rate")
	rate, ok = gatewayprotocol.OpenAISchedulingRate(unprobed, now, policy)
	require.True(t, ok)
	require.Equal(t, 0.5, rate)
	rate, ok = gatewayprotocol.OpenAISchedulingRate(oauth, now, policy)
	require.True(t, ok)
	require.Equal(t, 0.05, rate)

	policy.OauthUseAccountRate = true
	rate, ok = gatewayprotocol.OpenAISchedulingRate(oauth, now, policy)
	require.True(t, ok)
	require.Equal(t, 0.7, rate)

	order := appscheduler.NewOpenAILegacyUpstreamRateOrder([]*domain.Account{probed, unprobed, oauth}, now, policy)
	require.True(t, order.Enabled)
	require.Equal(t, -1, order.Compare(probed, unprobed))
	require.Equal(t, -1, order.Compare(unprobed, oauth))
}

func BenchmarkOpenAISchedulingRatePolicy(b *testing.B) {
	now := time.Now()
	accounts := make([]*domain.Account, 0, 64)
	for i := 0; i < 64; i++ {
		switch i % 3 {
		case 0:
			accounts = append(accounts, testutil.UpstreamCostTestAccount(int64(i), gatewayprotocol.UpstreamBillingProbeStatusOK, 0.1+float64(i)/100, now.Add(-time.Minute), 30*time.Minute))
		case 1:
			accounts = append(accounts, schedulingRatePolicyTestAccount(int64(i), domain.AccountTypeAPIKey, 0.4))
		default:
			accounts = append(accounts, schedulingRatePolicyTestAccount(int64(i), domain.AccountTypeOAuth, 0.6))
		}
	}
	for _, tc := range []struct {
		name   string
		policy gatewayprotocol.OpenAISchedulingRatePolicy
	}{
		{"default", gatewayprotocol.DefaultOpenAISchedulingRatePolicy()},
		{"account_fallback", gatewayprotocol.OpenAISchedulingRatePolicy{OauthMultiplier: 1, AccountRateFallback: true, OauthUseAccountRate: true}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = appscheduler.OpenAIUpstreamCostFactors(accounts, now, tc.policy)
			}
		})
	}
}
