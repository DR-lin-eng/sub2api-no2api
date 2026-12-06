package service

import (
	"context"
	"testing"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyGroupRoutingSkipsProtectedGroupAndTracksSelectedBillingGroup(t *testing.T) {
	first := testutil.ActiveRoutingGroup(1)
	first.RateMultiplier = 2
	second := testutil.ActiveRoutingGroup(2)
	ceiling := 1.5
	apiKey := testutil.RoutingAPIKey(first, second, &ceiling)

	ctx := domain.WithAPIKeyGroupRouting(context.Background(), apiKey)
	ctx = context.WithValue(ctx, ctxkey.Group, apiKey.Group)
	ctx, _ = appscheduler.WithGatewayTokenRequestPricing(ctx)

	require.Equal(t, int64(2), *apiKey.GroupID)
	require.Same(t, second, appscheduler.TokenRequestBillingGroupFromContext(ctx))
	candidates, routed := domain.ApiKeyGroupRoutingCandidates(ctx, apiKey.GroupID)
	require.True(t, routed)
	require.Equal(t, []int64{2}, testutil.BindingGroupIDs(candidates))
}
