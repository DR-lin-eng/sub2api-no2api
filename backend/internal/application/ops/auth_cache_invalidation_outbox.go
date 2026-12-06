package ops

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *OpsService) GetAuthCacheInvalidationHealth(ctx context.Context) domain.OpsAuthCacheInvalidationHealth {
	if s == nil {
		return domain.OpsAuthCacheInvalidationHealth{}
	}
	health := domain.OpsAuthCacheInvalidationHealth{}
	if s.authCacheInvalidationWorker != nil {
		health.Outbox = s.authCacheInvalidationWorker.Health(ctx)
	}
	if s.apiKeyService != nil {
		health.Subscriber = s.apiKeyService.AuthCacheInvalidationSubscriberHealth()
		health.Lookup = s.apiKeyService.AuthLookupMetrics()
		health.InvalidAbuse = s.apiKeyService.InvalidAuthAbuseHealth()
	}
	return health
}
