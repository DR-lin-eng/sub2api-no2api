//go:build unit

package gateway

import (
	"testing"
	"time"

	routing "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

// newTestChannelServiceForStats creates a ChannelService with a single channel
// mapped to the given groupID, suitable for resolveAccountStatsCost tests.
func newTestChannelServiceForStats(t *testing.T, channel *domain.Channel, groupID int64, platform string) *routing.ChannelService {
	t.Helper()
	cache := testutil.NewChannelFixture()
	cache.ChannelByGroupID[groupID] = channel
	cache.GroupPlatform[groupID] = platform
	var cs *routing.ChannelService
	cache.LoadedAt = time.Now()
	cs = newTestChannelServiceFromFixture(cache)
	return cs
}

// newTestBillingServiceWithPrices creates a BillingService with pre-populated
// fallback prices for testing. No config or pricing service is needed.
// The key must match what getFallbackPricing resolves to for a given model name.
// E.g., model "claude-sonnet-4" resolves to key "claude-sonnet-4".
func newTestBillingServiceWithPrices(prices map[string]*domain.ModelPricing) *appbilling.BillingService {
	return appbilling.NewBillingServiceWithFallbackPrices(nil, prices)
}
