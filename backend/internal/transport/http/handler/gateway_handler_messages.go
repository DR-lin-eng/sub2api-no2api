package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type messagesRequest struct {
	slotCtx               context.Context
	drain                 *nonStreamDrainTracker
	poolAttempt           bool
	billingMapping        *appbilling.ChannelMappingResult
	forwardCtx            context.Context
	delegatedForward      bool
	delegatedOpenAIResult *domain.OpenAIForwardResult
	key                   *domain.APIKey
	subject               middleware2.AuthSubject
	log                   *zap.Logger
	parsed                *gatewayprotocol.ParsedRequest
	body                  []byte
	model                 string
	stream                bool
	claudeCodeClient      bool
	mapping               appbilling.ChannelMappingResult
	pricingAt             time.Time
	streamStarted         bool
}

type messagesSession struct {
	platform       string
	key            string
	boundAccountID int64
	bound          bool
}

type messagesBillingGroup struct {
	key             *domain.APIKey
	subscription    *domain.UserSubscription
	fallbackGroupID *int64
	fallbackUsed    bool
}

// Messages handles Claude API compatible messages endpoint
// POST /v1/messages
func (h *GatewayHandler) Messages(c *gin.Context) {
	// 从context获取apiKey和user（ApiKeyAuth中间件已设置）
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}

	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "User context not found")
		return
	}
	reqLog := requestLogger(
		c,
		"handler.gateway.messages",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID),
	)
	defer h.maybeLogCompatibilityFallbackMetrics(reqLog)

	req, ok := h.parseMessagesRequest(c, apiKey, subject, reqLog)
	if !ok {
		return
	}
	if decision := h.checkSecurityAudit(c, req.log, apiKey, subject, domain.ContentModerationProtocolAnthropicMessages, req.model, req.body); decision != nil && !decision.AllowNextStage {
		h.anthropicSecurityAuditError(c, decision)
		return
	}
	if h.rejectCompositePoolCyberSessionBlocked(c, apiKey, req.body, req.model, cyberBlockFormatAnthropic) {
		return
	}
	// 绑定错误透传服务，允许 service 层在非 failover 错误场景复用规则。
	if h.errorPassthroughService != nil {
		errorpolicy.BindErrorPassthroughService(c, h.errorPassthroughService)
	}

	// 获取订阅信息（可能为nil）- 提前获取用于后续检查
	subscription, _ := middleware2.GetSubscriptionFromContext(c)
	var cleanupDrain func()
	req.slotCtx, req.drain, cleanupDrain = h.prepareNonStreamDisconnectDrain(c, req.log, req.stream)
	defer cleanupDrain()
	userRelease, err := h.concurrencyHelper.AcquireUserSlotWithWait(c, subject.UserID, subject.Concurrency, req.stream, &req.streamStarted)
	if err != nil {
		if shouldLogConcurrencyAcquireError(err) {
			req.log.Warn("gateway.user_slot_acquire_failed", zap.Error(err))
		}
		h.handleConcurrencyError(c, err, "user", req.streamStarted)
		return
	}
	if userRelease := wrapReleaseOnDone(req.slotCtx, userRelease); userRelease != nil {
		defer userRelease()
	}
	inflightRelease, ok := h.reserveMessagesBilling(c, &req, subscription)
	if !ok {
		return
	}
	defer inflightRelease()

	session := h.resolveMessagesSession(c, &req)
	if session.platform == domain.PlatformGemini {
		h.forwardGeminiMessages(c, &req, session, subscription)
		return
	}
	h.forwardMessagesWithGroupFallback(c, &req, session, subscription)
}

