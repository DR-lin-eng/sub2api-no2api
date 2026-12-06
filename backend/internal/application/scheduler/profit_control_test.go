package scheduler

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func profitControlTestContext(group *domain.Group, pricingAt time.Time) context.Context {
	ctx := context.WithValue(context.Background(), ctxkey.Group, group)
	ctx = context.WithValue(ctx, domain.TokenRequestPricingAtCtxKey{}, pricingAt)
	return context.WithValue(ctx, domain.TokenRequestBillingGroupCtxKey{}, group)
}

func TestProfitControlThresholdHelpers(t *testing.T) {
	for _, invalid := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -0.1} {
		require.Zero(t, ClampProfitControlThreshold(invalid))
	}
	require.Equal(t, 0.7, ClampProfitControlThreshold(0.7))
	require.False(t, ProfitControlOverThreshold(0.7, 0.7))
	require.False(t, ProfitControlOverThreshold(0.7+1e-12, 0.7))
	require.True(t, ProfitControlOverThreshold(0.7001, 0.7))
	require.False(t, ProfitControlOverThreshold(0, 0))
	require.True(t, ProfitControlOverThreshold(0.0001, 0))
}

func TestResolveProfitControlGateUsesFrozenPeakAndUserRate(t *testing.T) {
	group := testutil.NewProfitControlTestGroup(41, domain.PlatformOpenAI)
	group.SubscriptionType = domain.SubscriptionTypeSubscription
	group.PeakRateEnabled = true
	group.PeakStart = "09:00"
	group.PeakEnd = "10:00"
	group.PeakRateMultiplier = 1.5
	group.ProfitMinMargin = 0.2
	group.ProfitSafetyBuffer = 0.1
	pricingAt := time.Date(2026, time.August, 2, 9, 30, 0, 0, timezone.Location())
	ctx := context.WithValue(profitControlTestContext(group, pricingAt), ctxkey.UserID, int64(7))

	resolverCalls := 0
	gate := ResolveProfitControlGate(ctx, &group.ID, nil, func(_ context.Context, userID, groupID int64, base float64) float64 {
		resolverCalls++
		require.Equal(t, int64(7), userID)
		require.Equal(t, group.ID, groupID)
		require.Equal(t, group.RateMultiplier, base)
		return 1.6
	})

	require.NotNil(t, gate)
	require.Equal(t, pricingAt, gate.pricingAt)
	require.Equal(t, group.ID, gate.groupID)
	require.Equal(t, domain.PlatformOpenAI, gate.platform)
	require.InDelta(t, 1.6*1.5*(1-0.2-0.1), gate.threshold, 1e-12)
	require.Equal(t, 1, resolverCalls)

	group.ProfitControlEnabled = false
	require.Nil(t, ResolveProfitControlGate(ctx, &group.ID, nil, nil))
	group.ProfitControlEnabled = true
	group.Platform = domain.PlatformComposite
	require.Nil(t, ResolveProfitControlGate(ctx, &group.ID, nil, nil))
	require.Nil(t, ResolveProfitControlGate(context.Background(), &group.ID, nil, nil), "metadata requests have no frozen token pricing instant")
}

func TestProfitControlVetoFiltersInvalidAndExpensiveAccounts(t *testing.T) {
	ctx := context.WithValue(context.Background(), ProfitControlGateCtxKey{}, &ProfitControlGate{threshold: 0.7})

	cheapRate := 0.6
	vetoed, reason := ProfitControlVetoReason(ctx, &domain.Account{RateMultiplier: &cheapRate})
	require.False(t, vetoed)
	require.Empty(t, reason)

	expensiveRate := 0.8
	vetoed, reason = ProfitControlVetoReason(ctx, &domain.Account{RateMultiplier: &expensiveRate})
	require.True(t, vetoed)
	require.Equal(t, ProfitControlFilterReasonThreshold, reason)

	for _, invalid := range []*float64{nil, testutil.Float64Pointer(-1), testutil.Float64Pointer(math.NaN()), testutil.Float64Pointer(math.Inf(1))} {
		vetoed, reason = ProfitControlVetoReason(ctx, &domain.Account{RateMultiplier: invalid})
		require.True(t, vetoed)
		require.Equal(t, profitControlFilterReasonInvalidRate, reason)
	}
}

type profitControlSnapshotCache struct {
	ports.SchedulerCache
	account *domain.Account
}

func (c *profitControlSnapshotCache) GetAccount(context.Context, int64) (*domain.Account, error) {
	return c.account, nil
}

func TestProfitControlLatestSnapshotVetoAndSelectionGateReplay(t *testing.T) {
	selectedRate := 0.2
	selected := &domain.Account{ID: 51, RateMultiplier: &selectedRate, UpdatedAt: time.Unix(1, 0)}
	latestRate := 0.8
	latest := &domain.Account{ID: 51, RateMultiplier: &latestRate, UpdatedAt: time.Unix(2, 0)}
	gateCtx := context.WithValue(context.Background(), ProfitControlGateCtxKey{}, &ProfitControlGate{groupID: 1, threshold: 0.5})
	snapshot := NewSchedulerSnapshotService(&profitControlSnapshotCache{account: latest}, nil, nil, nil, nil)

	refreshed, vetoed, reason := ProfitControlVetoLatest(gateCtx, selected, snapshot)
	require.Same(t, latest, refreshed)
	require.True(t, vetoed)
	require.Equal(t, ProfitControlFilterReasonThreshold, reason)
	require.InDelta(t, 0.2, *selected.RateMultiplier, 1e-12)

	selection := AttachSelectionProfitGate(gateCtx, &AccountSelectionResult{})
	replayed := ContextWithSelectionProfitGate(context.Background(), selection)
	vetoed, reason = ProfitControlVetoReason(replayed, latest)
	require.True(t, vetoed)
	require.Equal(t, ProfitControlFilterReasonThreshold, reason)
}
