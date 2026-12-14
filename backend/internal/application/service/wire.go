package service

import (
	"context"
	"database/sql"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appadmin "github.com/DR-lin-eng/sub2api-no2api/internal/application/admin"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/affiliate"
	appannouncement "github.com/DR-lin-eng/sub2api-no2api/internal/application/announcement"
	appauditlog "github.com/DR-lin-eng/sub2api-no2api/internal/application/auditlog"
	background "github.com/DR-lin-eng/sub2api-no2api/internal/application/background"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/backup"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/batchimage"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	appcatalog "github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/channelmonitor"
	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/cluster"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/content"
	appcrssync "github.com/DR-lin-eng/sub2api-no2api/internal/application/crssync"
	appdashboard "github.com/DR-lin-eng/sub2api-no2api/internal/application/dashboard"
	appdatamanagement "github.com/DR-lin-eng/sub2api-no2api/internal/application/datamanagement"
	appedgeconfig "github.com/DR-lin-eng/sub2api-no2api/internal/application/edgeconfig"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appgroups "github.com/DR-lin-eng/sub2api-no2api/internal/application/groups"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/idempotency"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	appmedia "github.com/DR-lin-eng/sub2api-no2api/internal/application/media"
	appmodelhealth "github.com/DR-lin-eng/sub2api-no2api/internal/application/modelhealth"
	appnotification "github.com/DR-lin-eng/sub2api-no2api/internal/application/notification"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	appproxy "github.com/DR-lin-eng/sub2api-no2api/internal/application/proxy"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/redeem"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsessions "github.com/DR-lin-eng/sub2api-no2api/internal/application/sessions"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	subscription "github.com/DR-lin-eng/sub2api-no2api/internal/application/subscription"
	appsupportchat "github.com/DR-lin-eng/sub2api-no2api/internal/application/supportchat"
	refreshrunner "github.com/DR-lin-eng/sub2api-no2api/internal/application/tokenrefresh"
	appupdate "github.com/DR-lin-eng/sub2api-no2api/internal/application/update"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	claudeupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/claude"
	appcnprovider "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/cnprovider"
	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	appollama "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/ollama"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	appuserattrs "github.com/DR-lin-eng/sub2api-no2api/internal/application/userattrs"
	activityapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/activitycenter/usecase"
	notifyapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify/usecase"
	paymentapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment/usecase"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/google/wire"
)

// ProvideOpenAIQuotaService wires the OpenAI quota query/reset service.
// It depends on the OpenAI token provider for refreshed access tokens and the
// privacy client factory for the impersonated upstream HTTP client.
func ProvideOpenAIQuotaService(
	accountRepo AccountRepository,
	proxyRepo ProxyRepository,
	tokenProvider *OpenAITokenProvider,
	privacyClientFactory PrivacyClientFactory,
	httpUpstream HTTPUpstream,
	tlsFPProfileService *TLSFingerprintProfileService,
	openAIGatewayService *OpenAIGatewayService,
	cfg *config.Config,
) *OpenAIQuotaService {
	service := openaiupstream.NewOpenAIQuotaService(accountRepo, proxyRepo, tokenProvider, privacyClientFactory, cfg)
	service.SetHTTPUpstream(httpUpstream, tlsFPProfileService)
	if openAIGatewayService != nil {
		service.SetCodexSimulationSettingsAvailable(openAIGatewayService.RuntimeSettingsAvailable())
		openAIGatewayService.SetOpenAIQuotaLimitChecker(service)
	}
	service.SetAgentIdentityWSConnectionInvalidator(openAIGatewayService)
	return service
}

func ProvideOpenAIQuotaAutoResetService(accounts AccountRepository, quota *OpenAIQuotaService, recoverer *RateLimitService, idem *IdempotencyCoordinator, audit *AuditLogService, settings *SettingService, locks LeaderLockCache, cfg *config.Config) *openaiupstream.OpenAIQuotaAutoResetService {
	svc := openaiupstream.NewOpenAIQuotaAutoResetService(accounts, quota, recoverer, idem, audit, settings, locks)
	if cfg != nil && cfg.Deployment.WorkerEnabledResolved() {
		svc.Start()
	}
	return svc
}

