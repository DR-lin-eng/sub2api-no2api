//go:build unit

package billing

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestResolveBalanceTransitionUsesCommittedQuantizedDeduction(t *testing.T) {
	p := &PostUsageBillingParams{Cost: &CostBreakdown{ActualCost: 0.000000014}, User: &domain.User{Balance: 7}}
	newBalance := 0.99999999
	oldBalance, committedNewBalance := resolveBalanceTransition(p, &domain.UsageBillingApplyResult{NewBalance: &newBalance})
	require.Equal(t, 1.0, oldBalance)
	require.Equal(t, newBalance, committedNewBalance)
}

func TestCommittedThresholdCrossingAfterRecharge(t *testing.T) {
	params := &PostUsageBillingParams{Cost: &CostBreakdown{}, User: &domain.User{Balance: 12}}
	for _, tc := range []struct {
		before, cost, after float64
		crosses             bool
	}{
		{12, 2, 10, false},
		{10, 0.000078125, 9.99992187, true},
		{9.99992187, 1, 8.99992187, false},
		{12.99992187, 3, 9.99992187, true},
	} {
		params.Cost.ActualCost = tc.cost
		oldBalance, newBalance := resolveBalanceTransition(params, &domain.UsageBillingApplyResult{NewBalance: &tc.after})
		require.Equal(t, tc.before, oldBalance)
		require.Equal(t, tc.after, newBalance)
		require.Equal(t, tc.crosses, crossedDownward(oldBalance, newBalance, 10))
	}
	params.Cost.ActualCost = 3
	oldBalance, newBalance := resolveBalanceTransition(params, nil)
	require.Equal(t, 12.0, oldBalance)
	require.Equal(t, 9.0, newBalance)
}
