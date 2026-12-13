package handler

import (
	"sync/atomic"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/content"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/securityaudit"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

const gatewayCompatibilityMetricsLogInterval = 1024

var gatewayCompatibilityMetricsLogCounter atomic.Uint64

// GatewayHandler handles API gateway requests
type GatewayHandler struct {
	openAIHandler             *OpenAIGatewayHandler
	gatewayService            *gatewaycore.GatewayService
	openAIGatewayService      *gatewaycore.OpenAIGatewayService
	geminiCompatService       *geminiupstream.GeminiMessagesCompatService
	antigravityGatewayService *antigravityupstream.AntigravityGatewayService
	userService               *identity.UserService
	billingCacheService       *appbilling.BillingCacheService
	usageService              *appbilling.UsageService
	apiKeyService             *identity.APIKeyService
	usageRecordWorkerPool     *appbilling.UsageRecordWorkerPool
	errorPassthroughService   *errorpolicy.ErrorPassthroughService
	contentModerationService  *content.ContentModerationService
	securityAuditCoordinator  *securityaudit.Coordinator
	concurrencyHelper         *ConcurrencyHelper
	userMsgQueueHelper        *UserMsgQueueHelper
	maxAccountSwitches        int
	maxAccountSwitchesGemini  int
	cfg                       *config.Config
	settingService            *appsettings.SettingService

	// geminiCachedContentService serves Gemini explicit context caches (nil = disabled).
	geminiCachedContentService *geminiupstream.GeminiCachedContentService
}

// NewGatewayHandler creates a new GatewayHandler
func NewGatewayHandler(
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
) *GatewayHandler {
	pingInterval := defaultPingInterval
	maxAccountSwitches := 10
	maxAccountSwitchesGemini := 3
	if cfg != nil {
		pingInterval = time.Duration(cfg.Concurrency.PingInterval) * time.Second
		if cfg.Gateway.MaxAccountSwitches > 0 {
			maxAccountSwitches = cfg.Gateway.MaxAccountSwitches
		}
		if cfg.Gateway.MaxAccountSwitchesGemini > 0 {
			maxAccountSwitchesGemini = cfg.Gateway.MaxAccountSwitchesGemini
		}
	}

	// 初始化用户消息串行队列 helper
	var umqHelper *UserMsgQueueHelper
	if userMsgQueueService != nil && cfg != nil {
		umqHelper = NewUserMsgQueueHelper(userMsgQueueService, SSEPingFormatClaude, pingInterval)
	}

	return &GatewayHandler{
		gatewayService:            gatewayService,
		openAIGatewayService:      openAIGatewayService,
		geminiCompatService:       geminiCompatService,
		antigravityGatewayService: antigravityGatewayService,
		userService:               userService,
		billingCacheService:       billingCacheService,
		usageService:              usageService,
		apiKeyService:             apiKeyService,
		usageRecordWorkerPool:     usageRecordWorkerPool,
		errorPassthroughService:   errorPassthroughService,
		contentModerationService:  contentModerationService,
		concurrencyHelper:         NewConcurrencyHelper(concurrencyService, SSEPingFormatClaude, pingInterval),
		userMsgQueueHelper:        umqHelper,
		maxAccountSwitches:        maxAccountSwitches,
		maxAccountSwitchesGemini:  maxAccountSwitchesGemini,
		cfg:                       cfg,
		settingService:            settingService,
	}
}