func ProvideOpenAIUsageSyncService(quota *OpenAIQuotaService, gateway *OpenAIGatewayService, locks LeaderLockCache, cfg *config.Config) *OpenAIUsageSyncService {
	svc := openaiupstream.NewOpenAIUsageSyncService(quota, locks)
	if gateway != nil {
		gateway.SetOpenAIUsageActivityNotifier(svc)
	}
	if cfg != nil && cfg.Deployment.WorkerEnabledResolved() {
		svc.Start()
	}
	return svc
}

func ProvideAccountUsageService(
	accountRepo AccountRepository,
	usageLogRepo UsageLogRepository,
	usageFetcher ClaudeUsageFetcher,
	geminiQuotaService *GeminiQuotaService,
	antigravityQuotaFetcher *AntigravityQuotaFetcher,
	grokQuotaFetcher *GrokQuotaFetcher,
	grokQuotaService *GrokQuotaService,
	openAIQuotaService *OpenAIQuotaService,
	cache *UsageCache,
	identityCache IdentityCache,
	tlsFPProfileService *TLSFingerprintProfileService,
	httpUpstream HTTPUpstream,
	openAIGatewayService *OpenAIGatewayService,
	settingService *SettingService,
	cfg *config.Config,
) *AccountUsageService {
	service := appaccounts.NewAccountUsageService(
		accountRepo,
		usageLogRepo,
		usageFetcher,
		geminiQuotaService,
		antigravityQuotaFetcher,
		grokQuotaFetcher,
		grokQuotaService,
		openAIQuotaService,
		cache,
		identityCache,
		tlsFPProfileService,
	)
	service.SetHTTPUpstream(httpUpstream)
	service.ConfigureGatewayRuntime(openAIGatewayService, settingService, cfg)
	return service
}

func ProvideAccountTestService(
	accountRepo AccountRepository,
	geminiTokenProvider *GeminiTokenProvider,
	claudeTokenProvider *ClaudeTokenProvider,
	grokTokenProvider *GrokTokenProvider,
	antigravityGatewayService *AntigravityGatewayService,
	httpUpstream HTTPUpstream,
	cfg *config.Config,
	tlsFPProfileService *TLSFingerprintProfileService,
	openAIGatewayService *OpenAIGatewayService,
	settingService *SettingService,
	customModelCapabilities CustomModelCapabilityResolver,
) *AccountTestService {
	service := appaccounts.NewAccountTestService(
		accountRepo,
		geminiTokenProvider,
		claudeTokenProvider,
		grokTokenProvider,
		antigravityGatewayService,
		httpUpstream,
		cfg,
		tlsFPProfileService,
	)
	service.ConfigureGatewayRuntime(openAIGatewayService, settingService, customModelCapabilities)
	return service
}

// ProvideOAuthModelSyncService creates the live OAuth model capability
// refresher. Scheduled workers are enabled only on nodes that opt into worker
// execution; the manual RunOnce method remains available in tests/tools.
func ProvideOAuthModelSyncService(
	accountRepo AccountRepository,
	accountTestService *AccountTestService,
	lockCache LeaderLockCache,
	db *sql.DB,
	cfg *config.Config,
	gatewayService *GatewayService,
) *OAuthModelSyncService {
	svc := openaiupstream.NewOAuthModelSyncServiceFromConfig(accountRepo, accountTestService, cfg)
	svc.SetLeaderLock(lockCache, db)
	svc.SetModelsCacheInvalidator(gatewayService)
	if accountTestService != nil && gatewayService != nil {
		accountTestService.SetUpstreamModelsCacheInvalidator(gatewayService)
	}
	if cfg != nil && cfg.Deployment.WorkerEnabledResolved() && cfg.OAuthModelSync.Enabled {
		svc.Start()
	}
	return svc
}

