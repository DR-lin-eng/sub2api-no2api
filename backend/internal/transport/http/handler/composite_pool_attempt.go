package handler

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type compositePoolAttemptPolicyFailure struct {
	QuotaErr                  error
	ChannelRestricted         bool
	AccountChannelRestricted  bool
	MessagesDispatchForbidden bool
}

func (f compositePoolAttemptPolicyFailure) denied() bool {
	return f.QuotaErr != nil || f.ChannelRestricted || f.MessagesDispatchForbidden
}

func (f compositePoolAttemptPolicyFailure) priority() int {
	switch {
	case f.QuotaErr != nil:
		return 3
	case f.MessagesDispatchForbidden:
		return 2
	case f.ChannelRestricted:
		return 1
	}
	return 0
}

// An earlier channel denial cannot turn an unrelated capacity failure on
// the remaining platforms into a 404, or mask a real upstream failure.
func (d *compositePoolPlatformDenials) terminal(ctx context.Context, selectionErr error, upstream *domain.UpstreamFailoverError) bool {
	if upstream != nil || !d.last.denied() {
		return false
	}
	if d.last.priority() > 1 || errors.Is(selectionErr, domain.ErrChannelModelRestricted) {
		return true
	}
	platforms := routing.CompositeCandidatePlatformsFromContext(ctx)
	if len(platforms) == 0 {
		return false
	}
	for _, platform := range platforms {
		if _, denied := d.denied[platform]; !denied && !routing.CompositePoolPlatformDenied(ctx, platform) {
			return false
		}
	}
	return true
}

func (f compositePoolAttemptPolicyFailure) deniesPlatform() bool {
	return f.QuotaErr != nil || f.MessagesDispatchForbidden || (f.ChannelRestricted && !f.AccountChannelRestricted)
}

type compositePoolPlatformDenials struct {
	denied map[string]struct{}
	last   compositePoolAttemptPolicyFailure
}

func newCompositePoolPlatformDenials() *compositePoolPlatformDenials {
	return &compositePoolPlatformDenials{denied: make(map[string]struct{})}
}

func (d *compositePoolPlatformDenials) context(ctx context.Context) context.Context {
	if len(d.denied) == 0 {
		return ctx
	}
	platforms := make([]string, 0, len(d.denied))
	for platform := range d.denied {
		platforms = append(platforms, platform)
	}
	sort.Strings(platforms)
	return routing.WithCompositePoolDeniedPlatforms(ctx, platforms)
}

func (d *compositePoolPlatformDenials) reject(account *domain.Account, failure compositePoolAttemptPolicyFailure) {
	if failure.priority() > d.last.priority() {
		d.last = failure
	}
	if account != nil && failure.deniesPlatform() {
		d.denied[account.Platform] = struct{}{}
	}
}

func compositePoolAttemptPolicyApplies(c *gin.Context, key *domain.APIKey) bool {
	return c != nil && c.Request != nil && key != nil && key.Group != nil && key.Group.Platform == domain.PlatformComposite && routing.CompositePoolActive(c.Request.Context())
}

func compositePoolAttemptContext(base context.Context, account *domain.Account) context.Context {
	if routing.CompositePoolActive(base) && account != nil {
		return routing.WithResolvedTargetPlatform(base, account.Platform)
	}
	return base
}

type compositePoolAttemptPolicy struct {
	AttemptCtx context.Context
	Mapping    appbilling.ChannelMappingResult
	Failure    compositePoolAttemptPolicyFailure
}

func evaluateCompositePoolAttemptPolicy(base context.Context, billing *appbilling.BillingCacheService, gateway *gatewaycore.OpenAIGatewayService, key *domain.APIKey, subscription *domain.UserSubscription, account *domain.Account, model string, compact bool) compositePoolAttemptPolicy {
	return evaluateCompositePoolAttemptPolicyForBillingGroup(base, billing, gateway, key, key, subscription, account, model, compact)
}

