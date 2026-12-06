//go:build unit

package gateway

import (
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestBuildUsageBillingCommand_AccountQuotaUsesAccountBillingCost(t *testing.T) {
	t.Parallel()

	groupID := int64(7)
	accountStatsCost := 4.0
	params := &appbilling.PostUsageBillingParams{
		Cost:                  &appbilling.CostBreakdown{TotalCost: 2, ActualCost: 6},
		AccountStatsCost:      &accountStatsCost,
		User:                  &domain.User{ID: 1},
		APIKey:                &domain.APIKey{ID: 2, GroupID: &groupID},
		Account:               &domain.Account{ID: 3, Type: domain.AccountTypeAPIKey, Extra: map[string]any{"quota_limit": 100.0}},
		AccountRateMultiplier: 1.25,
	}

	cmd := BuildUsageBillingCommand("req-account-cost", nil, params)
	require.NotNil(t, cmd)
	require.InDelta(t, 5.0, cmd.AccountQuotaCost, 1e-12)
}

func TestBuildUsageBillingCommand_AccountQuotaFallsBackToRawCost(t *testing.T) {
	t.Parallel()

	groupID := int64(7)
	params := &appbilling.PostUsageBillingParams{
		Cost:                  &appbilling.CostBreakdown{TotalCost: 2, ActualCost: 6},
		User:                  &domain.User{ID: 1},
		APIKey:                &domain.APIKey{ID: 2, GroupID: &groupID},
		Account:               &domain.Account{ID: 3, Type: domain.AccountTypeAPIKey, Extra: map[string]any{"quota_limit": 100.0}},
		AccountRateMultiplier: 1.25,
	}

	cmd := BuildUsageBillingCommand("req-raw-cost", nil, params)
	require.NotNil(t, cmd)
	require.InDelta(t, 2.5, cmd.AccountQuotaCost, 1e-12)
}

func TestBuildUsageBillingCommand_AccountQuotaCanApplyWhenUserCostIsZero(t *testing.T) {
	t.Parallel()

	groupID := int64(7)
	accountStatsCost := 4.0
	params := &appbilling.PostUsageBillingParams{
		Cost:                  &appbilling.CostBreakdown{},
		AccountStatsCost:      &accountStatsCost,
		User:                  &domain.User{ID: 1},
		APIKey:                &domain.APIKey{ID: 2, GroupID: &groupID},
		Account:               &domain.Account{ID: 3, Type: domain.AccountTypeAPIKey, Extra: map[string]any{"quota_daily_limit": 100.0}},
		AccountRateMultiplier: 1.25,
	}

	cmd := BuildUsageBillingCommand("req-free-user", nil, params)
	require.NotNil(t, cmd)
	require.Zero(t, cmd.BalanceCost)
	require.InDelta(t, 5.0, cmd.AccountQuotaCost, 1e-12)
}
