//go:build unit || benchmark || schedulerfixture

package media

import (
	"sync"

	billing "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	settings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func newOpenAIGatewayForComposition(in OpenAIGatewayCompositionFixture) *gatewaycore.OpenAIGatewayService {
	svc := gatewaycore.NewOpenAIGatewayService(in.accountRepo, in.usageLogRepo, in.usageBillingRepo, in.userRepo, in.userSubRepo, in.userGroupRateRepo, in.cache, in.cfg, in.schedulerSnapshot, in.concurrencyService, in.billingService, in.rateLimitService, in.billingCacheService, in.httpUpstream, in.deferredService, in.openAITokenProvider, in.grokTokenProvider, in.resolver, in.channelService, in.balanceNotifyService, in.settingService, in.userPlatformQuotaRepo)
	if settings, ok := in.settingService.(*settings.SettingService); ok && settings != nil {
		gatewayCompositionSettings.Store(svc, settings)
	}
	if billing, ok := in.billingService.(*billing.BillingService); ok && billing != nil {
		gatewayCompositionBilling.Store(svc, billing)
	}
	return svc
}

var gatewayCompositionSettings sync.Map

var gatewayCompositionBilling sync.Map

type OpenAIGatewayCompositionFixture struct {
	accountRepo           ports.AccountRepository
	usageLogRepo          ports.UsageLogRepository
	usageBillingRepo      ports.UsageBillingRepository
	userRepo              ports.UserRepository
	userSubRepo           ports.UserSubscriptionRepository
	userGroupRateRepo     ports.UserGroupRateRepository
	cache                 ports.GatewayCache
	cfg                   *config.Config
	schedulerSnapshot     gatewaycore.GatewaySchedulerSnapshotReader
	concurrencyService    gatewaycore.GatewayConcurrency
	billingService        gatewaycore.GatewayBillingEngine
	rateLimitService      gatewaycore.GatewayRateLimitPolicy
	billingCacheService   ports.GatewayBillingCache
	httpUpstream          ports.HTTPUpstream
	deferredService       gatewaycore.GatewayLastUsedScheduler
	openAITokenProvider   gatewaycore.GatewayOpenAITokenProvider
	grokTokenProvider     gatewaycore.GatewayGrokTokenProvider
	resolver              gatewaycore.GatewayModelPricingResolver
	channelService        gatewaycore.GatewayChannelReader
	balanceNotifyService  gatewaycore.GatewayBalanceNotifier
	settingService        gatewaycore.GatewaySettingsReader
	userPlatformQuotaRepo ports.UserPlatformQuotaRepository
}
