package handler

import (
	"context"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/securityaudit"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"

	"github.com/gin-gonic/gin"
)

// OpenAIGatewayHandler handles OpenAI API gateway requests
type OpenAIGatewayHandler struct {
	compositeResolver          *service.CompositeRouteResolver
	gatewayService             *service.OpenAIGatewayService
	billingCacheService        *service.BillingCacheService
	apiKeyService              *service.APIKeyService
	usageRecordWorkerPool      *service.UsageRecordWorkerPool
	errorPassthroughService    *service.ErrorPassthroughService
	contentModerationService   *service.ContentModerationService
	securityAuditCoordinator   *securityaudit.Coordinator
	grokMediaEligibilityProber grokMediaEligibilityProber
	opsService                 *service.OpsService
	concurrencyHelper          *ConcurrencyHelper
	imageLimiter               *imageConcurrencyLimiter
	maxAccountSwitches         int
	cfg                        *config.Config
}

type grokMediaEligibilityProber interface {
	ProbeMediaEligibility(ctx context.Context, accountID int64) (bool, string, error)
}

const maxOpenAIFirstOutputTimeoutSwitches = 1

func openAIForwardSucceededForScheduling(result *service.OpenAIForwardResult) bool {
	return result.SucceededForScheduling()
}

func openAIFirstTokenForTTFT(result *service.OpenAIForwardResult, imageIntent bool) *int {
	if result == nil || imageIntent || result.ImageCount > 0 {
		return nil
	}
	return result.FirstTokenMs
}
func resolveOpenAIMessagesDispatchMappedModel(apiKey *service.APIKey, requestedModel string) string {
	if apiKey == nil || apiKey.Group == nil {
		return ""
	}
	return strings.TrimSpace(apiKey.Group.ResolveMessagesDispatchModel(requestedModel))
}

func resolveOpenAIMessagesDispatchMappedModelForContext(c *gin.Context, apiKey *service.APIKey, requestedModel string) string {
	if apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != service.PlatformComposite || c == nil || c.Request == nil {
		return resolveOpenAIMessagesDispatchMappedModel(apiKey, requestedModel)
	}
	target, ok := service.ResolvedTargetPlatformFromContext(c.Request.Context())
	if !ok {
		return resolveOpenAIMessagesDispatchMappedModel(apiKey, requestedModel)
	}
	// Composite target routing owns the provider-specific model identity. Do not
	// feed OpenAI defaults into Grok/CN scheduling, which would select the wrong
	// account pool and add avoidable candidate scans.
	switch {
	case target == service.PlatformGrok:
		return (&service.Group{Platform: service.PlatformGrok}).ResolveMessagesDispatchModel(requestedModel)
	case isMultiProtocolAPIKeyPlatform(target):
		return ""
	default:
		return resolveOpenAIMessagesDispatchMappedModel(apiKey, requestedModel)
	}
}

func isMultiProtocolAPIKeyPlatform(platform string) bool {
	return service.IsMultiProtocolAPIKeyProvider(strings.ToLower(strings.TrimSpace(platform)))
}

type openAIModelBodyReplaceFunc func([]byte, string) []byte

func openAIModelMappedBody(body []byte, mapped bool, mappedModel string, replace openAIModelBodyReplaceFunc) []byte {
	if !mapped || replace == nil {
		return body
	}
	return replace(body, mappedModel)
}

func seedOpenAIForwardImageIntentHint(c *gin.Context, channelMapped bool, imageIntent bool) {
	if channelMapped {
		// 渠道映射改变了规范请求，保持 unknown，由 Forward 按映射后的 model/body 初始化。
		return
	}
	service.SetOpenAIImageIntentHint(c, imageIntent)
}

func openAIResponsesRequiredCapability(
	imageIntent bool,
	requestPlatform string,
	requestedModel string,
	channelMapped bool,
	mappedModel string,
) service.OpenAIEndpointCapability {
	if !imageIntent || requestPlatform != service.PlatformOpenAI {
		return service.OpenAIEndpointCapabilityChatCompletions
	}
	effectiveModel := strings.TrimSpace(requestedModel)
	if channelMapped {
		effectiveModel = strings.TrimSpace(mappedModel)
	}
	if service.IsGPTImageGenerationModel(effectiveModel) {
		return service.OpenAIEndpointCapabilityResponsesOrForcedImageAPI
	}
	return service.OpenAIEndpointCapabilityResponses
}

// openAIResponsesRequiredCapabilityForRequest extends the image capability
// decision to protocol shapes that must stay on the Responses endpoint.
func openAIResponsesRequiredCapabilityForRequest(
	imageIntent bool,
	needsResponses bool,
	requestPlatform string,
	requestedModel string,
	channelMapped bool,
	mappedModel string,
) service.OpenAIEndpointCapability {
	if needsResponses && requestPlatform == service.PlatformOpenAI {
		return service.OpenAIEndpointCapabilityResponses
	}
	return openAIResponsesRequiredCapability(
		imageIntent,
		requestPlatform,
		requestedModel,
		channelMapped,
		mappedModel,
	)
}

func newOpenAIModelMappedBodyCache(body []byte, replace openAIModelBodyReplaceFunc) func(bool, string) []byte {
	replacedBodies := make(map[string][]byte)
	return func(mapped bool, mappedModel string) []byte {
		if !mapped {
			return body
		}
		if cachedBody, ok := replacedBodies[mappedModel]; ok {
			return cachedBody
		}
		replacedBody := openAIModelMappedBody(body, true, mappedModel, replace)
		replacedBodies[mappedModel] = replacedBody
		return replacedBody
	}
}

