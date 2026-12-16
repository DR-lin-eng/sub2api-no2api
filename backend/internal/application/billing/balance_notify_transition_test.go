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
