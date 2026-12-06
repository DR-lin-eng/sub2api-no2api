package tokenrefresh

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/google/wire"
)

type TokenRefreshRegistrations func() []TokenRefreshRegistration

var ProviderSet = wire.NewSet(ProvideTokenRefreshWorker)

func ProvideTokenRefreshWorker(accountRepo ports.AccountRepository, cacheInvalidator ports.TokenCacheInvalidator, schedulerCache ports.SchedulerCache, cfg *config.Config, tempUnschedCache ports.TempUnschedCache, privacyClientFactory ports.PrivacyClientFactory, proxyRepo ports.ProxyRepository, refreshAPI TokenRefreshCoordinator, runtimeBlocker scheduler.AccountRuntimeBlocker, settingService TokenRefreshSettingsReader, providers TokenRefreshRegistrations) *TokenRefreshService {
	svc := NewTokenRefreshServiceCore(accountRepo, cacheInvalidator, schedulerCache, cfg, tempUnschedCache, providers)
	svc.SetPrivacyDeps(privacyClientFactory, proxyRepo)
	svc.SetRefreshAPI(refreshAPI)
	svc.SetRefreshPolicy(DefaultBackgroundRefreshPolicy())
	svc.SetAccountRuntimeBlocker(runtimeBlocker)
	svc.SetSettingService(settingService)
	svc.Start()
	return svc
}
