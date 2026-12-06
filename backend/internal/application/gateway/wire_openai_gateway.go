package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/background"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

func ProvideOpenAIGatewayService(
	accountRepo ports.AccountRepository,
	proxyRepo ports.ProxyRepository,
	lockCache leaderlock.LeaderLockCache,
	usageLogRepo ports.UsageLogRepository,
	usageBillingRepo ports.UsageBillingRepository,
	userRepo ports.UserRepository,
	userSubRepo ports.UserSubscriptionRepository,
	userGroupRateRepo ports.UserGroupRateRepository,
	cache ports.GatewayCache,
	rpmCache RPMCache,
	cfg *config.Config,
	schedulerSnapshot GatewaySchedulerSnapshotReader,
	concurrencyService GatewayConcurrency,
	billingService GatewayBillingEngine,
	rateLimitService GatewayRateLimitPolicy,
	billingCacheService ports.GatewayBillingCache,
	httpUpstream ports.HTTPUpstream,
	deferredService *background.DeferredService,
	openAITokenProvider GatewayOpenAITokenProvider,
	grokTokenProvider GatewayGrokTokenProvider,
	resolver GatewayModelPricingResolver,
	channelService GatewayChannelReader,
	balanceNotifyService GatewayBalanceNotifier,
	settingService GatewaySettingsReader,
	userPlatformQuotaRepo ports.UserPlatformQuotaRepository,
	customModelCapabilities ports.CustomModelCapabilityResolver,
	tlsFPProfileService GatewayTLSProfileResolver,
) *OpenAIGatewayService {
	schedulerSnapshot = nilcontract.Normalize[GatewaySchedulerSnapshotReader](schedulerSnapshot)
	concurrencyService = nilcontract.Normalize[GatewayConcurrency](concurrencyService)
	billingService = nilcontract.Normalize[GatewayBillingEngine](billingService)
	rateLimitService = nilcontract.Normalize[GatewayRateLimitPolicy](rateLimitService)
	billingCacheService = nilcontract.Normalize[ports.GatewayBillingCache](billingCacheService)
	settingService = nilcontract.Normalize[GatewaySettingsReader](settingService)
	tlsFPProfileService = nilcontract.Normalize[GatewayTLSProfileResolver](tlsFPProfileService)
	channelService = nilcontract.Normalize[GatewayChannelReader](channelService)
	resolver = nilcontract.Normalize[GatewayModelPricingResolver](resolver)
	balanceNotifyService = nilcontract.Normalize[GatewayBalanceNotifier](balanceNotifyService)
	openAITokenProvider = nilcontract.Normalize[GatewayOpenAITokenProvider](openAITokenProvider)
	grokTokenProvider = nilcontract.Normalize[GatewayGrokTokenProvider](grokTokenProvider)

	svc := NewOpenAIGatewayService(
		accountRepo,
		usageLogRepo,
		usageBillingRepo,
		userRepo,
		userSubRepo,
		userGroupRateRepo,
		cache,
		cfg,
		schedulerSnapshot,
		concurrencyService,
		billingService,
		rateLimitService,
		billingCacheService,
		httpUpstream,
		deferredService,
		openAITokenProvider,
		grokTokenProvider,
		resolver,
		channelService,
		balanceNotifyService,
		settingService,
		userPlatformQuotaRepo,
	)
	svc.SetRuntimeDependencies(customModelCapabilities, proxyRepo, lockCache)
	svc.SetTLSFingerprintProfileService(tlsFPProfileService)
	if tlsFPProfileService != nil {
		tlsFPProfileService.SetCodexSimulationSettingService(settingService)
	}
	if counter, ok := rpmCache.(distillationCounter); ok {
		svc.SetDistillationCounter(counter)
	}
	svc.StartCodexTurnStateAutoProbe(context.Background())
	svc.StartLiveBillingRecovery(context.Background())
	svc.StartVideoBalanceHoldSweeper(context.Background())
	return svc
}