// ProvideOpsService constructs OpsService and wires the SettingService-backed quota
// auto-pause cache sink. Mirrors the SetCleanupReloader pattern: OpsService doesn't
// hold a *SettingService reference, but wire injects a tiny callback so writes to
// ops_advanced_settings immediately propagate into the scheduler hot-path cache.
func ProvideOpsService(
	opsRepo OpsRepository,
	settingRepo SettingRepository,
	cfg *config.Config,
	accountRepo AccountRepository,
	userRepo UserRepository,
	concurrencyService *ConcurrencyService,
	gatewayService *GatewayService,
	openAIGatewayService *OpenAIGatewayService,
	geminiCompatService *GeminiMessagesCompatService,
	antigravityGatewayService *AntigravityGatewayService,
	systemLogSink *OpsSystemLogSink,
	settingService *SettingService,
	cloudflareIngressSettings *CloudflareIngressSettingService,
	authCacheInvalidationWorker *AuthCacheInvalidationWorker,
	apiKeyService *APIKeyService,
) *OpsService {
	svc := ops.NewOpsServiceCore(
		opsRepo,
		settingRepo,
		cfg,
		accountRepo,
		userRepo,
		concurrencyService,
		systemLogSink,
	)
	if settingService != nil {
		svc.SetOpenAIQuotaAutoPauseSettingsSink(settingService.SetOpenAIQuotaAutoPauseSettings)
		settingService.SetRequestPriorityAdmissionSettingsSink(concurrencyService.ApplyRequestPriorityAdmissionSettings)
		// Optional warm-up so the first scheduled request after process start observes
		// a populated cache rather than zero defaults. Best-effort, sync-bounded.
		settingService.WarmOpenAIQuotaAutoPauseSettings(context.Background())
	}
	svc.SetHealthReaders(authCacheInvalidationWorker, apiKeyService, cloudflareIngressSettings)
	svc.StartRuntimeSettingsRefresh(context.Background())
	return svc
}

// ProvideSettingService wires SettingService with group reader and proxy repo.
func ProvideSettingService(settingRepo SettingRepository, groupRepo GroupRepository, proxyRepo ProxyRepository, schedulerSnapshot SchedulerEngineSwitcher, notifier RequestPriorityAdmissionSettingsNotifier, cfg *config.Config) *SettingService {
	svc := appsettings.NewSettingService(settingRepo, cfg)
	svc.SetDefaultSubscriptionGroupReader(groupRepo)
	svc.SetProxyRepository(proxyRepo)
	svc.SetSchedulerEngineSwitcher(schedulerSnapshot)
	if err := svc.LoadGlobalTempUnschedulableSetting(context.Background()); err != nil {
		logger.LegacyPrintf("service.setting", "Warning: load global temp unschedulable setting failed: %v", err)
	}
	if err := svc.LoadStreamModePerformanceSetting(context.Background()); err != nil {
		logger.LegacyPrintf("service.setting", "Warning: load stream mode performance setting failed: %v", err)
	}
	if err := svc.LoadOpenAIWSModeRouterV2Setting(context.Background()); err != nil {
		logger.LegacyPrintf("service.setting", "Warning: load OpenAI WS mode router v2 setting failed: %v", err)
	}
	if err := svc.LoadCodexSimulationSettings(context.Background()); err != nil {
		logger.LegacyPrintf("service.setting", "Warning: load Codex simulation settings failed: %v", err)
	}
	svc.StartCodexSimulationSettingsSync(context.Background())
	if err := svc.LoadRequestPriorityAdmissionSettings(context.Background()); err != nil {
		logger.LegacyPrintf("service.setting", "Warning: load request priority admission settings failed: %v", err)
	}
	svc.StartRequestPriorityAdmissionSettingsSync(context.Background(), notifier)
	if err := svc.MigrateOpenAIAllowClaudeCodeCodexPluginSetting(context.Background()); err != nil {
		logger.LegacyPrintf("service.setting", "Warning: migrate openai allow Claude Code Codex plugin setting failed: %v", err)
	}
	if err := svc.MigrateCodexBodyFingerprintToSignals(context.Background()); err != nil {
		logger.LegacyPrintf("service.setting", "Warning: migrate codex body fingerprint to signals failed: %v", err)
	}
	antigravity.SetUserAgentVersionResolver(svc.GetAntigravityUserAgentVersion)
	// The identity normalizer is on every OAuth request. Its resolver uses the
	// SettingService atomic TTL cache, so this registration adds no DB read or
	// mutex to the steady-state hot path.
	clientidentity.SetCodexCanonicalUserAgentResolver(func() string {
		return svc.GetOpenAICodexCanonicalUserAgent(context.Background())
	})
	return svc
}