func evaluateCompositePoolAttemptPolicyForBillingGroup(base context.Context, billing *appbilling.BillingCacheService, gateway *gatewaycore.OpenAIGatewayService, key, schedulingKey *domain.APIKey, subscription *domain.UserSubscription, account *domain.Account, model string, compact bool) compositePoolAttemptPolicy {

	result := compositePoolAttemptPolicy{AttemptCtx: compositePoolAttemptContext(base, account)}
	if !routing.CompositePoolActive(base) || account == nil || key == nil {
		return result
	}
	if billing != nil {
		result.Failure.QuotaErr = billing.CheckUserPlatformQuotaEligibilityForRequest(result.AttemptCtx, key.User, key.Group, subscription, account.Platform)
	}
	if gateway != nil {
		result.Mapping = gateway.CompositePoolAttemptChannelMapping(result.AttemptCtx, schedulingKey.GroupID, model)
		result.Failure.ChannelRestricted, result.Failure.AccountChannelRestricted = gateway.CompositePoolAttemptChannelRestriction(result.AttemptCtx, schedulingKey.GroupID, account, model, compact)
	}
	return result
}

func respondCompositePoolAttemptPolicyFailure(c *gin.Context, failure compositePoolAttemptPolicyFailure, write func(*gin.Context, int, string, string)) {
	if failure.QuotaErr != nil {
		status, code, message, retryAfter := billingErrorDetails(failure.QuotaErr)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		write(c, status, code, message)
	} else if failure.MessagesDispatchForbidden {
		write(c, http.StatusForbidden, "permission_error", "This group does not allow /v1/messages dispatch")
	} else if failure.ChannelRestricted {
		cls := classifyChannelRestriction(c, "")
		write(c, cls.Status, cls.ErrType, cls.Message)
	} else {
		write(c, http.StatusServiceUnavailable, "api_error", "Service temporarily unavailable")
	}
}

func compositePoolAccountDelegatesToOpenAI(account *domain.Account) bool {
	if account == nil {
		return false
	}
	switch account.Platform {
	case domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformAntigravity:
		return false
	}
	return account.RequiresOpenAIProtocolChain() || (!account.IsAnthropicProtocol() && !account.IsAdaptiveAPIProtocol())
}

func compositePoolAccountDelegatesResponsesToOpenAI(account *domain.Account) bool {
	return account != nil && (compositePoolAccountDelegatesToOpenAI(account) || account.UsesNativeCNResponses())
}

func compositePoolAccountDelegatesChatCompletionsToOpenAI(account *domain.Account) bool {
	return account != nil && account.IsOpenAICompatible() && !account.IsAnthropicProtocol()
}

func adaptOpenAIForwardResultToForwardResult(src *domain.OpenAIForwardResult) *domain.ForwardResult {
	if src == nil {
		return nil
	}
	// This adapter is for retry/metrics only. Billing uses the original result.
	return &domain.ForwardResult{
		RequestID: src.RequestID, ResponseHeaders: src.ResponseHeaders,
		Usage: domain.ClaudeUsage{InputTokens: src.Usage.InputTokens, OutputTokens: src.Usage.OutputTokens, CacheCreationInputTokens: src.Usage.CacheCreationInputTokens, CacheReadInputTokens: src.Usage.CacheReadInputTokens, ImageOutputTokens: src.Usage.ImageOutputTokens},
		Model: src.Model, UpstreamModel: src.UpstreamModel, UpstreamResponseModel: src.UpstreamResponseModel, UpstreamResponseModelConflict: src.UpstreamResponseModelConflict,
		Stream: src.Stream, Duration: src.Duration, FirstTokenMs: src.FirstTokenMs, ClientDisconnect: src.ClientDisconnect, ReasoningEffort: src.ReasoningEffort, ServiceTier: src.ServiceTier,
		ImageCount: src.ImageCount, ImageSize: src.ImageSize, ImageInputSize: src.ImageInputSize, ImageOutputSize: src.ImageOutputSize, ImageOutputSizes: src.ImageOutputSizes, ImageSizeSource: src.ImageSizeSource, ImageSizeBreakdown: src.ImageSizeBreakdown,
	}
}

