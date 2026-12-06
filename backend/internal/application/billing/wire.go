package billing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(
	ProvideUserPlatformQuotaUsageFlusher,
	NewUsageService,
	ProvidePricingService,
	ProvideBillingService,
	ProvideBillingCacheService,
	NewUsageRecordWorkerPool,
	ProvideUsageCleanupService,
	NewModelPricingResolver,
	ProvideBalanceNotifyService,
)

// ProvidePricingService creates and initializes PricingService
func ProvidePricingService(cfg *config.Config, remoteClient PricingRemoteClient) (*PricingService, error) {
	svc := NewPricingService(cfg, remoteClient)
	if err := svc.Initialize(); err != nil {
		// Pricing service initialization failure should not block startup, use fallback prices
		println("[Service] Warning: Pricing service initialization failed:", err.Error())
	}
	return svc, nil
}

// ProvideUsageCleanupService 创建并启动使用记录清理任务服务
func ProvideUsageCleanupService(repo ports.UsageCleanupRepository, timingWheel UsageCleanupTicker, dashboardAgg UsageCleanupDashboard, cfg *config.Config) *UsageCleanupService {
	svc := NewUsageCleanupService(repo, timingWheel, dashboardAgg, cfg)
	svc.Start()
	return svc
}

// ProvideBillingCacheService wires BillingCacheService with its RPM dependencies.
func ProvideBillingCacheService(
	cache ports.BillingCache,
	userRepo ports.UserRepository,
	subRepo ports.UserSubscriptionRepository,
	apiKeyRepo BillingAPIKeyRateLimitLoader,
	rpmCache ports.UserRPMCache,
	rateRepo ports.UserGroupRateRepository,
	cfg *config.Config,
	userPlatformQuotaRepo ports.UserPlatformQuotaRepository,
) *BillingCacheService {
	return NewBillingCacheService(cache, userRepo, subRepo, apiKeyRepo, rpmCache, rateRepo, cfg, userPlatformQuotaRepo)
}

// ProvideBalanceNotifyService creates BalanceNotifyService
func ProvideBalanceNotifyService(emailService BalanceEmailSender, settingRepo ports.SettingRepository, accountRepo ports.AccountRepository, notificationEmailService ports.NotificationEmailSender) *BalanceNotifyService {
	svc := NewBalanceNotifyService(emailService, settingRepo, accountRepo)
	svc.SetNotificationEmailService(notificationEmailService)
	return svc
}

// ProvideBillingService wires the gateway setting that selects RMB list prices
// for Chinese provider models.
func ProvideBillingService(cfg *config.Config, pricingService *PricingService, settingService CNYPricingToggle) *BillingService {
	svc := NewBillingService(cfg, pricingService)
	if settingService != nil {
		svc.SetCNYPricingSource(settingService.IsCNModelCNYPricingEnabled)
	}
	return svc
}

// ProvideUserPlatformQuotaUsageFlusher 创建并启动 UserPlatformQuotaUsageFlusher。
func ProvideUserPlatformQuotaUsageFlusher(cfg *config.Config, cache ports.BillingCache, quotaRepo ports.UserPlatformQuotaRepository, tw QuotaFlushScheduler) *UserPlatformQuotaUsageFlusher {
	svc := NewUserPlatformQuotaUsageFlusher(cfg, cache, quotaRepo, tw)
	svc.Start()
	return svc
}
