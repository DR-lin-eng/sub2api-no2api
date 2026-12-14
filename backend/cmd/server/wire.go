//go:build wireinject
// +build wireinject

package main

import (
	"context"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/batchimage"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/channelmonitor"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/content"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/subscription"
	notifyapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify/usecase"

	"github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/infrastructure/repository"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/chat"
	moduleegress "github.com/DR-lin-eng/sub2api-no2api/internal/modules/egress"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/securityaudit"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/sitemigration"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	clientip "github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/google/wire"
	"github.com/redis/go-redis/v9"
)

type Application struct {
	Server      *http.Server
	PromptAudit *securityaudit.PromptService
	Egress      *moduleegress.Service
	Cleanup     func()
}

func initializeApplication(buildInfo handler.BuildInfo) (*Application, error) {
	wire.Build(
		wire.Bind(new(appbilling.BillingAPIKeyRateLimitLoader), new(service.APIKeyRepository)),
		wire.Bind(new(subscription.BillingCacheInvalidator), new(*service.BillingCacheService)),
		wire.Bind(new(content.EmailSender), new(*service.EmailService)),
		wire.Bind(new(batchimage.ModelPricingReader), new(*service.ModelPricingResolver)),
		wire.Bind(new(channelmonitor.ChannelLookup), new(service.ChannelRepository)),
		wire.Bind(new(channelmonitor.ChannelMonitorGroupRepository), new(service.GroupRepository)),
		// Infrastructure layer ProviderSets
		config.ProviderSet,

		// Business layer ProviderSets
		repository.ProviderSet,
		service.ProviderSet,
		securityaudit.ProviderSet,
		payment.ProviderSet,
		chat.ProviderSet,
		moduleegress.ProviderSet,
		middleware.ProviderSet,
		handler.ProviderSet,

		// Server layer ProviderSet
		server.ProviderSet,

		// Privacy client factory for OpenAI training opt-out
		providePrivacyClientFactory,

		// BuildInfo provider
		provideServiceBuildInfo,

		// Cleanup function provider
		provideCleanup,

		// Application struct
		wire.Struct(new(Application), "Server", "PromptAudit", "Egress", "Cleanup"),
	)
	return nil, nil
}

func providePrivacyClientFactory() service.PrivacyClientFactory {
	return repository.CreatePrivacyReqClient
}

func provideServiceBuildInfo(buildInfo handler.BuildInfo) service.BuildInfo {
	return service.BuildInfo{
		Version:   buildInfo.Version,
		BuildType: buildInfo.BuildType,
	}
}