type delegatedOpenAIUsage struct {
	Result             *domain.OpenAIForwardResult
	APIKey             *domain.APIKey
	Account            *domain.Account
	Subscription       *domain.UserSubscription
	QuotaPlatform      string
	PricingAt          time.Time
	RequestPayloadHash string
	ChannelUsageFields appbilling.ChannelUsageFields
}

func (h *GatewayHandler) submitDelegatedOpenAIUsage(c *gin.Context, in delegatedOpenAIUsage) {
	if in.Result == nil || h.openAIGatewayService == nil {
		return
	}
	if requested := gatewaycore.RequestedReasoningEffortFromContextForModels(c.Request.Context(), in.Result.UpstreamModel, in.Result.BillingModel, in.Result.Model); requested != nil {
		in.Result.RequestedReasoningEffort = requested
	}
	input := &gatewaycore.OpenAIRecordUsageInput{Result: in.Result, APIKey: in.APIKey, User: in.APIKey.User, Account: in.Account, Subscription: in.Subscription, InboundEndpoint: GetInboundEndpoint(c), UpstreamEndpoint: resolveOpenAIUpstreamEndpoint(c, in.Account, in.Result), UserAgent: c.GetHeader("User-Agent"), IPAddress: ip.GetClientIP(c), SessionID: gatewaycore.ExtractClientSessionID(c), RequestPayloadHash: in.RequestPayloadHash, APIKeyService: h.apiKeyService, QuotaPlatform: in.QuotaPlatform, PricingAt: in.PricingAt, ChannelUsageFields: in.ChannelUsageFields, CyberBlocked: gatewaycore.GetOpsCyberPolicy(c) != nil}
	// The current queue has a synchronous fallback; every result is mandatory.
	h.submitUsageRecordTask(c.Request.Context(), func(ctx context.Context) {
		if err := h.openAIGatewayService.RecordUsage(ctx, input); err != nil {
			logger.L().Error("gateway.composite_pool.delegated_record_usage_failed", zap.Error(err))
		}
	})
}

func compositePoolDelegatedForwardErrorAlreadyCommunicated(c *gin.Context, delegated bool, size int, err error) bool {
	if delegated {
		return openAIForwardErrorAlreadyCommunicated(c, size, err)
	}
	return gatewayForwardErrorAlreadyCommunicated(c, size, err)
}

func (h *GatewayHandler) rejectCompositePoolCyberSessionBlocked(c *gin.Context, key *domain.APIKey, body []byte, model string, format cyberSessionBlockFormat) bool {
	return h.openAIHandler != nil && h.openAIHandler.rejectIfCyberSessionBlocked(c, key, body, model, format)
}

func (h *GatewayHandler) recordDelegatedCyberPolicyIfMarked(ctx context.Context, c *gin.Context, key *domain.APIKey, account *domain.Account, subscription *domain.UserSubscription, model string, body []byte, forwardErrored bool, mapping appbilling.ChannelMappingResult) {
	if h.openAIHandler == nil {
		return
	}
	if gatewaycore.GetOpsCyberPolicy(c) == nil {
		h.openAIHandler.recordOpenAISafetyIfMarked(c, key, account, model, body)
		return
	}
	blockKey := gatewaycore.CyberSessionBlockKey(key.ID, c, body)
	h.openAIHandler.recordCyberPolicyIfMarkedWithUsageContext(ctx, c, key, account, subscription, model, forwardErrored, blockKey, clientRequestedUsageFields(c, mapping, model, ""), appbilling.HashUsageRequestPayload(body), body)
}

func compositeSelectionScope(base context.Context, key *domain.APIKey, selection *appscheduler.AccountSelectionResult) (context.Context, *domain.APIKey, bool) {
	if selection == nil || selection.EffectiveGroup == nil || key == nil || key.GroupID == nil || selection.EffectiveGroup.ID == *key.GroupID {
		return base, key, false
	}
	if selection.SelectionCtx != nil {
		base = selection.SelectionCtx
	}
	return base, cloneAPIKeyWithGroup(key, selection.EffectiveGroup), true
}
