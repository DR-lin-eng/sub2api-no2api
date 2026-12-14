package handler

import (
	"context"
	"log"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/batchimage"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/content"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/idempotency"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	appnotification "github.com/DR-lin-eng/sub2api-no2api/internal/application/notification"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	appsupportchat "github.com/DR-lin-eng/sub2api-no2api/internal/application/supportchat"
	appupdate "github.com/DR-lin-eng/sub2api-no2api/internal/application/update"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	appcnprovider "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/cnprovider"
	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	appollama "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/ollama"
	appuserattrs "github.com/DR-lin-eng/sub2api-no2api/internal/application/userattrs"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/activitycenter"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/chat"
	moduleegress "github.com/DR-lin-eng/sub2api-no2api/internal/modules/egress"
	paymentapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment/usecase"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/securityaudit"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler/admin"

	"github.com/google/wire"
)

// ProvideAdminHandlers creates the AdminHandlers struct
func ProvideAdminHandlers(
	dashboardHandler *admin.DashboardHandler,
	userHandler *admin.UserHandler,
	groupHandler *admin.GroupHandler,
	accountHandler *admin.AccountHandler,
	accountInspectionHandler *admin.AccountInspectionHandler,
	accountQualityHandler *admin.AccountQualityHandler,
	announcementHandler *admin.AnnouncementHandler,
	activityCenterHandler *admin.ActivityCenterHandler,
	dataManagementHandler *admin.DataManagementHandler,
	backupHandler *admin.BackupHandler,
	oauthHandler *admin.OAuthHandler,
	openaiOAuthHandler *admin.OpenAIOAuthHandler,
	geminiOAuthHandler *admin.GeminiOAuthHandler,
	antigravityOAuthHandler *admin.AntigravityOAuthHandler,
	grokOAuthHandler *admin.GrokOAuthHandler,
	proxyHandler *admin.ProxyHandler,
	redeemHandler *admin.RedeemHandler,
	promoHandler *admin.PromoHandler,
	settingHandler *admin.SettingHandler,
	notificationHandler *admin.NotificationHandler,
	opsHandler *admin.OpsHandler,
	systemHandler *admin.SystemHandler,
	subscriptionHandler *admin.SubscriptionHandler,
	usageHandler *admin.UsageHandler,
	userAttributeHandler *admin.UserAttributeHandler,
	errorPassthroughHandler *admin.ErrorPassthroughHandler,
	tlsFingerprintProfileHandler *admin.TLSFingerprintProfileHandler,
	apiKeyHandler *admin.AdminAPIKeyHandler,
	scheduledTestHandler *admin.ScheduledTestHandler,
	channelHandler *admin.ChannelHandler,
	channelMonitorHandler *admin.ChannelMonitorHandler,
	channelMonitorTemplateHandler *admin.ChannelMonitorRequestTemplateHandler,
	contentModerationHandler *admin.ContentModerationHandler,
	promptAuditHandler *securityaudit.PromptAdminHandler,
	paymentHandler *admin.PaymentHandler,
	affiliateHandler *admin.AffiliateHandler,
	complianceHandler *admin.ComplianceHandler,
	auditLogHandler *admin.AuditLogHandler,
	upstreamBillingProbe *appaccounts.UpstreamBillingProbeService,
	clusterHandler *admin.ClusterHandler,
	ollamaCloudUsage *appollama.OllamaCloudUsageService,
	cnProviderQuota *appcnprovider.CNProviderQuotaService,
	cnProviderBalance *appcnprovider.CNProviderBalanceService,
	chatHandler *admin.ChatHandler,
	egressHandler *admin.EgressHandler,
	customModelConfigHandler *admin.CustomModelConfigHandler,
	oauth2ProviderHandler *admin.OAuth2ProviderHandler,
	claudeResetCredits *appaccounts.ClaudeResetCreditService,
) *AdminHandlers {
	accountHandler.SetUpstreamBillingProbeService(upstreamBillingProbe)
	accountHandler.SetOllamaCloudUsageService(ollamaCloudUsage)
	accountHandler.SetClaudeResetCreditService(claudeResetCredits)
	accountHandler.SetCNProviderServices(cnProviderQuota, cnProviderBalance)
	return &AdminHandlers{
		Dashboard:              dashboardHandler,
		User:                   userHandler,
		Group:                  groupHandler,
		Account:                accountHandler,
		AccountInspection:      accountInspectionHandler,
		AccountQuality:         accountQualityHandler,
		Announcement:           announcementHandler,
		ActivityCenter:         activityCenterHandler,
		DataManagement:         dataManagementHandler,
		Backup:                 backupHandler,
		OAuth:                  oauthHandler,
		OpenAIOAuth:            openaiOAuthHandler,
		GeminiOAuth:            geminiOAuthHandler,
		AntigravityOAuth:       antigravityOAuthHandler,
		GrokOAuth:              grokOAuthHandler,
		Proxy:                  proxyHandler,
		Redeem:                 redeemHandler,
		Promo:                  promoHandler,
		Setting:                settingHandler,
		Notifications:          notificationHandler,
		Ops:                    opsHandler,
		System:                 systemHandler,
		Subscription:           subscriptionHandler,
		Usage:                  usageHandler,
		UserAttribute:          userAttributeHandler,
		ErrorPassthrough:       errorPassthroughHandler,
		TLSFingerprintProfile:  tlsFingerprintProfileHandler,
		APIKey:                 apiKeyHandler,
		ScheduledTest:          scheduledTestHandler,
		Channel:                channelHandler,
		ChannelMonitor:         channelMonitorHandler,
		ChannelMonitorTemplate: channelMonitorTemplateHandler,
		ContentModeration:      contentModerationHandler,
		PromptAudit:            promptAuditHandler,
		Payment:                paymentHandler,
		Affiliate:              affiliateHandler,
		Compliance:             complianceHandler,
		AuditLog:               auditLogHandler,
		Cluster:                clusterHandler,
		Chat:                   chatHandler,
		Egress:                 egressHandler,
		CustomModelConfig:      customModelConfigHandler,
		OAuth2Provider:         oauth2ProviderHandler,
	}
}