func usageRecordContext(parent context.Context, base context.Context) context.Context {
	if base == nil {
		base = context.Background()
	}
	if parent == nil {
		return base
	}
	if clientRequestID, _ := parent.Value(ctxkey.ClientRequestID).(string); strings.TrimSpace(clientRequestID) != "" {
		base = context.WithValue(base, ctxkey.ClientRequestID, strings.TrimSpace(clientRequestID))
	}
	if requestID, _ := parent.Value(ctxkey.RequestID).(string); strings.TrimSpace(requestID) != "" {
		base = context.WithValue(base, ctxkey.RequestID, strings.TrimSpace(requestID))
	}
	if requestID, _ := parent.Value(ctxkey.UsageBillingRequestID).(string); strings.TrimSpace(requestID) != "" {
		base = context.WithValue(base, ctxkey.UsageBillingRequestID, strings.TrimSpace(requestID))
	}
	return service.WithRequestedReasoningEffort(base, service.RequestedReasoningEffortFromContext(parent))
}

func wrapUsageRecordTaskContext(parent context.Context, task service.UsageRecordTask) service.UsageRecordTask {
	if task == nil {
		return nil
	}
	requestContext := usageRecordContext(parent, context.Background())
	return func(ctx context.Context) {
		task(usageRecordContext(requestContext, ctx))
	}
}

func openAICompatibleRequestPlatform(ctx context.Context, apiKey *service.APIKey) string {
	if platform, ok := service.ResolvedTargetPlatformFromContext(ctx); ok {
		if platform == service.PlatformGrok || service.IsMultiProtocolAPIKeyProvider(platform) {
			return platform
		}
		return service.PlatformOpenAI
	}
	if apiKey != nil && apiKey.Group != nil &&
		(apiKey.Group.Platform == service.PlatformGrok || service.IsMultiProtocolAPIKeyProvider(apiKey.Group.Platform)) {
		return apiKey.Group.Platform
	}
	return service.PlatformOpenAI
}

func allowOpenAICompatibleMessagesDispatch(c *gin.Context, apiKey *service.APIKey) bool {
	if apiKey == nil || apiKey.Group == nil {
		return true
	}
	if apiKey.Group.Platform == service.PlatformGrok || service.IsMultiProtocolAPIKeyProvider(apiKey.Group.Platform) {
		return true
	}
	// Composite routes resolve the target platform before the handler runs.
	// Grok Messages dispatch is an inherent capability of that target; OpenAI
	// targets continue to honor the composite group's explicit opt-in.
	if apiKey.Group.Platform == service.PlatformComposite {
		if _, pool := compositeAccountPoolCandidates(c); pool {
			return true // selected OpenAI accounts enforce the opt-in per attempt
		}
		if c != nil && c.Request != nil {
			if target, ok := service.ResolvedTargetPlatformFromContext(c.Request.Context()); ok && (target == service.PlatformGrok || isMultiProtocolAPIKeyPlatform(target)) {
				return true
			}
		}
	}
	return apiKey.Group.AllowMessagesDispatch
}

func openAICompatibleTextTargetAllowed(c *gin.Context, apiKey *service.APIKey, model string) bool {
	return compositeTargetPlatformAllowed(c, apiKey, model,
		service.PlatformOpenAI, service.PlatformGrok,
		service.PlatformKimi, service.PlatformZhipu, service.PlatformDeepseek, service.PlatformMiniMax,
		service.PlatformOpenCodeGo, service.PlatformCommandCode, service.PlatformCline,
		service.PlatformOllamaCloud,
	)
}

// NewOpenAIGatewayHandler creates a new OpenAIGatewayHandler
func NewOpenAIGatewayHandler(
	gatewayService *service.OpenAIGatewayService,
	concurrencyService *service.ConcurrencyService,
	billingCacheService *service.BillingCacheService,
	apiKeyService *service.APIKeyService,
	usageRecordWorkerPool *service.UsageRecordWorkerPool,
	errorPassthroughService *service.ErrorPassthroughService,
	contentModerationService *service.ContentModerationService,
	opsService *service.OpsService,
	cfg *config.Config,
) *OpenAIGatewayHandler {
	pingInterval := defaultPingInterval
	maxAccountSwitches := 3
	if cfg != nil {
		pingInterval = time.Duration(cfg.Concurrency.PingInterval) * time.Second
		if cfg.Gateway.MaxAccountSwitches > 0 {
			maxAccountSwitches = cfg.Gateway.MaxAccountSwitches
		}
	}
	h := &OpenAIGatewayHandler{
		gatewayService:           gatewayService,
		billingCacheService:      billingCacheService,
		apiKeyService:            apiKeyService,
		usageRecordWorkerPool:    usageRecordWorkerPool,
		errorPassthroughService:  errorPassthroughService,
		contentModerationService: contentModerationService,
		opsService:               opsService,
		concurrencyHelper:        NewConcurrencyHelper(concurrencyService, SSEPingFormatComment, pingInterval),
		imageLimiter:             &imageConcurrencyLimiter{},
		maxAccountSwitches:       maxAccountSwitches,
		cfg:                      cfg,
	}
	if opsService != nil {
		opsService.SetImageConcurrencySnapshotProvider(h.imageLimiter.Snapshot)
	}
	return h
}
