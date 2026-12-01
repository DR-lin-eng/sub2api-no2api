package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func schedulingRatePolicyTestAccount(id int64, typ string, rate float64) *Account {
	return &Account{ID: id, Platform: PlatformOpenAI, Type: typ, RateMultiplier: &rate}
}

func TestOpenAISchedulingRatePolicyDefaultsPreserveCurrentBehavior(t *testing.T) {
	now := time.Now()
	apiKey := schedulingRatePolicyTestAccount(1, AccountTypeAPIKey, 0.2)
	oauth := schedulingRatePolicyTestAccount(2, AccountTypeOAuth, 0.3)
	policy := defaultOpenAISchedulingRatePolicy()

	_, ok := openAISchedulingRate(apiKey, now, policy)
	require.False(t, ok, "API Key without valid probe stays unranked by default")
	rate, ok := openAISchedulingRate(oauth, now, policy)
	require.True(t, ok)
	require.Equal(t, defaultOpenAIOAuthSchedulingRateMultiplier, rate)
	_, ok = openAISchedulingRate(nil, now, policy)
	require.False(t, ok)
}

func TestOpenAISchedulingRatePolicyAccountRateFallback(t *testing.T) {
	now := time.Now()
	probed := upstreamCostTestAccount(1, UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute)
	unprobed := schedulingRatePolicyTestAccount(2, AccountTypeAPIKey, 0.5)
	oauth := schedulingRatePolicyTestAccount(3, AccountTypeOAuth, 0.7)

	policy := openAISchedulingRatePolicy{oauthMultiplier: 0.05, accountRateFallback: true}
	rate, ok := openAISchedulingRate(probed, now, policy)
	require.True(t, ok)
	require.Equal(t, 0.03, rate, "valid probe still wins over account rate")
	rate, ok = openAISchedulingRate(unprobed, now, policy)
	require.True(t, ok)
	require.Equal(t, 0.5, rate)
	rate, ok = openAISchedulingRate(oauth, now, policy)
	require.True(t, ok)
	require.Equal(t, 0.05, rate)

	policy.oauthUseAccountRate = true
	rate, ok = openAISchedulingRate(oauth, now, policy)
	require.True(t, ok)
	require.Equal(t, 0.7, rate)

	order := newOpenAILegacyUpstreamRateOrder([]*Account{probed, unprobed, oauth}, now, policy)
	require.True(t, order.enabled)
	require.Equal(t, -1, order.compare(probed, unprobed))
	require.Equal(t, -1, order.compare(unprobed, oauth))
}

func BenchmarkOpenAISchedulingRatePolicy(b *testing.B) {
	now := time.Now()
	accounts := make([]*Account, 0, 64)
	for i := 0; i < 64; i++ {
		switch i % 3 {
		case 0:
			accounts = append(accounts, upstreamCostTestAccount(int64(i), UpstreamBillingProbeStatusOK, 0.1+float64(i)/100, now.Add(-time.Minute), 30*time.Minute))
		case 1:
			accounts = append(accounts, schedulingRatePolicyTestAccount(int64(i), AccountTypeAPIKey, 0.4))
		default:
			accounts = append(accounts, schedulingRatePolicyTestAccount(int64(i), AccountTypeOAuth, 0.6))
		}
	}
	for _, tc := range []struct {
		name   string
		policy openAISchedulingRatePolicy
	}{
		{"default", defaultOpenAISchedulingRatePolicy()},
		{"account_fallback", openAISchedulingRatePolicy{oauthMultiplier: 1, accountRateFallback: true, oauthUseAccountRate: true}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = openAIUpstreamCostFactors(accounts, now, tc.policy)
			}
		})
	}
}