// ProvideEgressHandler wires the persisted settings service into the egress
// handler so disabling the master switch can cleanly remove HE sidecar state.
func ProvideEgressHandler(
	egressService *moduleegress.Service,
	heControl *moduleegress.HETunnelControlService,
	cfg *config.Config,
	settingService *appsettings.SettingService,
) *admin.EgressHandler {
	if settingService != nil {
		if err := settingService.LoadIPv6EgressRuntime(context.Background()); err != nil {
			// Keep the legacy config value on a transient read failure; the
			// normal settings endpoint will retry and report the error path.
			log.Printf("Warning: IPv6 egress runtime setting unavailable: %v", err)
		}
	}
	return admin.NewEgressHandler(egressService, heControl, cfg, settingService)
}

func ProvideGatewayHandler(
	gatewayService *gatewaycore.GatewayService,
	openAIGatewayService *gatewaycore.OpenAIGatewayService,
	geminiCompatService *geminiupstream.GeminiMessagesCompatService,
	antigravityGatewayService *antigravityupstream.AntigravityGatewayService,
	userService *identity.UserService,
	concurrencyService *appscheduler.ConcurrencyService,
	billingCacheService *appbilling.BillingCacheService,
	usageService *appbilling.UsageService,
	apiKeyService *identity.APIKeyService,
	usageRecordWorkerPool *appbilling.UsageRecordWorkerPool,
	errorPassthroughService *errorpolicy.ErrorPassthroughService,
	contentModerationService *content.ContentModerationService,
	userMsgQueueService *appscheduler.UserMessageQueueService,
	cfg *config.Config,
	settingService *appsettings.SettingService,
	coordinator *securityaudit.Coordinator,
	geminiCachedContentService *geminiupstream.GeminiCachedContentService,
) *GatewayHandler {
	h := NewGatewayHandler(gatewayService, openAIGatewayService, geminiCompatService, antigravityGatewayService,
		userService, concurrencyService, billingCacheService, usageService, apiKeyService, usageRecordWorkerPool,
		errorPassthroughService, contentModerationService, userMsgQueueService, cfg, settingService)
	h.securityAuditCoordinator = coordinator
	h.geminiCachedContentService = geminiCachedContentService
	return h
}

func ProvideOpenAIGatewayHandler(
	gatewayService *gatewaycore.OpenAIGatewayService,
	concurrencyService *appscheduler.ConcurrencyService,
	billingCacheService *appbilling.BillingCacheService,
	apiKeyService *identity.APIKeyService,
	usageRecordWorkerPool *appbilling.UsageRecordWorkerPool,
	errorPassthroughService *errorpolicy.ErrorPassthroughService,
	contentModerationService *content.ContentModerationService,
	opsService *ops.OpsService,
	grokQuotaService *grokupstream.GrokQuotaService,
	cfg *config.Config,
	coordinator *securityaudit.Coordinator,
	compositeResolver *approuting.CompositeRouteResolver,
) *OpenAIGatewayHandler {
	h := NewOpenAIGatewayHandler(gatewayService, concurrencyService, billingCacheService, apiKeyService,
		usageRecordWorkerPool, errorPassthroughService, contentModerationService, opsService, cfg)
	h.compositeResolver = compositeResolver
	h.securityAuditCoordinator = coordinator
	h.grokMediaEligibilityProber = grokQuotaService
	return h
}

