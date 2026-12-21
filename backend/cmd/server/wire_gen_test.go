package main

import (
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler"

	"github.com/stretchr/testify/require"
)

func TestProvideServiceBuildInfo(t *testing.T) {
	in := handler.BuildInfo{
		Version:   "v-test",
		BuildType: "release",
	}
	out := provideServiceBuildInfo(in)
	require.Equal(t, in.Version, out.Version)
	require.Equal(t, in.BuildType, out.BuildType)
}

func TestProvideCleanup_WithMinimalDependencies_NoPanic(t *testing.T) {
	cfg := &config.Config{}

	oauthSvc := service.NewOAuthService(nil, nil)
	openAIOAuthSvc := service.NewOpenAIOAuthService(nil, nil)
	geminiOAuthSvc := service.NewGeminiOAuthService(nil, nil, nil, nil, cfg)
	antigravityOAuthSvc := service.NewAntigravityOAuthService(nil)

	tokenRefreshSvc := service.NewTokenRefreshService(
		nil,
		oauthSvc,
		openAIOAuthSvc,
		geminiOAuthSvc,
		antigravityOAuthSvc,
		nil,
		nil,
		cfg,
		nil,
	)
	accountExpirySvc := service.NewAccountExpiryService(nil, time.Second)
	proxyExpirySvc := service.NewProxyExpiryService(nil, time.Second)
	proxyHealthSvc := service.NewProxyHealthService(nil, nil, nil)
	subscriptionExpirySvc := service.NewSubscriptionExpiryService(nil, time.Second)
	pricingSvc := service.NewPricingService(cfg, nil)
	emailQueueSvc := service.NewEmailQueueService(nil, 1)
	billingCacheSvc := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	idempotencyCleanupSvc := service.NewIdempotencyCleanupService(nil, cfg)
	schedulerSnapshotSvc := service.NewSchedulerSnapshotService(nil, nil, nil, nil, cfg)
	opsSystemLogSinkSvc := service.NewOpsSystemLogSink(nil)
	timingWheelSvc, err := service.NewTimingWheelService()
	require.NoError(t, err)
	deferredSvc := service.NewDeferredService(nil, timingWheelSvc, time.Second)
	contentModerationSvc := service.NewContentModerationService(nil, nil, nil, nil, nil, nil, nil)
	concurrencySvc := service.NewConcurrencyService(nil)
	userMessageQueueSvc := service.NewUserMessageQueueService(nil, nil, nil)

	cleanup := provideCleanup(
		nil, // channelService
		nil, // entClient
		nil, // redis
		&service.OpsMetricsCollector{},
		&service.OpsAggregationService{},
		&service.OpsAlertEvaluatorService{},
		&service.OpsCleanupService{},
		&service.OpsScheduledReportService{},
		opsSystemLogSinkSvc,
		nil, // opsService
		nil, // settingService
		nil, // opsIngressRejectAggregator
		nil, // apiKeyService
		nil, // invalidAuthEdge
		nil, // authCacheInvalidationWorker
		schedulerSnapshotSvc,
		tokenRefreshSvc,
		accountExpirySvc,
		nil, // codexVersionSync
		proxyExpirySvc,
		proxyHealthSvc,
		subscriptionExpirySvc,
		&service.UsageCleanupService{},
		idempotencyCleanupSvc,
		nil, // supportChatRetention
		&service.BatchImageCleanupService{},
		nil, // batchImageWorker
		pricingSvc,
		emailQueueSvc,
		billingCacheSvc,
		&service.UsageRecordWorkerPool{},
		nil, // balanceNotify
		nil, // digestSessions
		nil, // usageBillingRepository
		nil, // usageBillingQueueRuntimeCoordinator
		&service.SubscriptionService{},
		oauthSvc,
		openAIOAuthSvc,
		geminiOAuthSvc,
		antigravityOAuthSvc,
		nil, // grokOAuth
		nil, // openAIGateway
		nil, // scheduledTestRunner
		nil, // accountInspection
		nil, // accountQuality
		nil, // oauthModelSync
		nil, // openAIUsageSync
		nil, // openAIAutoReset
		nil, // backupSvc
		nil, // paymentOrderExpiry
		nil, // channelMonitorRunner
		nil, // adminNotifications
		nil, // modelPlazaHealth
		nil, // quotaFlusher
		nil, // upstreamBillingProbe
		nil, // ollamaCloudUsage
		nil, // auditLog
		nil, // promptAudit
		contentModerationSvc,
		concurrencySvc,
		userMessageQueueSvc,
		&service.DashboardAggregationService{},
		deferredSvc,
		timingWheelSvc,
		nil, // clusterRelease
		nil, // cluster
		nil, // clientIPResolver
		nil, // egressService
		nil, // migrationPanel
	)

	require.NotPanics(t, func() {
		cleanup.Cleanup()
	})
}