func (h *GatewayHandler) parseMessagesRequest(c *gin.Context, apiKey *domain.APIKey, subject middleware2.AuthSubject, reqLog *zap.Logger) (messagesRequest, bool) {
	// 读取请求体
	body, err := readLenientJSONRequestBodyWithPrealloc(c.Request, h.cfg)
	if err != nil {
		if maxErr, ok := extractMaxBytesError(err); ok {
			h.errorResponse(c, http.StatusRequestEntityTooLarge, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
			return messagesRequest{}, false
		}
		if handleRequestBodyReadError(c, err) {
			return messagesRequest{}, false
		}
		status, message := requestBodyReadFailure(requestLogger(c, "handler.request_body"), c.Request, err)
		h.errorResponse(c, status, "invalid_request_error", message)
		return messagesRequest{}, false
	}

	if len(body) == 0 {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Request body is empty")
		return messagesRequest{}, false
	}

	setOpsRequestContext(c, "", false)

	bodyRef := gatewayprotocol.NewRequestBodyRef(body)
	parsedReq, err := gatewayprotocol.ParseGatewayRequest(bodyRef, domain.PlatformAnthropic)
	if err != nil {
		logRequestBodyParseFailure(reqLog, body, err)
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body")
		return messagesRequest{}, false
	}
	body = parsedReq.Body.Bytes()
	h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(body)))
	reqModel := parsedReq.Model
	reqStream := parsedReq.Stream
	ensureCompositeTargetPlatform(c, apiKey, reqModel)
	if policyBody, changed, policyErr := applyAnthropicReasoningEffortPolicyForRequest(c, apiKey, body); policyErr != nil {
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalPolicyDenied)
		h.errorResponse(c, http.StatusForbidden, "permission_error", policyErr.Error())
		return messagesRequest{}, false
	} else if changed {
		if err := parsedReq.ReplaceBody(policyBody); err != nil {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to apply reasoning effort policy")
			return messagesRequest{}, false
		}
		body = parsedReq.Body.Bytes()
		h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(body)))
	}
	reqLog = reqLog.With(zap.String("model", reqModel), zap.Bool("stream", reqStream))

	// 解析渠道级模型映射
	channelMapping, _ := h.gatewayService.ResolveChannelMappingAndRestrict(c.Request.Context(), apiKey.GroupID, reqModel)
	if compositePoolAttemptPolicyApplies(c, apiKey) {
		channelMapping = appbilling.ChannelMappingResult{MappedModel: reqModel}
	}

	// 设置 max_tokens=1 + haiku 探测请求标识到 context 中
	// 必须在 SetClaudeCodeClientContext 之前设置，因为 ClaudeCodeValidator 需要读取此标识进行绕过判断
	if isMaxTokensOneHaikuRequest(reqModel, parsedReq.MaxTokens) {
		ctx := domain.WithIsMaxTokensOneHaikuRequest(c.Request.Context(), true, h.metadataBridgeEnabled())
		c.Request = c.Request.WithContext(ctx)
	}

	// 检查是否为 Claude Code 客户端，设置到 context 中（复用已解析请求，避免二次反序列化）。
	SetClaudeCodeClientContext(c, body, parsedReq)
	isClaudeCodeClient := gatewaycore.IsClaudeCodeClient(c.Request.Context())

	// 版本检查：仅对 Claude Code 客户端，拒绝低于最低版本的请求
	if !h.checkClaudeCodeVersion(c) {
		return messagesRequest{}, false
	}

	// 在请求上下文中记录 thinking 状态，供 Antigravity 最终模型 key 推导/模型维度限流使用
	c.Request = c.Request.WithContext(domain.WithThinkingEnabled(c.Request.Context(), parsedReq.ThinkingEnabled, h.metadataBridgeEnabled()))

	setOpsRequestContext(c, reqModel, reqStream)
	c.Request = c.Request.WithContext(h.gatewayService.WithImageScheduling(c.Request.Context(), reqModel))
	setOpsEndpointContext(c, "", int16(domain.RequestTypeFromLegacy(reqStream, false)))
	pricingCtx, pricingAt := appscheduler.WithGatewayTokenRequestPricing(c.Request.Context())
	c.Request = c.Request.WithContext(pricingCtx)

	// 验证 model 必填
	if reqModel == "" {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return messagesRequest{}, false
	}
	if !compositeTargetPlatformResolved(c, apiKey, reqModel) {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Model is not supported by composite groups")
		return messagesRequest{}, false
	}
	if rejectSystemOneOnlyPlatform(c, apiKey, h.errorResponse) {
		return messagesRequest{}, false
	}

	if geminiImageGenerationRejected(c, apiKey, nil, reqModel, channelMapping.MappedModel) {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", gatewayprotocol.ImageGenerationPermissionMessage())
		return messagesRequest{}, false
	}
	return messagesRequest{
		key: apiKey, subject: subject, log: reqLog, parsed: parsedReq, body: body, model: reqModel, stream: reqStream,
		claudeCodeClient: isClaudeCodeClient, mapping: channelMapping, pricingAt: pricingAt,
	}, true
}

func (h *GatewayHandler) reserveMessagesBilling(c *gin.Context, req *messagesRequest, subscription *domain.UserSubscription) (func(), bool) {
	// Recheck billing after the request waits for its user slot.
	if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), req.key.User, req.key, req.key.Group, subscription, gatewaycore.QuotaPlatform(c.Request.Context(), req.key)); err != nil {
		req.log.Info("gateway.billing_eligibility_check_failed", zap.Error(err))
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		h.handleStreamingAwareError(c, status, code, message, req.streamStarted)
		return nil, false
	}
	inflightRelease, err := reserveInflightBalance(c.Request.Context(), h.billingCacheService, h.gatewayService, req.key, subscription, tokenInflightEstimate(req.model, req.body))
	if err != nil {
		req.log.Info("gateway.inflight_balance_reservation_rejected", zap.Error(err))
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		h.handleStreamingAwareError(c, status, code, message, req.streamStarted)
		return nil, false
	}

	return inflightRelease, true
}