func ProvideBatchImageHandler(
	batchService *batchimage.BatchImagePublicService,
	download *batchimage.BatchImageDownloadService,
	cleanup *batchimage.BatchImageCleanupService,
	openAI *OpenAIGatewayHandler,
) *BatchImageHandler {
	h := NewBatchImageHandler(batchService, download, cleanup)
	h.openAI = openAI
	return h
}

func ProvideActivityCenterUserHandler(svc *activitycenter.Service) *ActivityCenterHandler {
	return NewActivityCenterHandler(svc)
}

func ProvideActivityCenterAdminHandler(svc *activitycenter.Service) *admin.ActivityCenterHandler {
	return admin.NewActivityCenterHandler(svc)
}

// ProvideSystemHandler creates admin.SystemHandler with UpdateService
func ProvideSystemHandler(updateService *appupdate.UpdateService, lockService *idempotency.SystemOperationLockService, cfg *config.Config) *admin.SystemHandler {
	handler := admin.NewSystemHandler(updateService, lockService)
	handler.SetMultiInstance(cfg != nil && cfg.Deployment.IsMultiInstance())
	return handler
}

func ProvideAdminChatHandler(
	chatService *chat.Service,
	hub *chat.Hub,
	transferService *appsupportchat.SupportChatTransferService,
) *admin.ChatHandler {
	handler := admin.NewChatHandler(chatService, hub)
	handler.SetTransferService(transferService)
	return handler
}

// ProvideSettingHandler creates SettingHandler with version from BuildInfo
func ProvideSettingHandler(settingService *appsettings.SettingService, buildInfo BuildInfo, notificationEmailService *appnotification.NotificationEmailService) *SettingHandler {
	h := NewSettingHandler(settingService, buildInfo.Version)
	h.SetNotificationEmailService(notificationEmailService)
	return h
}

// ProvideAdminSettingHandler creates admin.SettingHandler with notification template APIs.
func ProvideAdminSettingHandler(settingService *appsettings.SettingService, emailService *appnotification.EmailService, turnstileService *identity.TurnstileService, opsService *ops.OpsService, paymentConfigService *paymentapp.PaymentConfigService, paymentService *paymentapp.PaymentService, userAttributeService *appuserattrs.UserAttributeService, notificationEmailService *appnotification.NotificationEmailService, totpService *identity.TotpService, userService *identity.UserService, accountRepo ports.AccountRepository, tempUnschedCache ports.TempUnschedCache, runtimeBlocker appscheduler.AccountRuntimeBlocker) *admin.SettingHandler {
	h := admin.NewSettingHandler(settingService, emailService, turnstileService, opsService, paymentConfigService, paymentService, userAttributeService)
	h.SetNotificationEmailService(notificationEmailService)
	h.SetStepUpDeps(totpService, userService)
	repoCleaner, _ := accountRepo.(appscheduler.TempUnschedulableBulkCleaner)
	h.SetGlobalTempUnschedulableCleaner(appscheduler.NewGlobalTempUnschedulableCleaner(repoCleaner, tempUnschedCache, runtimeBlocker))
	if gateway, ok := runtimeBlocker.(*gatewaycore.OpenAIGatewayService); ok {
		h.SetOpenAIGatewayService(gateway)
	}
	return h
}

