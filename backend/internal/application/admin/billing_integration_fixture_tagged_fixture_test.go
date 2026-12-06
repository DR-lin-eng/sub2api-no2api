//go:build unit || benchmark || schedulerfixture

package admin

import (
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func newBillingCacheIntegrationFixture(t testing.TB, cache ports.BillingCache, cfg *config.Config, loader appbilling.BillingAPIKeyRateLimitLoader) *appbilling.BillingCacheService {
	t.Helper()
	if cfg == nil {
		cfg = &config.Config{}
	}
	svc := appbilling.NewBillingCacheService(cache, nil, nil, loader, nil, nil, cfg, nil)
	t.Cleanup(svc.Stop)
	return svc
}
