package identity

import (
	"context"

	"github.com/google/wire"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// ProvideAPIKeyAuthCacheInvalidator 提供 API Key 认证缓存失效能力
func ProvideAPIKeyAuthCacheInvalidator(apiKeyService *APIKeyService) ports.APIKeyAuthCacheInvalidator {
	// Start Pub/Sub subscriber for L1 cache invalidation across instances
	apiKeyService.StartAuthCacheInvalidationSubscriber(context.Background())
	return apiKeyService
}

// ProvideAPIKeyService wires APIKeyService and connects rate-limit cache invalidation.
func ProvideAPIKeyService(
	apiKeyRepo ports.APIKeyRepository,
	userRepo ports.UserRepository,
	groupRepo ports.GroupRepository,
	userSubRepo ports.UserSubscriptionRepository,
	userGroupRateRepo ports.UserGroupRateRepository,
	cache ports.APIKeyCache,
	cfg *config.Config,
	billingCacheService APIKeyBillingRuntime,
	concurrencyService APIKeyConcurrencyReader,
	deferredService ports.APIKeyLastUsedScheduler,
	invalidAuthEdge ports.InvalidAuthEdgeBlocker,
) *APIKeyService {
	svc := NewAPIKeyService(apiKeyRepo, userRepo, groupRepo, userSubRepo, userGroupRateRepo, cache, cfg)
	svc.SetRateLimitCacheInvalidator(billingCacheService)
	svc.SetPendingUsageReader(billingCacheService)
	svc.SetConcurrencyService(concurrencyService)
	svc.SetLastUsedScheduler(deferredService)
	svc.SetInvalidAuthEdgeBlocker(invalidAuthEdge)
	return svc
}

var ProviderSet = wire.NewSet(
	ProvideMCPAwareAuthService,
	NewMCPOAuthService,
	NewOAuth2ProviderService,
	NewPasskeyService,
	NewUserService,
	ProvideAPIKeyService,
	ProvideAPIKeyAuthCacheInvalidator,
	ProvideAuthCacheInvalidationWorker,
	NewPromoService,
	NewHumanVerificationServiceWithAliyun,
	NewTotpService,
)
