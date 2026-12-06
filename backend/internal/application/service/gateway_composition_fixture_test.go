package service

import (
	"sync"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

var gatewayCompositionSettings sync.Map
var gatewayCompositionBilling sync.Map

type GatewayCompositionFixture struct {
	accountRepo           ports.AccountRepository
	groupRepo             ports.GroupRepository
	usageLogRepo          ports.UsageLogRepository
	usageBillingRepo      ports.UsageBillingRepository
	userRepo              ports.UserRepository
	userSubRepo           ports.UserSubscriptionRepository
	userGroupRateRepo     ports.UserGroupRateRepository
	cache                 ports.GatewayCache
	cfg                   *config.Config
	schedulerSnapshot     GatewaySchedulerSnapshotReader
	concurrencyService    GatewayConcurrency
	billingService        GatewayBillingEngine
	rateLimitService      GatewayRateLimitPolicy
	billingCacheService   ports.GatewayBillingCache
	identityService       GatewayAccountIdentity
	httpUpstream          ports.HTTPUpstream
	deferredService       GatewayLastUsedScheduler
	claudeTokenProvider   GatewayClaudeTokenProvider
	sessionLimitCache     ports.SessionLimitCache
	rpmCache              RPMCache
	digestStore           GatewayDigestSessions
	settingService        GatewaySettingsReader
	tlsFPProfileService   GatewayTLSProfileResolver
	channelService        GatewayChannelReader
	resolver              GatewayModelPricingResolver
	compositeResolver     GatewayCompositeRouteResolver
	balanceNotifyService  GatewayBalanceNotifier
	userPlatformQuotaRepo ports.UserPlatformQuotaRepository
}

func newGatewayForComposition(in GatewayCompositionFixture) *GatewayService {
	svc := gatewaycore.NewGatewayService(in.accountRepo, in.groupRepo, in.usageLogRepo, in.usageBillingRepo, in.userRepo, in.userSubRepo, in.userGroupRateRepo, in.cache, in.cfg, in.schedulerSnapshot, in.concurrencyService, in.billingService, in.rateLimitService, in.billingCacheService, in.identityService, in.httpUpstream, in.deferredService, in.claudeTokenProvider, in.sessionLimitCache, in.rpmCache, in.digestStore, in.settingService, in.tlsFPProfileService, in.channelService, in.resolver, in.compositeResolver, in.balanceNotifyService, in.userPlatformQuotaRepo)
	return svc
}

type OpenAIGatewayCompositionFixture struct {
	accountRepo           ports.AccountRepository
	usageLogRepo          ports.UsageLogRepository
	usageBillingRepo      ports.UsageBillingRepository
	userRepo              ports.UserRepository
	userSubRepo           ports.UserSubscriptionRepository
	userGroupRateRepo     ports.UserGroupRateRepository
	cache                 ports.GatewayCache
	cfg                   *config.Config
	schedulerSnapshot     GatewaySchedulerSnapshotReader
	concurrencyService    GatewayConcurrency
	billingService        GatewayBillingEngine
	rateLimitService      GatewayRateLimitPolicy
	billingCacheService   ports.GatewayBillingCache
	httpUpstream          ports.HTTPUpstream
	deferredService       GatewayLastUsedScheduler
	openAITokenProvider   GatewayOpenAITokenProvider
	grokTokenProvider     GatewayGrokTokenProvider
	resolver              GatewayModelPricingResolver
	channelService        GatewayChannelReader
	balanceNotifyService  GatewayBalanceNotifier
	settingService        GatewaySettingsReader
	userPlatformQuotaRepo ports.UserPlatformQuotaRepository
}

func newOpenAIGatewayForComposition(in OpenAIGatewayCompositionFixture) *OpenAIGatewayService {
	svc := gatewaycore.NewOpenAIGatewayService(in.accountRepo, in.usageLogRepo, in.usageBillingRepo, in.userRepo, in.userSubRepo, in.userGroupRateRepo, in.cache, in.cfg, in.schedulerSnapshot, in.concurrencyService, in.billingService, in.rateLimitService, in.billingCacheService, in.httpUpstream, in.deferredService, in.openAITokenProvider, in.grokTokenProvider, in.resolver, in.channelService, in.balanceNotifyService, in.settingService, in.userPlatformQuotaRepo)
	if settings, ok := in.settingService.(*SettingService); ok && settings != nil {
		gatewayCompositionSettings.Store(svc, settings)
	}
	if billing, ok := in.billingService.(*BillingService); ok && billing != nil {
		gatewayCompositionBilling.Store(svc, billing)
	}
	return svc
}
