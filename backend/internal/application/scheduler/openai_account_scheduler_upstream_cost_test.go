package scheduler

import (
	"math"
	"strconv"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

var (
	benchmarkAppliedOpenAIUpstreamCost bool
	benchmarkOpenAIUpstreamRate        float64
)

func BenchmarkApplyOpenAIUpstreamCostFactors(b *testing.B) {
	now := time.Date(2026, time.July, 13, 12, 0, 0, 0, time.UTC)
	for _, size := range []int{64, 256} {
		candidates := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, size)
		for i := range size {
			rate := 0.01 + float64((i%17)+1)/20
			candidates = append(candidates, gatewayprotocol.OpenAIAccountCandidateScore{
				Account: testutil.UpstreamCostTestAccount(int64(i+1), gatewayprotocol.UpstreamBillingProbeStatusOK, rate, now.Add(-time.Minute), 30*time.Minute),
			})
		}
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				benchmarkAppliedOpenAIUpstreamCost = gatewayprotocol.ApplyOpenAIUpstreamCostFactors(candidates, now, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())
			}
		})
	}
}

func BenchmarkOpenAIFreshUpstreamBillingRate(b *testing.B) {
	now := time.Date(2026, time.July, 13, 12, 0, 0, 0, time.UTC)
	account := testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.25, now.Add(-time.Minute), 30*time.Minute)
	b.ReportAllocs()
	for range b.N {
		benchmarkOpenAIUpstreamRate, _ = gatewayprotocol.OpenAIFreshUpstreamBillingRate(account, now)
	}
}

func TestOpenAICostOverflowExpandedOnlyWhenCostAddsCandidates(t *testing.T) {
	candidates := []gatewayprotocol.OpenAIAccountCandidateScore{
		{Account: &domain.Account{ID: 1, Extra: map[string]any{"openai_compact_supported": true}}},
		{Account: &domain.Account{ID: 2}},
	}
	plan := OpenAIAccountLoadPlan{Candidates: candidates, TopK: 1, IncludeOverflowFallback: true}
	require.True(t, openAICostOverflowExpanded(domain.OpenAIAccountScheduleRequest{}, plan))
	require.False(t, openAICostOverflowExpanded(domain.OpenAIAccountScheduleRequest{RequireCompact: true}, plan),
		"one candidate per compact tier does not expand either tier's top-k")
	plan.TopK = len(candidates)
	require.False(t, openAICostOverflowExpanded(domain.OpenAIAccountScheduleRequest{}, plan))
	plan.IncludeOverflowFallback = false
	plan.TopK = 1
	require.False(t, openAICostOverflowExpanded(domain.OpenAIAccountScheduleRequest{}, plan))
}

func TestOpenAIFreshUpstreamBillingRateRecomputesPeakAtSelectionTime(t *testing.T) {
	receivedAt := time.Date(2026, 7, 13, 17, 30, 0, 0, time.UTC)
	account := testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.4, receivedAt, time.Hour)
	snapshot, ok := account.Extra[appsettings.UpstreamBillingProbeExtraKey].(map[string]any)
	require.True(t, ok)
	snapshot["data"] = map[string]any{
		"billing_scope":             "token",
		"resolved_rate_multiplier":  0.4,
		"peak_rate_enabled":         true,
		"peak_start":                "09:00",
		"peak_end":                  "18:00",
		"peak_rate_multiplier":      2.0,
		"applied_peak_multiplier":   2.0,
		"effective_rate_multiplier": 0.8,
		"timezone":                  "UTC",
	}

	duringPeak, ok := gatewayprotocol.OpenAIFreshUpstreamBillingRate(account, time.Date(2026, 7, 13, 17, 59, 0, 0, time.UTC))
	require.True(t, ok)
	require.Equal(t, 0.8, duringPeak)

	afterPeak, ok := gatewayprotocol.OpenAIFreshUpstreamBillingRate(account, time.Date(2026, 7, 13, 18, 1, 0, 0, time.UTC))
	require.True(t, ok)
	require.Equal(t, 0.4, afterPeak)
}

func TestOpenAIFreshUpstreamBillingRateRejectsMalformedSnapshotTimes(t *testing.T) {
	now := time.Date(2026, 7, 13, 12, 0, 0, 0, time.UTC)
	for _, field := range []string{"received_at", "fresh_until", "next_probe_at"} {
		t.Run(field, func(t *testing.T) {
			account := testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.4, now.Add(-time.Minute), 30*time.Minute)
			snapshot, ok := account.Extra[appsettings.UpstreamBillingProbeExtraKey].(map[string]any)
			require.True(t, ok)
			snapshot[field] = "not-a-timestamp"

			_, ok = gatewayprotocol.OpenAIFreshUpstreamBillingRate(account, now)
			require.False(t, ok)
		})
	}
}