func provideCleanup(
	channelService *service.ChannelService,
	entClient *ent.Client,
	rdb *redis.Client,
	opsMetricsCollector *service.OpsMetricsCollector,
	opsAggregation *service.OpsAggregationService,
	opsAlertEvaluator *service.OpsAlertEvaluatorService,
	opsCleanup *service.OpsCleanupService,
	opsScheduledReport *service.OpsScheduledReportService,
	opsSystemLogSink *service.OpsSystemLogSink,
	opsService *service.OpsService,
	settingService *service.SettingService,
	opsIngressReject *service.OpsIngressRejectAggregator,
	apiKeyService *service.APIKeyService,
	invalidAuthEdge service.InvalidAuthEdgeBlocker,
	authCacheInvalidationWorker *service.AuthCacheInvalidationWorker,
	schedulerSnapshot *service.SchedulerSnapshotService,
	tokenRefresh *service.TokenRefreshService,
	accountExpiry *service.AccountExpiryService,
	codexVersionSync *service.OpenAICodexVersionSyncService,
	proxyExpiry *service.ProxyExpiryService,
	proxyHealth *service.ProxyHealthService,
	subscriptionExpiry *service.SubscriptionExpiryService,
	usageCleanup *service.UsageCleanupService,
	idempotencyCleanup *service.IdempotencyCleanupService,
	supportChatRetention *service.SupportChatRetentionService,
	batchImageCleanup *service.BatchImageCleanupService,
	batchImageWorker *service.BatchImageWorkerRuntime,
	pricing *service.PricingService,
	emailQueue *service.EmailQueueService,
	billingCache *service.BillingCacheService,
	usageRecordWorkerPool *service.UsageRecordWorkerPool,
	balanceNotify *service.BalanceNotifyService,
	digestSessions *service.DigestSessionStore,
	usageBillingRepository service.UsageBillingRepository,
	_ *service.UsageBillingQueueRuntimeCoordinator,
	subscriptionService *service.SubscriptionService,
	oauth *service.OAuthService,
	openaiOAuth *service.OpenAIOAuthService,
	geminiOAuth *service.GeminiOAuthService,
	antigravityOAuth *service.AntigravityOAuthService,
	grokOAuth *service.GrokOAuthService,
	openAIGateway *service.OpenAIGatewayService,
	scheduledTestRunner *service.ScheduledTestRunnerService,
	accountInspection *service.AccountInspectionService,
	accountQuality *service.AccountQualityMonitoringService,
	oauthModelSync *service.OAuthModelSyncService,
	openAIUsageSync *service.OpenAIUsageSyncService,
	openAIAutoReset *openaiupstream.OpenAIQuotaAutoResetService,
	backupSvc *service.BackupService,
	paymentOrderExpiry *service.PaymentOrderExpiryService,
	channelMonitorRunner *service.ChannelMonitorRunner,
	adminNotifications *notifyapp.Service,
	modelPlazaHealth *service.ModelPlazaHealthService,
	quotaFlusher *service.UserPlatformQuotaUsageFlusher,
	upstreamBillingProbe *service.UpstreamBillingProbeService,
	ollamaCloudUsage *service.OllamaCloudUsageService,
	auditLog *service.AuditLogService,
	promptAudit *securityaudit.PromptService,
	contentModeration *service.ContentModerationService,
	concurrency *service.ConcurrencyService,
	userMessageQueue *service.UserMessageQueueService,
	dashboardAggregation *service.DashboardAggregationService,
	deferred *service.DeferredService,
	timingWheel *service.TimingWheelService,
	clusterRelease *service.ClusterReleaseService,
	cluster *service.ClusterService,
	clientIPResolver *clientip.Resolver,
	egressService *moduleegress.Service,
	migrationPanel *sitemigration.Panel,
) func() {
	return func() {
		if migrationPanel != nil {
			migrationPanel.Stop()
		}
		if openAIAutoReset != nil {
			openAIAutoReset.Stop()
		}
		if openAIUsageSync != nil {
			openAIUsageSync.Stop()
		}
		if channelService != nil {
			channelService.Stop()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		type cleanupStep struct {
			name string
			fn   func() error
		}

		// 应用层清理步骤可并行执行，基础设施资源（Redis/Ent）最后按顺序关闭。
		parallelSteps := []cleanupStep{
			{"BalanceNotifyService", func() error {
				if balanceNotify != nil {
					balanceNotify.Stop()
				}
				return nil
			}},
			{"DigestSessionStore", func() error {
				if digestSessions != nil {
					digestSessions.Close()
				}
				return nil
			}},
			{"IPv6EgressService", func() error {
				if egressService != nil {
					egressService.Stop()
				}
				return nil
			}},
			{"RequestPriorityAdmissionSettingsSync", func() error {
				if settingService != nil {
					settingService.StopRequestPriorityAdmissionSettingsSync()
				}
				return nil
			}},
			{"ClientIPResolver", func() error {
				if clientIPResolver != nil {
					clientIPResolver.Stop()
				}
				return nil
			}},
			{"OpsIngressRejectAggregator", func() error {
				if opsIngressReject != nil {
					opsIngressReject.Stop()
				}
				return nil
			}},
			{"AuthCacheInvalidationWorker", func() error {
				if authCacheInvalidationWorker != nil {
					authCacheInvalidationWorker.Stop()
				}
				return nil
			}},
			{"AuthCacheInvalidationSubscriber", func() error {
				if apiKeyService != nil {
					apiKeyService.StopAuthCacheInvalidationSubscriber()
				}
				return nil
			}},
			{"CloudflareIngressBlocker", func() error {
				if invalidAuthEdge != nil {
					invalidAuthEdge.Stop()
				}
				return nil
			}},
			{"OpsRuntimeSettingsRefresh", func() error {
				if opsService != nil {
					opsService.StopRuntimeSettingsRefresh()
				}
				return nil
			}},
			{"PromptAuditService", func() error {
				if promptAudit != nil {
					return promptAudit.Shutdown(ctx)
				}
				return nil
			}},
			{"ClusterReleaseService", func() error {
				if clusterRelease != nil {
					clusterRelease.Stop()
				}
				return nil
			}},
			{"ClusterHeartbeatService", func() error {
				if cluster != nil {
					cluster.Stop()
				}
				return nil
			}},
			{"ContentModerationService", func() error {
				if contentModeration != nil {
					contentModeration.Stop()
				}
				return nil
			}},
			{"ConcurrencyService", func() error {
				if concurrency != nil {
					concurrency.Stop()
				}
				return nil
			}},
			{"UserMessageQueueService", func() error {
				if userMessageQueue != nil {
					userMessageQueue.Stop()
				}
				return nil
			}},
			{"DashboardAggregationService", func() error {
				if dashboardAggregation != nil {
					dashboardAggregation.Stop()
				}
				return nil
			}},
			{"OpsScheduledReportService", func() error {
				if opsScheduledReport != nil {
					opsScheduledReport.Stop()
				}
				return nil
			}},
			{"OpsCleanupService", func() error {
				if opsCleanup != nil {
					opsCleanup.Stop()
				}
				return nil
			}},
			{"OpsSystemLogSink", func() error {
				if opsSystemLogSink != nil {
					opsSystemLogSink.Stop()
				}
				return nil
			}},
			{"AuditLogService", func() error {
				if auditLog != nil {
					auditLog.Stop()
				}
				return nil
			}},
			{"OpsAlertEvaluatorService", func() error {
				if opsAlertEvaluator != nil {
					opsAlertEvaluator.Stop()
				}
				return nil
			}},
			{"OpsAggregationService", func() error {
				if opsAggregation != nil {
					opsAggregation.Stop()
				}
				return nil
			}},
			{"OpsMetricsCollector", func() error {
				if opsMetricsCollector != nil {
					opsMetricsCollector.Stop()
				}
				return nil
			}},
			{"SchedulerSnapshotService", func() error {
				if schedulerSnapshot != nil {
					schedulerSnapshot.Stop()
				}
				return nil
			}},
			{"OpenAICodexVersionSyncService", func() error {
				if codexVersionSync != nil {
					codexVersionSync.Stop()
				}
				return nil
			}},
			{"UsageCleanupService", func() error {
				if usageCleanup != nil {
					usageCleanup.Stop()
				}
				return nil
			}},
			{"IdempotencyCleanupService", func() error {
				if idempotencyCleanup != nil {
					idempotencyCleanup.Stop()
				}
				return nil
			}},
			{"SupportChatRetentionService", func() error {
				if supportChatRetention != nil {
					supportChatRetention.Stop()
				}
				return nil
			}},
			{"BatchImageCleanupService", func() error {
				if batchImageCleanup != nil {
					batchImageCleanup.Stop()
				}
				return nil
			}},
			{"BatchImageWorkerRuntime", func() error {
				if batchImageWorker != nil {
					batchImageWorker.Stop()
				}
				return nil
			}},
			{"TokenRefreshService", func() error {
				tokenRefresh.Stop()
				return nil
			}},
			{"AccountExpiryService", func() error {
				accountExpiry.Stop()
				return nil
			}},
			{"ProxyExpiryService", func() error {
				proxyExpiry.Stop()
				return nil
			}},
			{"ProxyHealthService", func() error {
				if proxyHealth != nil {
					proxyHealth.Stop()
				}
				return nil
			}},
			{"SubscriptionExpiryService", func() error {
				subscriptionExpiry.Stop()
				return nil
			}},
			{"SubscriptionService", func() error {
				if subscriptionService != nil {
					subscriptionService.Stop()
				}
				return nil
			}},
			{"PricingService", func() error {
				pricing.Stop()
				return nil
			}},
			{"EmailQueueService", func() error {
				emailQueue.Stop()
				return nil
			}},
			{"OAuthService", func() error {
				oauth.Stop()
				return nil
			}},
			{"OpenAIOAuthService", func() error {
				openaiOAuth.Stop()
				return nil
			}},
			{"GeminiOAuthService", func() error {
				geminiOAuth.Stop()
				return nil
			}},
			{"AntigravityOAuthService", func() error {
				antigravityOAuth.Stop()
				return nil
			}},
			{"GrokOAuthService", func() error {
				if grokOAuth != nil {
					grokOAuth.Stop()
				}
				return nil
			}},
			{"OpenAIWSPool", func() error {
				if openAIGateway != nil {
					openAIGateway.CloseOpenAIWSPool()
				}
				return nil
			}},
			{"ScheduledTestRunnerService", func() error {
				if scheduledTestRunner != nil {
					scheduledTestRunner.Stop()
				}
				return nil
			}},
			{"AccountInspectionService", func() error {
				if accountInspection != nil {
					accountInspection.Stop()
				}
				return nil
			}},
			{"AccountQualityMonitoringService", func() error {
				if accountQuality != nil {
					accountQuality.Stop()
				}
				return nil
			}},
			{"OAuthModelSyncService", func() error {
				if oauthModelSync != nil {
					oauthModelSync.Stop()
				}
				return nil
			}},
			{"BackupService", func() error {
				if backupSvc != nil {
					backupSvc.Stop()
				}
				return nil
			}},
			{"PaymentOrderExpiryService", func() error {
				if paymentOrderExpiry != nil {
					paymentOrderExpiry.Stop()
				}
				return nil
			}},
			{"AdminNotifications", func() error {
				if adminNotifications != nil {
					adminNotifications.Stop()
				}
				return nil
			}},
			{"ChannelMonitorRunner", func() error {
				if channelMonitorRunner != nil {
					channelMonitorRunner.Stop()
				}
				return nil
			}},
			{"ModelPlazaHealthService", func() error {
				if modelPlazaHealth != nil {
					modelPlazaHealth.Stop()
				}
				return nil
			}},
			{"UserPlatformQuotaUsageFlusher", func() error {
				if quotaFlusher != nil {
					quotaFlusher.Stop()
				}
				return nil
			}},
			{"UpstreamBillingProbeService", func() error {
				if upstreamBillingProbe != nil {
					upstreamBillingProbe.Stop()
				}
				return nil
			}},
			{"OllamaCloudUsageService", func() error {
				if ollamaCloudUsage != nil {
					ollamaCloudUsage.Stop()
				}
				return nil
			}},
		}

		// Preserve the producer -> durable queue -> cache dependency order. Usage
		// tasks must finish their PostgreSQL enqueue before billing consumers stop.
		billingSteps := []cleanupStep{
			{"UsageRecordWorkerPool", func() error {
				if usageRecordWorkerPool != nil {
					usageRecordWorkerPool.Stop()
				}
				return nil
			}},
			{"UsageBillingRepository", func() error {
				if lifecycle, ok := usageBillingRepository.(interface{ Stop() }); ok {
					lifecycle.Stop()
				}
				return nil
			}},
			{"BillingCacheService", func() error {
				billingCache.Stop()
				return nil
			}},
		}

		timingWheelSteps := []cleanupStep{
			{"DeferredService", func() error {
				if deferred != nil {
					deferred.Stop()
				}
				return nil
			}},
			{"TimingWheelService", func() error {
				if timingWheel != nil {
					timingWheel.Stop()
				}
				return nil
			}},
		}

		infraSteps := []cleanupStep{
			{"Redis", func() error {
				if rdb == nil {
					return nil
				}
				return rdb.Close()
			}},
			{"Ent", func() error {
				if entClient == nil {
					return nil
				}
				return entClient.Close()
			}},
		}

		runParallel := func(steps []cleanupStep) {
			var wg sync.WaitGroup
			for i := range steps {
				step := steps[i]
				wg.Add(1)
				go func() {
					defer wg.Done()
					if err := step.fn(); err != nil {
						log.Printf("[Cleanup] %s failed: %v", step.name, err)
						return
					}
					log.Printf("[Cleanup] %s succeeded", step.name)
				}()
			}
			wg.Wait()
		}

		runSequential := func(steps []cleanupStep) {
			for i := range steps {
				step := steps[i]
				if err := step.fn(); err != nil {
					log.Printf("[Cleanup] %s failed: %v", step.name, err)
					continue
				}
				log.Printf("[Cleanup] %s succeeded", step.name)
			}
		}

		runParallel(parallelSteps)
		runSequential(timingWheelSteps)
		runSequential(billingSteps)
		runSequential(infraSteps)

		// Check if context timed out
		select {
		case <-ctx.Done():
			log.Printf("[Cleanup] Warning: cleanup timed out after 10 seconds")
		default:
			log.Printf("[Cleanup] All cleanup steps completed")
		}
	}
}