// ProviderSet is the Wire provider set for all services
var ProviderSet = wire.NewSet(
	wire.Bind(new(QuotaFlushScheduler), new(*TimingWheelService)),
	wire.Bind(new(ActivityRewardSubscriptions), new(*SubscriptionService)),
	wire.Bind(new(ActivityRewardBillingCache), new(*BillingCacheService)),
	wire.Bind(new(ActivityRewardSettings), new(*SettingService)),
	wire.Bind(new(ActivityRedeemInflationRegistrar), new(*RedeemService)),
	wire.Bind(new(MediaAPIKeys), new(*APIKeyService)),
	wire.Bind(new(MediaGateway), new(*OpenAIGatewayService)),
	wire.Bind(new(MediaStudioModelCatalog), new(*GatewayService)),
	wire.Bind(new(AuditRetentionSettings), new(*SettingService)),
	wire.Bind(new(CRSClaudeOAuth), new(*OAuthService)),
	wire.Bind(new(CRSOpenAIOAuth), new(*OpenAIOAuthService)),
	wire.Bind(new(CRSGeminiOAuth), new(*GeminiOAuthService)),
	wire.Bind(new(CRSProxySettings), new(*SettingService)),
	wire.Bind(new(DashboardRecurringScheduler), new(*TimingWheelService)),
	wire.Bind(new(ImageStorageBackup), new(*BackupService)),
	wire.Bind(new(OllamaUsageSettings), new(*SettingService)),
	wire.Bind(new(CodexVersionCacheInvalidator), new(*SettingService)),
	wire.Bind(new(SubscriptionExpiryNotifier), new(*NotificationEmailService)),
	wire.Bind(new(appsupportchat.SupportChatRetentionPolicy), new(*SettingService)),
	wire.Bind(new(appsupportchat.SupportChatBalanceAdminService), new(AdminService)),
	wire.Bind(new(PlazaMonitoringReader), new(*OpsService)),
	wire.Bind(new(PlazaRuntimeReader), new(*SettingService)),

	wire.Bind(new(GatewaySchedulerSnapshotReader), new(*SchedulerSnapshotService)),
	wire.Bind(new(GatewayConcurrency), new(*ConcurrencyService)),
	wire.Bind(new(GatewayBillingEngine), new(*BillingService)),
	wire.Bind(new(GatewayRateLimitPolicy), new(*RateLimitService)),
	wire.Bind(new(GatewayBillingCache), new(*BillingCacheService)),
	wire.Bind(new(GatewayAccountIdentity), new(*IdentityService)),
	wire.Bind(new(GatewayClaudeTokenProvider), new(*ClaudeTokenProvider)),
	wire.Bind(new(GatewaySettingsReader), new(*SettingService)),
	wire.Bind(new(GatewayTLSProfileResolver), new(*TLSFingerprintProfileService)),
	wire.Bind(new(GatewayChannelReader), new(*ChannelService)),
	wire.Bind(new(GatewayModelPricingResolver), new(*ModelPricingResolver)),
	wire.Bind(new(GatewayCompositeRouteResolver), new(*CompositeRouteResolver)),
	wire.Bind(new(GatewayBalanceNotifier), new(*BalanceNotifyService)),
	wire.Bind(new(GatewayDigestSessions), new(*DigestSessionStore)),
	wire.Bind(new(GatewayOpenAITokenProvider), new(*OpenAITokenProvider)),
	wire.Bind(new(GatewayGrokTokenProvider), new(*GrokTokenProvider)),

	wire.Bind(new(GatewayLastUsedScheduler), new(*DeferredService)),
	wire.Bind(new(claudeupstream.ClaudeRefreshCoordinator), new(*OAuthRefreshAPI)),
	wire.Bind(new(openaiupstream.OpenAIRefreshCoordinator), new(*OAuthRefreshAPI)),
	wire.Bind(new(refreshrunner.TokenRefreshCoordinator), new(*OAuthRefreshAPI)),
	wire.Bind(new(refreshrunner.TokenRefreshSettingsReader), new(*SettingService)),
	wire.Bind(new(approuting.ChannelFallbackPricingReader), new(*PricingService)),
	wire.Bind(new(approuting.ChannelCNYDisplayPricingReader), new(*BillingService)),

	openaiupstream.ProviderSet,
	claudeupstream.ProviderSet,
	tokenrefresh.ProviderSet,
	approuting.ProviderSet,
	appsessions.ProviderSet,
	background.ProviderSet,
	accounttransport.ProviderSet,
	clientidentity.ProviderSet,
	cluster.ProviderSet,
	// Core services
	identity.ProviderSet,
	wire.Bind(new(identity.AuthSettingsReader), new(*SettingService)),
	wire.Bind(new(identity.AuthEmailSender), new(*EmailService)),
	wire.Bind(new(identity.AuthEmailQueue), new(*EmailQueueService)),
	wire.Bind(new(identity.AuthAffiliateAccrual), new(*AffiliateService)),
	wire.Bind(new(identity.TotpSettingsReader), new(*SettingService)),
	wire.Bind(new(TotpEmailVerifier), new(*EmailService)),
	wire.Bind(new(identity.TotpEmailQueue), new(*EmailQueueService)),
	wire.Bind(new(identity.HumanVerificationSettingsReader), new(*SettingService)),
	wire.Bind(new(identity.PromoBillingInvalidator), new(*BillingCacheService)),
	wire.Bind(new(identity.APIKeyConcurrencyReader), new(*ConcurrencyService)),
	wire.Bind(new(identity.APIKeyBillingRuntime), new(*BillingCacheService)),
	wire.Bind(new(APIKeyLastUsedScheduler), new(*DeferredService)),

	appgroups.ProviderSet,
	appaccounts.ProviderSet,
	wire.Bind(new(appaccounts.AccountGeminiTokenProvider), new(*GeminiTokenProvider)),
	wire.Bind(new(appaccounts.AccountClaudeTokenProvider), new(*ClaudeTokenProvider)),
	wire.Bind(new(appaccounts.AccountGrokTokenProvider), new(*GrokTokenProvider)),
	wire.Bind(new(appaccounts.AccountAntigravityGateway), new(*AntigravityGatewayService)),
	wire.Bind(new(appaccounts.AccountTestTLSProfileService), new(*TLSFingerprintProfileService)),
	wire.Bind(new(appaccounts.AccountTLSProfileResolver), new(*TLSFingerprintProfileService)),
	wire.Bind(new(appaccounts.AccountGeminiQuotaReader), new(*GeminiQuotaService)),
	wire.Bind(new(appaccounts.AccountAntigravityQuotaFetcher), new(*AntigravityQuotaFetcher)),
	wire.Bind(new(appaccounts.AccountGrokQuotaReader), new(*GrokQuotaFetcher)),
	wire.Bind(new(appaccounts.AccountGrokBillingReader), new(*GrokQuotaService)),
	wire.Bind(new(appaccounts.AccountOpenAIQuotaReader), new(*OpenAIQuotaService)),
	wire.Bind(new(appaccounts.AccountQuotaResetAutoEnabler), new(*RateLimitService)),
	wire.Bind(new(appaccounts.AccountTestRecoveryUpdater), new(*RateLimitService)),
	wire.Bind(new(appaccounts.AccountRedemptionCoordinator), new(*IdempotencyCoordinator)),
	wire.Bind(new(appaccounts.UpstreamBillingSettings), new(*SettingService)),

	appproxy.ProviderSet,
	redeem.ProviderSet,
	wire.Bind(new(redeem.RedeemSubscriptionManager), new(*SubscriptionService)),
	wire.Bind(new(redeem.RedeemBillingCacheInvalidator), new(*BillingCacheService)),
	wire.Bind(new(redeem.RedeemAffiliateAccrual), new(*AffiliateService)),

	appbilling.ProviderSet,
	wire.Bind(new(appbilling.ChannelModelPricingReader), new(*ChannelService)),
	wire.Bind(new(appbilling.UsageCleanupTicker), new(*TimingWheelService)),
	wire.Bind(new(appbilling.UsageCleanupDashboard), new(*DashboardAggregationService)),
	wire.Bind(new(appbilling.BalanceEmailSender), new(*EmailService)),
	wire.Bind(new(appbilling.CNYPricingToggle), new(*SettingService)),
	wire.Bind(new(NotificationEmailSender), new(*NotificationEmailService)),
	appdashboard.ProviderSet,
	appannouncement.ProviderSet,
	activityapp.ProviderSet,
	appadmin.ProviderSet,
	wire.Bind(new(appadmin.AdminBillingCache), new(*BillingCacheService)),
	wire.Bind(new(appadmin.AdminSettings), new(*SettingService)),
	wire.Bind(new(appadmin.AdminCompositeRouteResolver), new(*CompositeRouteResolver)),
	wire.Bind(new(appadmin.AdminRechargeAffiliateAccruer), new(*AffiliateService)),
	appsupportchat.ProviderSet,
	gatewaycore.ProviderSet,
	appcatalog.ProviderSet,
	wire.Bind(new(CustomModelCapabilityResolver), new(*CustomModelConfigService)),
	batchimage.ProviderSet,
	wire.Bind(new(AccountRuntimeBlocker), new(*OpenAIGatewayService)),
	grokupstream.ProviderSet,
	wire.Bind(new(GrokOAuthTokenService), new(*GrokOAuthService)),
	geminiupstream.ProviderSet,

	wire.Bind(new(TokenCacheInvalidator), new(*CompositeTokenCacheInvalidator)),
	antigravityupstream.ProviderSet,

	wire.Bind(new(AntigravityRuntimeStatePurger), new(*AntigravityTokenProvider)),
	wire.Bind(new(AccountRateRuntimeCleaner), new(*RateLimitService)),
	wire.Bind(new(GatewayAccountRuntimeStatePurger), new(*OpenAIGatewayService)),

	ProvideOpenAIQuotaService,
	ProvideOpenAIUsageSyncService,
	ProvideOpenAIQuotaAutoResetService,

	appcnprovider.ProviderSet,

	ProvideAccountUsageService,
	ProvideAccountTestService,
	ProvideOAuthModelSyncService,
	appollama.ProviderSet,
	ProvideSettingService,
	wire.Bind(new(appsettings.SchedulerEngineSwitcher), new(*SchedulerSnapshotService)),
	appmedia.ProviderSet,
	appedgeconfig.ProviderSet,
	appdatamanagement.ProviderSet,
	backup.ProviderSet,
	wire.Bind(new(ClusterTaskCoordinator), new(*ClusterService)),
	wire.Bind(new(ClusterReleaseUpdater), new(*UpdateService)),
	wire.Bind(new(ProxyAssignmentSettingsReader), new(*SettingService)),
	wire.Bind(new(GroupConcurrencyReader), new(*ConcurrencyService)),
	ops.ProviderSet,
	wire.Bind(new(ops.OpsConcurrencyReader), new(*ConcurrencyService)),
	wire.Bind(new(ops.OpsAdminReader), new(*UserService)),
	wire.Bind(new(ops.OpsMailSender), new(*EmailService)),
	wire.Bind(new(ops.OpsDailyMaintenanceRunner), new(*ChannelMonitorService)),
	ProvideOpsService,

	appauditlog.ProviderSet,

	appnotification.ProviderSet,
	notifyapp.ProvideService,
	wire.Bind(new(ports.BalanceAlertSink), new(*notifyapp.Service)),

	subscription.ProviderSet,
	wire.Bind(new(DefaultSubscriptionAssigner), new(*SubscriptionService)),
	appscheduler.ProviderSet,
	wire.Bind(new(antigravityupstream.AntigravityRateLimitPolicy), new(*RateLimitService)),
	wire.Bind(new(antigravityupstream.AntigravityAccountSnapshotWriter), new(*SchedulerSnapshotService)),
	wire.Bind(new(antigravityupstream.AntigravityGatewaySettings), new(*SettingService)),
	wire.Bind(new(antigravityupstream.AntigravityTempUnschedulableReader), new(*SettingService)),
	wire.Bind(new(antigravityupstream.AntigravityRefreshCoordinator), new(*OAuthRefreshAPI)),
	wire.Bind(new(geminiupstream.GeminiRateLimitPolicy), new(*RateLimitService)),
	wire.Bind(new(geminiupstream.GeminiAccountSnapshotReader), new(*SchedulerSnapshotService)),
	wire.Bind(new(geminiupstream.GeminiAntigravityGateway), new(*AntigravityGatewayService)),
	wire.Bind(new(geminiupstream.GeminiCacheAccountSelector), new(*GatewayService)),
	wire.Bind(new(geminiupstream.GeminiRefreshCoordinator), new(*OAuthRefreshAPI)),
	wire.Bind(new(grokupstream.GrokRefreshCoordinator), new(*OAuthRefreshAPI)),
	wire.Bind(new(appscheduler.RateLimitGeminiQuotaReader), new(*GeminiQuotaService)),
	wire.Bind(new(appscheduler.RateLimitSettingsReader), new(*SettingService)),

	ProvideUsageBillingQueueRuntimeCoordinator,
	appcrssync.ProviderSet,
	appupdate.ProviderSet,
	refreshrunner.ProviderSet,
	ProvideTokenRefreshRegistrations,
	wire.Bind(new(GrokOAuthReconciler), new(*TokenRefreshService)),

	appuserattrs.ProviderSet,

	errorpolicy.ProviderSet,
	idempotency.ProviderSet,

	wire.Bind(new(ChannelCacheInvalidator), new(*ChannelService)),
	content.ProviderSet,
	affiliate.ProviderSet,
	wire.Bind(new(affiliate.AffiliateSettingsReader), new(*SettingService)),
	wire.Bind(new(affiliate.AffiliateBalanceCacheInvalidator), new(*BillingCacheService)),
	paymentapp.ProviderSet,
	wire.Bind(new(paymentapp.PaymentRedemption), new(*RedeemService)),
	wire.Bind(new(paymentapp.PaymentSubscriptions), new(*SubscriptionService)),
	wire.Bind(new(paymentapp.PaymentAffiliateRebates), new(*AffiliateService)),
	wire.Bind(new(paymentapp.PaymentNotifications), new(*NotificationEmailService)),
	channelmonitor.ProviderSet,
	wire.Bind(new(channelmonitor.ChannelMonitorViewerPolicyReader), new(*SettingService)),
	wire.Bind(new(channelmonitor.RuntimeSettingsReader), new(*SettingService)),
	appmodelhealth.ProviderSet,
)

// UsageBillingQueueRuntimeCoordinator connects optional queue capabilities
// after Wire has constructed the gateway load sources, cluster heartbeat and
// Ops service. Keeping this glue in application avoids infrastructure imports
// in either consumer.
type UsageBillingQueueRuntimeCoordinator struct{}

func ProvideUsageBillingQueueRuntimeCoordinator(
	repo UsageBillingRepository,
	requestLoad *ClusterReleaseService,
	workerLoad *UsageRecordWorkerPool,
	cluster *ClusterService,
	ops *OpsService,
) *UsageBillingQueueRuntimeCoordinator {
	if sink, ok := repo.(UsageBillingQueueLoadSink); ok {
		sink.SetUsageBillingRequestLoadSource(requestLoad)
		sink.SetUsageBillingWorkerLoadSource(workerLoad)
	}
	if source, ok := repo.(UsageBillingQueueLoadSource); ok && cluster != nil {
		cluster.SetUsageBillingQueueLoadSource(source)
	}
	if admin, ok := repo.(UsageBillingQueueAdmin); ok && ops != nil {
		ops.SetUsageBillingQueueAdmin(admin)
	}
	return &UsageBillingQueueRuntimeCoordinator{}
}