func TestOpenAIUpstreamCostFactorsSparseProbeIsNeutral(t *testing.T) {
	now := time.Date(2026, 7, 13, 12, 0, 0, 0, time.UTC)
	accounts := make([]*domain.Account, 0, 10)
	accounts = append(accounts, testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 1, now.Add(-time.Minute), 30*time.Minute))
	for id := int64(2); id <= 10; id++ {
		accounts = append(accounts, &domain.Account{
			ID:       id,
			Platform: domain.PlatformOpenAI,
			Type:     domain.AccountTypeAPIKey,
			Extra: map[string]any{
				appsettings.UpstreamBillingProbeExtraKey: map[string]any{
					"status":          gatewayprotocol.UpstreamBillingProbeStatusFailed,
					"last_attempt_at": now.UTC().Format(time.RFC3339Nano),
					"next_probe_at":   now.Add(time.Hour).UTC().Format(time.RFC3339Nano),
				},
			},
		})
	}

	factors := OpenAIUpstreamCostFactors(accounts, now, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())
	for id := int64(1); id <= 10; id++ {
		require.Equal(t, appsettings.OpenAIUpstreamCostNeutralFactor, factors[id])
	}
}

func TestOpenAIUpstreamCostFactorsCoverageShrinksSparseSignal(t *testing.T) {
	now := time.Date(2026, 7, 13, 12, 0, 0, 0, time.UTC)
	accounts := []*domain.Account{
		testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute),
		testutil.UpstreamCostTestAccount(2, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.8, now.Add(-time.Minute), 30*time.Minute),
	}
	for id := int64(3); id <= 10; id++ {
		accounts = append(accounts, &domain.Account{ID: id, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey})
	}

	factors := OpenAIUpstreamCostFactors(accounts, now, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())
	center := math.Sqrt(0.03 * 0.8)
	require.InDelta(t, 0.5+0.2*(1/(1+0.03/center)-0.5), factors[1], 1e-12)
	require.InDelta(t, 0.5+0.2*(1/(1+0.8/center)-0.5), factors[2], 1e-12)
	require.Equal(t, appsettings.OpenAIUpstreamCostNeutralFactor, factors[3])
}

func TestOpenAIUpstreamCostFactorsUseMedianAgainstOutlier(t *testing.T) {
	now := time.Date(2026, 7, 13, 12, 0, 0, 0, time.UTC)
	accounts := []*domain.Account{
		testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.1, now.Add(-time.Minute), 30*time.Minute),
		testutil.UpstreamCostTestAccount(2, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.2, now.Add(-time.Minute), 30*time.Minute),
		testutil.UpstreamCostTestAccount(3, gatewayprotocol.UpstreamBillingProbeStatusOK, 100, now.Add(-time.Minute), 30*time.Minute),
	}

	factors := OpenAIUpstreamCostFactors(accounts, now, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())
	require.InDelta(t, 2.0/3.0, factors[1], 1e-12)
	require.InDelta(t, 0.5, factors[2], 1e-12)
	require.InDelta(t, 1/(1+100/0.2), factors[3], 1e-12)
}

func TestOpenAILegacyUpstreamRateOrderRequiresComparableRates(t *testing.T) {
	now := time.Now()
	oneKnown := NewOpenAILegacyUpstreamRateOrder([]*domain.Account{
		testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute),
		{ID: 2, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey},
	}, now, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())
	require.False(t, oneKnown.Enabled)

	allEqual := NewOpenAILegacyUpstreamRateOrder([]*domain.Account{
		testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.3, now.Add(-time.Minute), 30*time.Minute),
		testutil.UpstreamCostTestAccount(2, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.3, now.Add(-time.Minute), 30*time.Minute),
	}, now, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())
	require.False(t, allEqual.Enabled)

	distinct := NewOpenAILegacyUpstreamRateOrder([]*domain.Account{
		testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute),
		testutil.UpstreamCostTestAccount(2, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.8, now.Add(-time.Minute), 30*time.Minute),
		{ID: 3, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey},
	}, now, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())
	require.True(t, distinct.Enabled)
	require.Negative(t, distinct.Compare(&domain.Account{ID: 1}, &domain.Account{ID: 2}))
	require.Negative(t, distinct.Compare(&domain.Account{ID: 2}, &domain.Account{ID: 3}))
}

func TestOpenAISchedulingRatePlacesOAuthAtConfiguredReference(t *testing.T) {
	now := time.Now()
	cheap := testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.02, now.Add(-time.Minute), 30*time.Minute)
	oauth := testutil.UpstreamCostTestOAuthAccount(2)
	expensive := testutil.UpstreamCostTestAccount(3, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.12, now.Add(-time.Minute), 30*time.Minute)

	order := NewOpenAILegacyUpstreamRateOrder([]*domain.Account{cheap, oauth, expensive}, now, gatewayprotocol.OpenAISchedulingRatePolicy{OauthMultiplier: 0.05})
	require.True(t, order.Enabled)
	require.Negative(t, order.Compare(cheap, oauth))
	require.Negative(t, order.Compare(oauth, expensive))

	factors := OpenAIUpstreamCostFactors([]*domain.Account{cheap, oauth, expensive}, now, gatewayprotocol.OpenAISchedulingRatePolicy{OauthMultiplier: 0.05})
	require.Greater(t, factors[cheap.ID], factors[oauth.ID])
	require.Greater(t, factors[oauth.ID], factors[expensive.ID])
}

