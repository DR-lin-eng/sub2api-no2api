package service

import (
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestBuildUsageBillingCommandDefersFingerprintUntilPlatformQuotaIsKnown(t *testing.T) {
	const actualCost = 0.000078125
	groupID := int64(7)
	params := &appbilling.PostUsageBillingParams{
		Cost:    &CostBreakdown{TotalCost: actualCost, ActualCost: actualCost},
		User:    &User{ID: 1},
		APIKey:  &APIKey{ID: 2, GroupID: &groupID},
		Account: &Account{ID: 3},
	}

	cmd := gatewaycore.BuildUsageBillingCommand("req-platform-quota-upgrade", nil, params)
	require.NotNil(t, cmd)
	require.Empty(t, cmd.RequestFingerprint)
	require.Equal(t, actualCost, cmd.BalanceCost)

	cmd.QuotaPlatform = "openai"
	cmd.UserPlatformQuotaCost = actualCost
	wantFingerprint := domain.BuildUsageBillingFingerprint(cmd)
	cmd.Normalize()

	require.Equal(t, wantFingerprint, cmd.RequestFingerprint)
	require.Equal(t, domain.QuantizeUsageBillingAmount(actualCost), cmd.BalanceCost)
	require.Equal(t, domain.QuantizeUsageBillingAmount(actualCost), cmd.UserPlatformQuotaCost)
}