// ProvideHandlers creates the Handlers struct
func ProvideHandlers(
	authHandler *AuthHandler,
	userHandler *UserHandler,
	mcpOAuthHandler *MCPOAuthHandler,
	apiKeyHandler *APIKeyHandler,
	usageHandler *UsageHandler,
	redeemHandler *RedeemHandler,
	subscriptionHandler *SubscriptionHandler,
	announcementHandler *AnnouncementHandler,
	activityCenterHandler *ActivityCenterHandler,
	channelMonitorUserHandler *ChannelMonitorUserHandler,
	adminHandlers *AdminHandlers,
	gatewayHandler *GatewayHandler,
	openaiGatewayHandler *OpenAIGatewayHandler,
	settingHandler *SettingHandler,
	totpHandler *TotpHandler,
	passkeyHandler *PasskeyHandler,
	paymentHandler *PaymentHandler,
	paymentWebhookHandler *PaymentWebhookHandler,
	availableChannelHandler *AvailableChannelHandler,
	modelPlazaHandler *ModelPlazaHandler,
	asyncImageHandler *AsyncImageHandler,
	batchImageHandler *BatchImageHandler,
	chatHandler *ChatHandler,
	mediaStudioHandler *MediaStudioHandler,
	oauth2ProviderHandler *OAuth2ProviderHandler,
	_ *idempotency.IdempotencyCoordinator,
	_ *idempotency.IdempotencyCleanupService,
) *Handlers {
	if gatewayHandler != nil {
		gatewayHandler.openAIHandler = openaiGatewayHandler
	}
	return &Handlers{
		Auth:             authHandler,
		User:             userHandler,
		MCPOAuth:         mcpOAuthHandler,
		APIKey:           apiKeyHandler,
		Usage:            usageHandler,
		Redeem:           redeemHandler,
		Subscription:     subscriptionHandler,
		Announcement:     announcementHandler,
		ActivityCenter:   activityCenterHandler,
		ChannelMonitor:   channelMonitorUserHandler,
		Admin:            adminHandlers,
		Gateway:          gatewayHandler,
		OpenAIGateway:    openaiGatewayHandler,
		Setting:          settingHandler,
		Totp:             totpHandler,
		Passkey:          passkeyHandler,
		Payment:          paymentHandler,
		PaymentWebhook:   paymentWebhookHandler,
		AvailableChannel: availableChannelHandler,
		ModelPlaza:       modelPlazaHandler,
		AsyncImage:       asyncImageHandler,
		BatchImage:       batchImageHandler,
		Chat:             chatHandler,
		MediaStudio:      mediaStudioHandler,
		OAuth2Provider:   oauth2ProviderHandler,
	}
}

// ProviderSet is the Wire provider set for all handlers
var ProviderSet = wire.NewSet(
	// Top-level handlers
	NewAuthHandler,
	NewUserHandler,
	NewMCPOAuthHandler,
	NewAPIKeyHandler,
	NewUsageHandler,
	NewRedeemHandler,
	NewSubscriptionHandler,
	NewAnnouncementHandler,
	ProvideActivityCenterUserHandler,
	ProvideChannelMonitorUserHandler,
	ProvideGatewayHandler,
	ProvideOpenAIGatewayHandler,
	NewTotpHandler,
	NewPasskeyHandler,
	ProvideSettingHandler,
	NewPaymentHandler,
	NewPaymentWebhookHandler,
	NewAvailableChannelHandler,
	NewModelPlazaHandler,
	NewAsyncImageHandler,
	ProvideBatchImageHandler,
	NewChatHandler,
	NewMediaStudioHandler,
	NewOAuth2ProviderHandler,

	// Admin handlers
	admin.NewDashboardHandler,
	admin.NewUserHandler,
	admin.NewGroupHandler,
	admin.ProvideAccountHandler,
	admin.NewAccountInspectionHandler,
	admin.NewAccountQualityHandler,
	admin.NewAnnouncementHandler,
	ProvideActivityCenterAdminHandler,
	admin.NewDataManagementHandler,
	admin.NewBackupHandler,
	admin.NewOAuthHandler,
	admin.NewOpenAIOAuthHandler,
	admin.NewGeminiOAuthHandler,
	admin.NewAntigravityOAuthHandler,
	admin.NewGrokOAuthHandler,
	admin.NewProxyHandler,
	admin.NewRedeemHandler,
	admin.NewPromoHandler,
	ProvideAdminSettingHandler,
	admin.NewNotificationHandler,
	admin.NewOpsHandler,
	ProvideSystemHandler,
	admin.NewSubscriptionHandler,
	admin.NewUsageHandler,
	admin.NewUserAttributeHandler,
	admin.NewErrorPassthroughHandler,
	admin.NewTLSFingerprintProfileHandler,
	admin.NewAdminAPIKeyHandler,
	admin.NewScheduledTestHandler,
	admin.NewChannelHandler,
	admin.NewChannelMonitorHandler,
	admin.NewChannelMonitorRequestTemplateHandler,
	admin.NewContentModerationHandler,
	admin.NewPaymentHandler,
	admin.NewAffiliateHandler,
	admin.NewComplianceHandler,
	admin.NewAuditLogHandler,
	admin.NewClusterHandler,
	ProvideEgressHandler,
	ProvideAdminChatHandler,
	admin.NewCustomModelConfigHandler,
	admin.NewOAuth2ProviderHandler,

	// AdminHandlers and Handlers constructors
	ProvideAdminHandlers,
	ProvideHandlers,
)