func TestOpenAIFreshUpstreamBillingRateUsesFreshCachedSuccessOnly(t *testing.T) {
	now := time.Date(2026, 7, 13, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		account *domain.Account
		wantOK  bool
	}{
		{name: "fresh", account: testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.3, now.Add(-time.Minute), 30*time.Minute), wantOK: true},
		{name: "zero rate", account: testutil.UpstreamCostTestAccount(2, gatewayprotocol.UpstreamBillingProbeStatusOK, 0, now.Add(-time.Minute), 30*time.Minute), wantOK: true},
		{name: "transient failure with fresh cache", account: testutil.UpstreamCostTestAccount(3, gatewayprotocol.UpstreamBillingProbeStatusFailed, 0.3, now.Add(-time.Minute), 30*time.Minute), wantOK: true},
		{name: "stale", account: testutil.UpstreamCostTestAccount(4, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.3, now.Add(-61*time.Minute), 30*time.Minute)},
		{name: "future", account: testutil.UpstreamCostTestAccount(5, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.3, now.Add(time.Minute), 30*time.Minute)},
		{name: "unsupported", account: testutil.UpstreamCostTestAccount(6, gatewayprotocol.UpstreamBillingProbeStatusUnsupported, 0.3, now.Add(-time.Minute), 30*time.Minute)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := gatewayprotocol.OpenAIFreshUpstreamBillingRate(tt.account, now)
			require.Equal(t, tt.wantOK, ok)
		})
	}
}

func TestBuildOpenAISelectionOrderIncludesOverflowOnlyForCostScheduling(t *testing.T) {
	scheduler := &DefaultOpenAIAccountScheduler{}
	candidates := []gatewayprotocol.OpenAIAccountCandidateScore{
		{Account: &domain.Account{ID: 1}, LoadInfo: &domain.AccountLoadInfo{}, Score: 3},
		{Account: &domain.Account{ID: 2}, LoadInfo: &domain.AccountLoadInfo{}, Score: 2},
		{Account: &domain.Account{ID: 3}, LoadInfo: &domain.AccountLoadInfo{}, Score: 1},
	}

	legacy := scheduler.buildOpenAISelectionOrder(domain.OpenAIAccountScheduleRequest{}, OpenAIAccountLoadPlan{
		Candidates: candidates,
		TopK:       1,
	})
	require.Len(t, legacy, 1)

	costAware := scheduler.buildOpenAISelectionOrder(domain.OpenAIAccountScheduleRequest{}, OpenAIAccountLoadPlan{
		Candidates:              candidates,
		TopK:                    1,
		IncludeOverflowFallback: true,
	})
	require.Equal(t, []int64{1, 2, 3}, []int64{
		costAware[0].Account.ID,
		costAware[1].Account.ID,
		costAware[2].Account.ID,
	})
}

func TestBuildOpenAIAccountSchedulerScoreSnapshotUpstreamCostIsExactNoOpWithoutSignal(t *testing.T) {
	accounts := []*domain.Account{
		{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey},
		{ID: 2, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey},
	}
	loadMap := map[int64]*domain.AccountLoadInfo{
		1: {AccountID: 1, LoadRate: 20},
		2: {AccountID: 2, LoadRate: 80},
	}
	weights := gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView{Priority: 1, Load: 1, Queue: 0.7, ErrorRate: 0.8, TTFT: 0.5}
	baseline := gatewayprotocol.InternalBuildOpenAIAccountSchedulerScoreSnapshot(accounts, loadMap, weights, false, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())
	weights.UpstreamCost = 1.5
	withCost := gatewayprotocol.InternalBuildOpenAIAccountSchedulerScoreSnapshot(accounts, loadMap, weights, false, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())

	require.Equal(t, baseline, withCost)
}

func TestBuildOpenAIAccountSchedulerScoreSnapshotUsesUpstreamCostSignal(t *testing.T) {
	now := time.Now()
	accounts := []*domain.Account{
		testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute),
		testutil.UpstreamCostTestAccount(2, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.8, now.Add(-time.Minute), 30*time.Minute),
	}
	weights := gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView{UpstreamCost: 1.5}
	scores := gatewayprotocol.InternalBuildOpenAIAccountSchedulerScoreSnapshot(accounts, nil, weights, false, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())

	require.Greater(t, scores[1].BaseScore, scores[2].BaseScore)
}
