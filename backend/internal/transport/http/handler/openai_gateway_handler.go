package handler

import (
	"context"
	"errors"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/content"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/securityaudit"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"

	"github.com/gin-gonic/gin"
)

// OpenAIGatewayHandler handles OpenAI API gateway requests
type OpenAIGatewayHandler struct {
	compositeResolver          *approuting.CompositeRouteResolver
	gatewayService             *gatewaycore.OpenAIGatewayService
	billingCacheService        *appbilling.BillingCacheService
	apiKeyService              *identity.APIKeyService
	usageRecordWorkerPool      *appbilling.UsageRecordWorkerPool
	errorPassthroughService    *errorpolicy.ErrorPassthroughService
	contentModerationService   *content.ContentModerationService
	securityAuditCoordinator   *securityaudit.Coordinator
	grokMediaEligibilityProber grokMediaEligibilityProber
	opsService                 *ops.OpsService
	concurrencyHelper          *ConcurrencyHelper
	imageLimiter               *imageConcurrencyLimiter
	alphaSearchLimiter         *alphaSearchLimiter
	maxAccountSwitches         int
	cfg                        *config.Config
}

type grokMediaEligibilityProber interface {
	ProbeMediaEligibility(ctx context.Context, accountID int64) (bool, string, error)
}

const maxOpenAIFirstOutputTimeoutSwitches = 1

func openAIForwardSucceededForScheduling(result *domain.OpenAIForwardResult) bool {
	return result.SucceededForScheduling()
}

func openAIFirstTokenForTTFT(result *domain.OpenAIForwardResult, imageIntent bool) *int {
	if result == nil || imageIntent || result.ImageCount > 0 {
		return nil
	}
	return result.FirstTokenMs
}
func resolveOpenAIMessagesDispatchMappedModel(apiKey *domain.APIKey, requestedModel string) string {
	if apiKey == nil || apiKey.Group == nil {
		return ""
	}
	return strings.TrimSpace(apiKey.Group.ResolveMessagesDispatchModel(requestedModel))
}

func resolveOpenAIMessagesDispatchMappedModelForContext(c *gin.Context, apiKey *domain.APIKey, requestedModel string) string {
	if apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != domain.PlatformComposite || c == nil || c.Request == nil {
		return resolveOpenAIMessagesDispatchMappedModel(apiKey, requestedModel)
	}
	target, ok := approuting.ResolvedTargetPlatformFromContext(c.Request.Context())
	if !ok {
		return resolveOpenAIMessagesDispatchMappedModel(apiKey, requestedModel)
	}
	// Composite target routing owns the provider-specific model identity. Do not
	// feed OpenAI defaults into Grok/CN scheduling, which would select the wrong
	// account pool and add avoidable candidate scans.
	switch {
	case target == domain.PlatformGrok:
		return (&domain.Group{Platform: domain.PlatformGrok}).ResolveMessagesDispatchModel(requestedModel)
	case isMultiProtocolAPIKeyPlatform(target):
		return ""
	default:
		return resolveOpenAIMessagesDispatchMappedModel(apiKey, requestedModel)
	}
}

func isMultiProtocolAPIKeyPlatform(platform string) bool {
	return domain.IsMultiProtocolAPIKeyProvider(strings.ToLower(strings.TrimSpace(platform)))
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
	gatewaycore.SetOpenAIImageIntentHint(c, imageIntent)
}

