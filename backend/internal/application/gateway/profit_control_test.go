package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type profitControlGatewayCache struct {
	bindings map[string]int64
	missErr  error
}

func (c *profitControlGatewayCache) GetSessionAccountID(_ context.Context, _ int64, sessionHash string) (int64, error) {
	if accountID, ok := c.bindings[sessionHash]; ok {
		return accountID, nil
	}
	return 0, c.missErr
}

func (c *profitControlGatewayCache) SetSessionAccountID(_ context.Context, _ int64, sessionHash string, accountID int64, _ time.Duration) error {
	if c.bindings == nil {
		c.bindings = make(map[string]int64)
	}
	c.bindings[sessionHash] = accountID
	return nil
}

func (*profitControlGatewayCache) RefreshSessionTTL(context.Context, int64, string, time.Duration) error {
	return nil
}

func (c *profitControlGatewayCache) DeleteSessionAccountID(_ context.Context, _ int64, sessionHash string) error {
	delete(c.bindings, sessionHash)
	return nil
}

func TestGatewayProfitControlDelaysStickyBindingUntilAdmission(t *testing.T) {
	groupID := int64(61)
	gateCtx := profitControlContextWithThreshold(context.Background(), groupID, 0.5)

	cache := &profitControlGatewayCache{bindings: map[string]int64{"sticky": 1}}
	svc := &GatewayService{cache: cache}
	require.NoError(t, svc.bindGatewayStickySessionDuringSelection(gateCtx, &groupID, "sticky", 2))
	require.Equal(t, int64(1), cache.bindings["sticky"])
	require.NoError(t, svc.BindStickySessionAfterProfitAdmission(gateCtx, &groupID, "sticky", 2))
	require.Equal(t, int64(1), cache.bindings["sticky"], "a fallback must not replace an existing sticky owner")

	missCache := &profitControlGatewayCache{bindings: map[string]int64{}, missErr: ErrStickySessionNotFound}
	missService := &GatewayService{cache: missCache}
	require.NoError(t, missService.BindStickySessionAfterProfitAdmission(gateCtx, &groupID, "fresh", 2))
	require.Equal(t, int64(2), missCache.bindings["fresh"])

	plainCache := &profitControlGatewayCache{bindings: map[string]int64{}}
	plainService := &GatewayService{cache: plainCache}
	require.NoError(t, plainService.bindGatewayStickySessionDuringSelection(context.Background(), &groupID, "plain", 3))
	require.Equal(t, int64(3), plainCache.bindings["plain"])
}

func profitControlContextWithThreshold(ctx context.Context, groupID int64, threshold float64) context.Context {
	group := testutil.NewProfitControlTestGroup(groupID, domain.PlatformOpenAI)
	group.RateMultiplier = threshold
	ctx, _ = scheduler.WithGatewayTokenRequestPricing(ctx)
	gate := scheduler.ResolveProfitControlGate(ctx, &groupID, func(context.Context, int64) (*domain.Group, error) { return group, nil }, nil)
	return scheduler.InstallProfitControlGate(ctx, &groupID, gate)
}