func openAIResponsesRequiredCapability(
	imageIntent bool,
	requestPlatform string,
	requestedModel string,
	channelMapped bool,
	mappedModel string,
) domain.OpenAIEndpointCapability {
	if !imageIntent || requestPlatform != domain.PlatformOpenAI {
		return domain.OpenAIEndpointCapabilityChatCompletions
	}
	effectiveModel := strings.TrimSpace(requestedModel)
	if channelMapped {
		effectiveModel = strings.TrimSpace(mappedModel)
	}
	if domain.IsGPTImageGenerationModel(effectiveModel) {
		return domain.OpenAIEndpointCapabilityResponsesOrForcedImageAPI
	}
	return domain.OpenAIEndpointCapabilityResponses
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
) domain.OpenAIEndpointCapability {
	if needsResponses && requestPlatform == domain.PlatformOpenAI {
		return domain.OpenAIEndpointCapabilityResponses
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
	return gatewaycore.WithRequestedReasoningEffort(base, gatewaycore.RequestedReasoningEffortFromContext(parent))
}

func wrapUsageRecordTaskContext(parent context.Context, task appbilling.UsageRecordTask) appbilling.UsageRecordTask {
	if task == nil {
		return nil
	}
	requestContext := usageRecordContext(parent, context.Background())
	return func(ctx context.Context) {
		task(usageRecordContext(requestContext, ctx))
	}
}

func openAICompatibleRequestPlatform(ctx context.Context, apiKey *domain.APIKey) string {
	if platform, ok := approuting.ResolvedTargetPlatformFromContext(ctx); ok {
		if platform == domain.PlatformGrok || domain.IsMultiProtocolAPIKeyProvider(platform) {
			return platform
		}
		return domain.PlatformOpenAI
	}
	if apiKey != nil && apiKey.Group != nil &&
		(apiKey.Group.Platform == domain.PlatformGrok || domain.IsMultiProtocolAPIKeyProvider(apiKey.Group.Platform)) {
		return apiKey.Group.Platform
	}
	return domain.PlatformOpenAI
}

func allowOpenAICompatibleMessagesDispatch(c *gin.Context, apiKey *domain.APIKey) bool {
	if apiKey == nil || apiKey.Group == nil {
		return true
	}
	if apiKey.Group.Platform == domain.PlatformGrok || domain.IsMultiProtocolAPIKeyProvider(apiKey.Group.Platform) {
		return true
	}
	// Composite routes resolve the target platform before the handler runs.
	// Grok Messages dispatch is an inherent capability of that target; OpenAI
	// targets continue to honor the composite group's explicit opt-in.
	if apiKey.Group.Platform == domain.PlatformComposite {
		if _, pool := compositeAccountPoolCandidates(c); pool {
			return true // selected OpenAI accounts enforce the opt-in per attempt
		}
		if c != nil && c.Request != nil {
			if target, ok := approuting.ResolvedTargetPlatformFromContext(c.Request.Context()); ok && (target == domain.PlatformGrok || isMultiProtocolAPIKeyPlatform(target)) {
				return true
			}
		}
	}
	return apiKey.Group.AllowMessagesDispatch
}

func openAICompatibleTextTargetAllowed(c *gin.Context, apiKey *domain.APIKey, model string) bool {
	return compositeTargetPlatformAllowed(c, apiKey, model,
		domain.PlatformOpenAI, domain.PlatformGrok,
		domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax,
		domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline,
		domain.PlatformOllamaCloud,
	)
}

// NewOpenAIGatewayHandler creates a new OpenAIGatewayHandler
func NewOpenAIGatewayHandler(
	gatewayService *gatewaycore.OpenAIGatewayService,
	concurrencyService *appscheduler.ConcurrencyService,
	billingCacheService *appbilling.BillingCacheService,
	apiKeyService *identity.APIKeyService,
	usageRecordWorkerPool *appbilling.UsageRecordWorkerPool,
	errorPassthroughService *errorpolicy.ErrorPassthroughService,
	contentModerationService *content.ContentModerationService,
	opsService *ops.OpsService,
	cfg *config.Config,
) *OpenAIGatewayHandler {
	pingInterval := defaultPingInterval
	maxAccountSwitches := 3
	var alphaSearchLimiter *alphaSearchLimiter
	if cfg != nil {
		alphaSearchLimiter = newAlphaSearchLimiter(cfg.Gateway.AlphaSearch)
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
		alphaSearchLimiter:       alphaSearchLimiter,
		maxAccountSwitches:       maxAccountSwitches,
		cfg:                      cfg,
	}
	if opsService != nil {
		opsService.SetImageConcurrencySnapshotProvider(h.imageLimiter.Snapshot)
	}
	return h
}

func skipOpenAIHTTPAccountReport(c *gin.Context, err error) bool {
	var fast *gatewaycore.OpenAIFastBlockedError
	return err != nil && (ops.IsClientRequestError(c) || ops.HasOpsClientBusinessLimited(c) || openaivideo.IsAccountNeutralError(err) || gatewaycore.IsReasoningEffortPolicyDenied(err) || errors.As(err, &fast))
}
