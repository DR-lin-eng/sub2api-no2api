package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

type openAIWSTurnPricing struct {
	mu sync.Mutex
	at time.Time
}

func openAIWSAttemptUsageContext(parent context.Context) context.Context {
	if parent == nil {
		parent = context.Background()
	}
	// Relay turn numbers restart on account failover. Give every upstream proxy
	// attempt its own namespace so completed turns cannot collide after a retry.
	return context.WithValue(parent, ctxkey.UsageBillingRequestID, uuid.NewString())
}

func openAIWSTurnUsageContext(parent context.Context, turn int) context.Context {
	if parent == nil {
		parent = context.Background()
	}
	requestID, _ := parent.Value(ctxkey.UsageBillingRequestID).(string)
	if strings.TrimSpace(requestID) == "" {
		requestID = uuid.NewString()
	}
	// The turn number is assigned by the relay, never taken from client frames.
	return context.WithValue(parent, ctxkey.UsageBillingRequestID, fmt.Sprintf("%s:turn:%d", requestID, turn))
}

func (p *openAIWSTurnPricing) freeze(at time.Time) {
	p.mu.Lock()
	p.at = at
	p.mu.Unlock()
}

func (p *openAIWSTurnPricing) current() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.at
}

// openAIWSUserSlotWait bounds how long a WebSocket turn waits for a user slot.
// It stays well below the default Codex stream idle timeout of five minutes.
var openAIWSUserSlotWait = 60 * time.Second

func openAIWSConcurrencyCloseStatus(err error) coderws.StatusCode {
	status, _, _ := concurrencyErrorResponse(err, "request")
	if status == http.StatusTooManyRequests {
		return coderws.StatusTryAgainLater
	}
	return coderws.StatusInternalError
}

func normalizeOpenAIWSBootstrapBeforeScheduling(reqLog *zap.Logger, payload []byte) []byte {
	normalized, bootstrapKind, changed := apicompat.NormalizeCodexCallOutputBootstrap(payload)
	if !changed {
		return payload
	}
	if reqLog != nil {
		reqLog.Info("openai.websocket_codex_bootstrap_normalized",
			zap.String("kind", bootstrapKind),
			zap.String("normalization", "call_output_to_user_message"),
		)
	}
	return normalized
}

func shouldStripOpenAIWSPreviousResponseID(previousResponseID string, stickyPreviousHit, previousResponseCanMove, ownerAffinity bool) bool {
	return strings.TrimSpace(previousResponseID) != "" && !stickyPreviousHit && previousResponseCanMove && !ownerAffinity
}

// ResponsesWebSocket handles OpenAI Responses API WebSocket ingress endpoint
// GET /openai/v1/responses (Upgrade: websocket)
func (h *OpenAIGatewayHandler) ResponsesWebSocket(c *gin.Context) {
	if !isOpenAIWSUpgradeRequest(c.Request) {
		c.Header("Upgrade", "websocket")
		c.Header("X-OpenAI-Responses-SSE-Fallback", "supported")
		h.errorResponse(c, http.StatusUpgradeRequired, "invalid_request_error", "WebSocket upgrade required (Upgrade: websocket); retry with POST /v1/responses for HTTP SSE")
		return
	}
	setOpenAIClientTransportWS(c)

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
		"handler.openai_gateway.responses_ws",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID),
		zap.Bool("openai_ws_mode", true),
	)
	if !h.ensureResponsesDependencies(c, reqLog) {
		return
	}
	reqLog.Info("openai.websocket_ingress_started")
	clientIP := ip.GetClientIP(c)
	userAgent := strings.TrimSpace(c.GetHeader("User-Agent"))
	clientLifecycleCtx := c.Request.Context()
	ctx := clientLifecycleCtx
	maxIngressConnections := 0
	if h.cfg != nil {
		maxIngressConnections = h.cfg.Gateway.OpenAIWS.MaxIngressConnectionsPerAPIKey
	}
	ingressLease, ingressLeaseAcquired, ingressLeaseErr := h.concurrencyHelper.AcquireOpenAIWSIngressLease(ctx, apiKey.ID, maxIngressConnections)
	if ingressLeaseErr != nil {
		reqLog.Error("openai.websocket_ingress_lease_acquire_failed", zap.Error(ingressLeaseErr))
		h.errorResponse(c, http.StatusServiceUnavailable, "service_unavailable", "WebSocket ingress capacity is temporarily unavailable")
		return
	}
	if !ingressLeaseAcquired {
		reqLog.Info("openai.websocket_ingress_capacity_rejected", zap.Int("max_ingress_connections_per_api_key", maxIngressConnections))
		c.Header("Retry-After", "5")
		h.errorResponse(c, http.StatusTooManyRequests, "rate_limit_error", "Too many open WebSocket connections, please retry later")
		return
	}
	if ingressLease != nil {
		defer ingressLease.Release()
		ctx = ingressLease.Context()
		c.Request = c.Request.WithContext(ctx)
	}

	clientReadLimit := openaiws.ResolveOpenAIWSClientReadLimitBytes(h.cfg)
	openaiws.SetOpenAIWSClientMaxMessageBytesHeader(c.Writer.Header(), clientReadLimit)
	wsConn, err := coderws.Accept(c.Writer, c.Request, &coderws.AcceptOptions{
		CompressionMode: coderws.CompressionContextTakeover,
	})
	if err != nil {
		reqLog.Warn("openai.websocket_accept_failed",
			zap.Error(err),
			zap.String("client_ip", clientIP),
			zap.String("request_user_agent", userAgent),
			zap.String("upgrade_header", strings.TrimSpace(c.GetHeader("Upgrade"))),
			zap.String("connection_header", strings.TrimSpace(c.GetHeader("Connection"))),
			zap.String("sec_websocket_version", strings.TrimSpace(c.GetHeader("Sec-WebSocket-Version"))),
			zap.Bool("has_sec_websocket_key", strings.TrimSpace(c.GetHeader("Sec-WebSocket-Key")) != ""),
		)
		return
	}
	wsConn.SetReadLimit(clientReadLimit)
	ctx, stopClientReader := openaiws.WatchOpenAIWSClient(ctx, wsConn)
	defer stopClientReader()
	c.Request = c.Request.WithContext(ctx)

	firstMessageTimeout := openaiws.ResolveOpenAIWSClientFirstMessageTimeout(h.cfg)
	msgType, firstMessage, err := openaiws.ReadOpenAIWSClientMessage(
		ctx,
		wsConn,
		firstMessageTimeout,
		coderws.StatusPolicyViolation,
		"missing first response.create message",
	)
	if err != nil {
		if errors.Is(context.Cause(ctx), appscheduler.ErrOpenAIWSIngressLeaseLost) {
			reqLog.Warn("openai.websocket_ingress_lease_lost_before_first_message", zap.Error(err))
			closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "websocket ingress capacity lease lost; please reconnect")
			return
		}
		closeStatus, closeReason := summarizeWSCloseErrorForLog(err)
		reqLog.Warn("openai.websocket_read_first_message_failed",
			zap.Error(err),
			zap.String("client_ip", clientIP),
			zap.String("close_status", closeStatus),
			zap.String("close_reason", closeReason),
			zap.Duration("read_timeout", firstMessageTimeout),
		)
		closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "missing first response.create message")
		return
	}
	if msgType != coderws.MessageText && msgType != coderws.MessageBinary {
		closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "unsupported websocket message type")
		return
	}
	if !gjson.ValidBytes(firstMessage) {
		closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "invalid JSON payload")
		return
	}
	h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(firstMessage)))
	reqModel := strings.TrimSpace(gjson.GetBytes(firstMessage, "model").String())
	if reqModel == "" {
		closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "model is required in first response.create payload")
		return
	}
	if apiKey.Group != nil && apiKey.Group.ModelAllowlistEnabled() && !apiKey.Group.ModelAllowlist.Allows(reqModel) {
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalModelConfiguration)
		middleware2.MarkIngressRejected(c, middleware2.IngressRejectModelNotAllowed)
		closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, fmt.Sprintf("Model %q is not available for this group", reqModel))
		return
	}
	firstMessage = normalizeOpenAIWSBootstrapBeforeScheduling(reqLog, firstMessage)
	// The handshake is a GET, so the composite route middleware cannot see the
	// model. Resolve it from the first frame and route the connection to the
	// upstream model exactly as HTTP does after rewriting the body.
	publicModel := reqModel
	if apiKey.Group != nil && apiKey.Group.Platform == domain.PlatformComposite {
		if _, resolved := routing.ResolvedTargetPlatformFromContext(c.Request.Context()); !resolved {
			decision, resolveErr := h.compositeResolver.Resolve(c.Request.Context(), apiKey.Group.ID, reqModel, routing.CompositeRouteEndpointResponses)
			if resolveErr != nil {
				reqLog.Error("openai.websocket_composite_route_failed", zap.Error(resolveErr))
				closeOpenAIClientWS(wsConn, coderws.StatusInternalError, "Failed to resolve composite model route")
				return
			}
			if decision.Matched {
				c.Request = c.Request.WithContext(routing.WithCompositeRouteDecision(c.Request.Context(), decision))
				if upstreamModel := strings.TrimSpace(decision.UpstreamModel); upstreamModel != "" && upstreamModel != reqModel {
					firstMessage = routing.RewriteCompositeRequestModel(firstMessage, "model", upstreamModel)
					reqModel = upstreamModel
				}
			}
		}
	}
	ctx = c.Request.Context()
	if apiKey.Group != nil && apiKey.Group.Platform == domain.PlatformComposite {
		if _, resolved := routing.ResolvedTargetPlatformFromContext(ctx); !resolved {
			candidates := routing.CompositeCandidatePlatformsFromContext(ctx)
			supported := make([]string, 0, 2)
			for _, platform := range candidates {
				if platform == domain.PlatformOpenAI || platform == domain.PlatformGrok {
					supported = append(supported, platform)
				}
			}
			if len(supported) == 0 {
				closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "Responses WebSocket API only supports OpenAI-compatible models for composite groups")
				return
			}
			if len(supported) == 1 {
				ctx = routing.WithResolvedTargetPlatform(ctx, supported[0])
			} else if len(supported) > 1 {
				ctx = routing.WithCompositeCandidatePlatforms(ctx, supported)
			}
			c.Request = c.Request.WithContext(ctx)
		}
		platform, resolved := routing.ResolvedTargetPlatformFromContext(ctx)
		if (!resolved && !routing.CompositePoolActive(ctx)) || (resolved && platform != domain.PlatformOpenAI && platform != domain.PlatformGrok) {
			closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "Responses WebSocket API only supports OpenAI-compatible models for composite groups")
			return
		}
	}

	previousResponseID := strings.TrimSpace(gjson.GetBytes(firstMessage, "previous_response_id").String())
	previousResponseIDKind := gatewaycore.ClassifyOpenAIPreviousResponseIDKind(previousResponseID)
	if previousResponseID != "" && previousResponseIDKind == gatewaycore.OpenAIPreviousResponseIDKindMessageID {
		closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "previous_response_id must be a response.id (resp_*), not a message id")
		return
	}
	firstMessageToolCoverage := gatewayprotocol.AnalyzeToolCallOutputContextCoverageBytes(firstMessage)
	previousResponseCanMove := !firstMessageToolCoverage.HasFunctionCallOutput || firstMessageToolCoverage.ContextCoversAllCallIDs
	reqLog = reqLog.With(
		zap.Bool("ws_ingress", true),
		zap.String("session_initial_model", reqModel),
		zap.Bool("has_previous_response_id", previousResponseID != ""),
		zap.String("previous_response_id_kind", previousResponseIDKind),
	)
	ctx = h.gatewayService.WithImageScheduling(ctx, reqModel)
	c.Request = c.Request.WithContext(ctx)
	setOpsRequestContext(c, reqModel, true)
	setOpsEndpointContext(c, "", int16(domain.RequestTypeWSV2))

	if decision := h.checkSecurityAuditStage(c, reqLog, apiKey, subject, domain.ContentModerationProtocolOpenAIResponses, reqModel, firstMessage, "first_turn"); decision != nil && !decision.AllowNextStage {
		writeSecurityAuditWSError(ctx, wsConn, decision)
		closeOpenAIClientWS(wsConn, securityAuditWSCloseStatus(decision), securityAuditWSCloseReason(decision))
		return
	}

	clientVideo := isClientVideoReadPayload(firstMessage)
	if clientVideo {
		if err := h.validateClientVideoWS(c, reqLog, apiKey, subject, reqModel, firstMessage); err != nil {
			closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, err.Error())
			return
		}
	}
	forceImageTool := !clientVideo && groupForcesOpenAIImageTool(c, apiKey)
	imageIntent := forceImageTool || gatewaycore.IsExplicitImageGenerationIntent("/v1/responses", reqModel, firstMessage)
	if imageIntent && !gatewayprotocol.GroupAllowsImageGeneration(apiKey.Group) {
		closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, gatewayprotocol.ImageGenerationPermissionMessage())
		return
	}

	cyberBlockKey := gatewaycore.CyberSessionBlockKey(apiKey.ID, c, firstMessage)
	if cyberBlockKey != "" && !h.gatewayService.CyberPolicyLogOnly(c.Request.Context(), apiKey) && h.gatewayService.IsCyberSessionBlocked(c.Request.Context(), cyberBlockKey) {
		writeCyberSessionBlockedWSError(c.Request.Context(), wsConn)
		closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "session blocked by cyber-security policy")
		h.enqueueCyberSessionBlockedOpsEntry(c, apiKey, reqModel, cyberBlockKey)
		return
	}
	cyberBlockedThisConn := false
	cyberBlockPendingAfterFailover := false

	// 解析渠道级模型映射
	channelMappingWS, _ := h.gatewayService.ResolveChannelMappingAndRestrict(ctx, apiKey.GroupID, reqModel)
	requestPlatform := openAICompatibleRequestPlatform(ctx, apiKey)
	codexSchedulingBody := openAIModelMappedBody(firstMessage, channelMappingWS.Mapped, channelMappingWS.MappedModel, h.gatewayService.ReplaceModelInBody)
	h.gatewayService.PrepareCodexSimulationRequest(c, apiKey.ID, apiKey.GroupID, codexSchedulingBody)
	// Forced image bridging selects an Images account independently; do not let
	// the Responses OAuth-owner constraint exclude valid API-key image accounts.
	if shouldApplyCodexContinuationAffinity(forceImageTool, requestPlatform) {
		ctx, err = h.gatewayService.WithCodexContinuationSchedulingAffinity(c.Request.Context(), c, codexSchedulingBody)
		if err != nil {
			var terminalErr *gatewaycore.CodexContinuationTerminalError
			if errors.As(err, &terminalErr) {
				closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, terminalErr.Message)
				return
			}
			closeOpenAIClientWS(wsConn, coderws.StatusInternalError, "failed to prepare Codex continuation scheduling")
			return
		}
		c.Request = c.Request.WithContext(ctx)
	}

	var currentUserRelease func()
	var currentAccountRelease func()
	acquireUserTurnSlot := func() (func(), bool, error) {
		turnCtx := c.Request.Context()
		if !h.concurrencyHelper.concurrencyService.PriorityAdmissionEnabledForRequest(turnCtx) {
			// The client already uploaded the full turn and Codex moves the session
			// to HTTP after repeated rejections, so wait in the bounded user queue.
			waitCtx, stopWaiting := openaiws.OpenAIWSClientAdmissionContext(turnCtx)
			defer stopWaiting()
			release, err := h.concurrencyHelper.AcquireUserSlotForAPIKeyWithWait(waitCtx, subject.UserID, subject.Concurrency, apiKey.ID, apiKey.ConcurrencyLimit, openAIWSUserSlotWait)
			if err != nil {
				return nil, false, err
			}
			if err := waitCtx.Err(); err != nil {
				if release != nil {
					release()
				}
				return nil, false, err
			}
			return release, true, nil
		}
		streamStarted := false
		release, err := h.concurrencyHelper.AcquireUserSlotWithWait(c, subject.UserID, subject.Concurrency, false, &streamStarted)
		if err != nil {
			return nil, false, err
		}
		return release, true, nil
	}
	releaseAccountSlot := func() {
		if currentAccountRelease != nil {
			currentAccountRelease()
			currentAccountRelease = nil
		}
	}
	releaseTurnSlots := func() {
		releaseAccountSlot()
		if currentUserRelease != nil {
			currentUserRelease()
			currentUserRelease = nil
		}
	}
	// 必须尽早注册，确保任何 early return 都能释放已获取的并发槽位。
	defer releaseTurnSlots()

	userReleaseFunc, userAcquired, err := acquireUserTurnSlot()
	if err != nil {
		if shouldLogConcurrencyAcquireError(err) {
			reqLog.Warn("openai.websocket_user_slot_acquire_failed", zap.Error(err))
		}
		closeOpenAIClientWS(wsConn, openAIWSConcurrencyCloseStatus(err), "failed to acquire user concurrency slot")
		return
	}
	if !userAcquired {
		closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "too many concurrent requests, please retry later")
		return
	}
	currentUserRelease = wrapReleaseOnDone(ctx, userReleaseFunc)
	ensureUserSlotHeld := func() bool {
		if currentUserRelease != nil {
			return true
		}
		userReleaseFunc, userAcquired, err := acquireUserTurnSlot()
		if err != nil {
			if shouldLogConcurrencyAcquireError(err) {
				reqLog.Warn("openai.websocket_user_slot_reacquire_failed", zap.Error(err))
			}
			closeOpenAIClientWS(wsConn, openAIWSConcurrencyCloseStatus(err), "failed to acquire user concurrency slot")
			return false
		}
		if !userAcquired {
			closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "too many concurrent requests, please retry later")
			return false
		}
		currentUserRelease = wrapReleaseOnDone(ctx, userReleaseFunc)
		return true
	}

	subscription, _ := middleware2.GetSubscriptionFromContext(c)
	requiredTransport := openaiws.OpenAIUpstreamTransportResponsesWebsocketV2Ingress
	if requestPlatform == domain.PlatformGrok {
		requiredTransport = openaiws.OpenAIUpstreamTransportHTTPSSE
	}
	if err := h.billingCacheService.CheckBillingEligibility(ctx, apiKey.User, apiKey, apiKey.Group, subscription, gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)); err != nil {
		reqLog.Info("openai.websocket_billing_eligibility_check_failed", zap.Error(err))
		closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "billing check failed")
		return
	}

	inflightRelease, inflightErr := reserveInflightBalance(ctx, h.billingCacheService, h.gatewayService, apiKey, subscription, tokenInflightEstimate(reqModel, firstMessage))
	if inflightErr != nil {
		reqLog.Info("openai.websocket_inflight_balance_reservation_rejected", zap.Error(inflightErr))
		closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "billing check failed")
		return
	}
	defer inflightRelease()

	sessionHash := h.gatewayService.GenerateSessionHashWithFallbackForRequest(
		c,
		apiKey.GroupID,
		firstMessage,
		openAIWSIngressFallbackSessionSeed(subject.UserID, apiKey.ID, apiKey.GroupID),
	)
	defer h.gatewayService.ReleaseOpenAIContentSessionRequest(c.Request.Context(), apiKey.GroupID, sessionHash)
	ctx = c.Request.Context()
	if forceImageTool {
		h.handleForcedOpenAIImageResponsesWebSocket(
			accounttransport.WithOpenAIStreamScheduling(ctx, true),
			c,
			wsConn,
			firstMessage,
			reqModel,
			sessionHash,
			apiKey,
			subject,
			subscription,
			reqLog,
			releaseTurnSlots,
			ensureUserSlotHeld,
			inflightRelease,
		)
		return
	}
	maxAccountSwitches := h.maxAccountSwitches
	switchCount := 0
	var failedAccountIDs map[int64]struct{}
	profitVetoCount := 0
	var lastFailoverErr *domain.UpstreamFailoverError
	var oauth429FailoverState gatewaycore.OpenAIOAuth429FailoverState
	wsAttemptMessage := append([]byte(nil), firstMessage...)
	attemptModel, attemptMapping := reqModel, channelMappingWS
	sameAccountRetryCount := make(map[int64]int)
	poolDenials := newCompositePoolPlatformDenials()
	handleWSFailover := func(account *domain.Account, failoverErr *domain.UpstreamFailoverError) bool {
		if ctx.Err() != nil {
			return false
		}
		if failoverErr.ShouldReportAccountScheduleFailure() {
			h.gatewayService.ReportOpenAIAccountStreamScheduleResult(account.ID, account.GetMappedModel(attemptModel), false, nil, true)
		}
		releaseAccountSlot()
		if failoverErr.Scope == domain.GatewayFailureScopeRequest && failoverErr.RetryableOnSameAccount && sameAccountRetryCount[account.ID] < account.GetPoolModeRetryCount() {
			sameAccountRetryCount[account.ID]++
			delay := sameAccountRetryDelayFor(failoverErr, sameAccountRetryCount[account.ID])
			if failoverErr.Reason == domain.OpenAICapacityShedReason {
				if interval := h.openAICompactKeepaliveInterval(c); interval > 0 && interval < delay {
					defer openaiws.StartOpenAIWSIngressClientPing(ctx, wsConn, interval)()
				}
			}
			reqLog.Warn("openai.websocket_same_account_retry", zap.Int64("account_id", account.ID), zap.Int("retry_count", sameAccountRetryCount[account.ID]), zap.Int("retry_limit", account.GetPoolModeRetryCount()), zap.Duration("upstream_retry_after", failoverErr.UpstreamRetryAfter), zap.Duration("retry_delay", delay))
			if !sleepWithContext(ctx, delay) {
				return false
			}
			return ensureUserSlotHeld()
		}
		if !failoverErr.ShouldRetryNextAccount() {
			closeOpenAIWSFailoverExhausted(wsConn, failoverErr)
			return false
		}
		if ctx.Err() != nil {
			return false
		}
		if failoverErr.Scope == domain.GatewayFailureScopeRequest && sessionHash != "" {
			ctx = h.gatewayService.PreserveOpenAIStickyBindingForFailover(ctx, apiKey.GroupID, sessionHash, account.ID)
		}
		h.gatewayService.RecordOpenAIAccountSwitch()
		addFailedAccountID(&failedAccountIDs, account.ID)
		lastFailoverErr = failoverErr
		if switchCount >= maxAccountSwitches {
			closeOpenAIWSFailoverExhausted(wsConn, failoverErr)
			return false
		}
		switchCount++
		if !failoverErr.IsOpenAIOAuthGatewayRateLimit() && h.gatewayService.ShouldStopOpenAIOAuth429Failover(account, failoverErr.StatusCode, switchCount, &oauth429FailoverState) {
			closeOpenAIWSFailoverExhausted(wsConn, failoverErr)
			return false
		}
		reqLog.Warn("openai.websocket_upstream_failover_switching",
			zap.Int64("account_id", account.ID),
			zap.Int("upstream_status", failoverErr.StatusCode),
			zap.Int("switch_count", switchCount),
			zap.Int("max_switches", maxAccountSwitches),
		)
		if ctx.Err() != nil {
			return false
		}
		return ensureUserSlotHeld()
	}

	// 与 HTTP Responses 路径保持一致：生图意图请求要求账号支持 Responses API（#4417）。
	// WSv2 传输本身已隐含 Responses 支持，此处为防御性对齐。
	// 使用 IsExplicitImageGenerationIntent 排除被动 namespace 声明（#4476）。
	requiredCapability := domain.OpenAIEndpointCapabilityChatCompletions
	if clientVideo {
		requiredCapability = domain.OpenAIEndpointCapabilityClientVideo
	} else if imageIntent && requestPlatform == domain.PlatformOpenAI {
		requiredCapability = domain.OpenAIEndpointCapabilityResponses
	}
	if !routing.CompositePoolActive(ctx) {
		wsPricingCtx, _ := h.gatewayService.WithOpenAIRequestPricingContext(ctx, apiKey.GroupID)
		ctx = wsPricingCtx
	}

	for {
		if ctx.Err() != nil {
			return
		}
		// Re-evaluated on every selection: a current-turn failover replay clears
		// previousResponseID because the retry payload already carries the full
		// input, so it must not be held to the original continuation chain.
		strictPreviousResponseAffinity := previousResponseID != "" && requestPlatform == domain.PlatformOpenAI
		schedulePreviousResponseCanMove := previousResponseCanMove && !strictPreviousResponseAffinity
		reqLog.Debug("openai.websocket_account_selecting", zap.Int("excluded_account_count", len(failedAccountIDs)))
		selection, scheduleDecision, err := h.gatewayService.SelectAccountWithSchedulerForCapability(
			poolDenials.context(ctx),
			apiKey.GroupID,
			previousResponseID,
			sessionHash,
			attemptModel,
			failedAccountIDs,
			requiredTransport,
			requiredCapability,
			false,
			schedulePreviousResponseCanMove,
			!imageIntent,
			requestPlatform,
		)
		if err != nil {
			reqLog.Warn("openai.websocket_account_select_failed",
				zap.Error(openAICompatibleSelectionErrorForLog(err, requestPlatform)),
				zap.Int("excluded_account_count", len(failedAccountIDs)),
			)
			if errors.Is(err, appscheduler.ErrPriorityAdmissionUnavailable) {
				closeOpenAIClientWS(wsConn, coderws.StatusInternalError, "service temporarily unavailable")
				return
			}
			if lastFailoverErr != nil {
				closeOpenAIWSFailoverExhausted(wsConn, lastFailoverErr)
			} else {
				closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "no available account")
			}
			return
		}
		if selection == nil || selection.Account == nil {
			if lastFailoverErr != nil {
				closeOpenAIWSFailoverExhausted(wsConn, lastFailoverErr)
			} else {
				closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "no available account")
			}
			return
		}

		account := selection.Account
		if strictPreviousResponseAffinity && !scheduleDecision.StickyPreviousHit &&
			h.gatewayService.OpenAIWSPreviousResponseAffinityTracked(account) {
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
				selection.ReleaseFunc = nil
			}
			reqLog.Warn("openai.websocket_previous_response_not_found",
				zap.Int64("account_id", account.ID),
				zap.String("schedule_layer", scheduleDecision.Layer),
			)
			writePreviousResponseNotFoundWSError(ctx, wsConn)
			closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, "previous_response_not_found")
			return
		}
		accountMaxConcurrency := account.Concurrency
		accountMaxWaiting := 0
		accountWaitTimeout := time.Duration(0)
		if selection.WaitPlan != nil && selection.WaitPlan.MaxConcurrency > 0 {
			accountMaxConcurrency = selection.WaitPlan.MaxConcurrency
			accountMaxWaiting = selection.WaitPlan.MaxWaiting
			accountWaitTimeout = selection.WaitPlan.Timeout
		} else if h.cfg != nil {
			accountMaxWaiting = h.cfg.Gateway.Scheduling.StickySessionMaxWaiting
			accountWaitTimeout = h.cfg.Gateway.Scheduling.StickySessionWaitTimeout
		}
		admissionCtx := appscheduler.ContextWithSelectionProfitGate(ctx, selection)
		accountReleaseFunc := selection.ReleaseFunc
		if !selection.Acquired {
			if selection.WaitPlan == nil {
				closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "account is busy, please retry later")
				return
			}
			var fastReleaseFunc func()
			var fastAcquired bool
			if h.concurrencyHelper.concurrencyService.PriorityAdmissionEnabledForRequest(c.Request.Context()) {
				streamStarted := false
				fastReleaseFunc, err = h.concurrencyHelper.AcquireAccountSlotWithPriorityWaitTimeout(
					c,
					account.ID,
					selection.WaitPlan.MaxConcurrency,
					selection.WaitPlan.MaxWaiting,
					selection.WaitPlan.Timeout,
					int64(len(firstMessage)),
					false,
					&streamStarted,
				)
				fastAcquired = err == nil
			} else {
				fastReleaseFunc, fastAcquired, err = h.concurrencyHelper.TryAcquireAccountSlot(
					ctx,
					account.ID,
					selection.WaitPlan.MaxConcurrency,
				)
			}
			if err != nil {
				if shouldLogConcurrencyAcquireError(err) {
					reqLog.Warn("openai.websocket_account_slot_acquire_failed", zap.Int64("account_id", account.ID), zap.Error(err))
				}
				closeOpenAIClientWS(wsConn, openAIWSConcurrencyCloseStatus(err), "failed to acquire account concurrency slot")
				return
			}
			if !fastAcquired {
				closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "account is busy, please retry later")
				return
			}
			accountReleaseFunc = fastReleaseFunc
			if err := h.gatewayService.EnsureAccountSchedulableAfterWait(ctx, apiKey.GroupID, sessionHash, account.ID); err != nil {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				if errors.Is(err, gatewaycore.ErrAccountSchedulingChanged) {
					reqLog.Info("openai.websocket_account_reschedule_after_wait", zap.Int64("account_id", account.ID))
					addFailedAccountID(&failedAccountIDs, account.ID)
					continue
				}
				reqLog.Warn("openai.websocket_account_recheck_after_wait_failed", zap.Int64("account_id", account.ID), zap.Error(err))
				closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "account scheduling state is unavailable")
				return
			}
		}
		latest, refreshErr := h.gatewayService.RefreshCodexContinuationSchedulingAccount(admissionCtx, account)
		if refreshErr != nil {
			if accountReleaseFunc != nil {
				accountReleaseFunc()
			}
			if errors.Is(refreshErr, gatewaycore.ErrAccountSchedulingChanged) {
				reqLog.Info("openai.websocket_codex_continuation_account_reschedule", zap.Int64("account_id", account.ID), zap.Error(refreshErr))
				addFailedAccountID(&failedAccountIDs, account.ID)
				continue
			}
			reqLog.Warn("openai.websocket_codex_continuation_account_refresh_failed", zap.Int64("account_id", account.ID), zap.Error(refreshErr))
			closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "account scheduling state is unavailable")
			return
		}
		latest, vetoed, reason := h.gatewayService.ProfitControlVetoLatest(admissionCtx, latest)
		if vetoed {
			if accountReleaseFunc != nil {
				accountReleaseFunc()
			}
			reqLog.Debug("openai.websocket_account_slot_profit_vetoed", zap.Int64("account_id", account.ID), zap.String("reason", reason))
			if !recordOpenAIProfitVeto(&failedAccountIDs, account.ID, &profitVetoCount) {
				reqLog.Warn("openai.websocket_profit_veto_attempts_exhausted", zap.Int("profit_veto_count", profitVetoCount))
				closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "no available account")
				return
			}
			continue
		}
		account = latest
		selection.Account = latest
		ctx = admissionCtx
		wsAttemptCtx := compositePoolAttemptContext(ctx, account)
		if routing.CompositePoolActive(ctx) {
			policy := evaluateCompositePoolAttemptPolicy(ctx, h.billingCacheService, h.gatewayService, apiKey, subscription, account, attemptModel, false)
			if policy.Failure.denied() {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				poolDenials.reject(account, policy.Failure)
				if !policy.Failure.deniesPlatform() {
					addFailedAccountID(&failedAccountIDs, account.ID)
				}
				continue
			}
			wsAttemptCtx = policy.AttemptCtx
			wsAttemptCtx, _ = h.gatewayService.WithOpenAIRequestPricingContext(wsAttemptCtx, apiKey.GroupID)
		}

		currentAccountRelease = wrapReleaseOnDone(ctx, accountReleaseFunc)
		if err := h.gatewayService.BindStickySessionAfterProfitAdmission(ctx, apiKey.GroupID, sessionHash, account.ID); err != nil {
			reqLog.Warn("openai.websocket_bind_sticky_session_after_profit_admission_failed", zap.Int64("account_id", account.ID), zap.Error(err))
		}

		token, _, err := h.gatewayService.GetRequestCredential(ctx, c, account)
		if err != nil {
			reqLog.Warn("openai.websocket_get_access_token_failed", zap.Int64("account_id", account.ID), zap.Error(err))
			if ctx.Err() != nil {
				return
			}
			var failoverErr *domain.UpstreamFailoverError
			if errors.As(err, &failoverErr) {
				if handleWSFailover(account, failoverErr) {
					continue
				}
				return
			}
			closeOpenAIClientWS(wsConn, coderws.StatusInternalError, "failed to get access token")
			return
		}

		reqLog.Debug("openai.websocket_account_selected",
			zap.Int64("account_id", account.ID),
			zap.String("account_name", account.Name),
			zap.String("schedule_layer", scheduleDecision.Layer),
			zap.Int("candidate_count", scheduleDecision.CandidateCount),
		)

		maxReasoningEffort, reasoningEffortMappings, maxReasoningEffortOverLimit, _ := openAIWSReasoningEffortPolicyForAccount(c, apiKey, account)
		var requestPayloadHash string
		var auditPayload atomic.Pointer[[]byte]
		auditPayload.Store(&wsAttemptMessage)
		var nativeCompactionV2 atomic.Bool
		var turnChannelMapping openAIWSTurnChannelMappingState
		turnChannelMapping.Store(1, attemptModel, attemptMapping)
		var turnPricing openAIWSTurnPricing
		var turnBillingAPIKeys openAIWSTurnBillingAPIKeys
		attemptUsageCtx := openAIWSAttemptUsageContext(wsAttemptCtx)
		hooks := &openaiws.OpenAIWSIngressHooks{
			ClientLifecycleContext:      clientLifecycleCtx,
			InitialRequestModel:         attemptModel,
			MaxReasoningEffort:          maxReasoningEffort,
			ReasoningEffortMappings:     reasoningEffortMappings,
			MaxReasoningEffortOverLimit: maxReasoningEffortOverLimit,
			BeforeRequest: func(turn int, payload []byte, originalModel string) error {
				auditPayload.Store(&payload)
				nativeCompactionV2.Store(gatewaycore.HasCompactionTriggerInInput(payload))
				c.Set(securityAuditWSTurnContextKey, turn)
				if turn > 1 {
					h.concurrencyHelper.RefreshPriorityAdmissionRequestSnapshot(c)
				}
				h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(payload)))
				if turn == 1 {
					return nil
				}
				if !gjson.ValidBytes(payload) {
					return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", errors.New("invalid json"))
				}
				model := strings.TrimSpace(originalModel)
				if model == "" {
					model = strings.TrimSpace(gjson.GetBytes(payload, "model").String())
				}
				if model == "" {
					model = reqModel
				}
				c.Request = c.Request.WithContext(h.gatewayService.WithImageScheduling(c.Request.Context(), model))
				admissionModel := model
				if model == reqModel {
					admissionModel = publicModel
				}
				if apiKey.Group != nil && apiKey.Group.ModelAllowlistEnabled() && !apiKey.Group.ModelAllowlist.Allows(admissionModel) {
					ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalModelConfiguration)
					middleware2.MarkIngressRejected(c, middleware2.IngressRejectModelNotAllowed)
					return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, fmt.Sprintf("Model %q is not available for this group", model), nil)
				}
				if isClientVideoReadPayload(payload) {
					if !account.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityClientVideo) {
						return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "video input requires an OpenAI Responses account", nil)
					}
					if err := h.validateClientVideoWS(c, reqLog, apiKey, subject, model, payload); err != nil {
						return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, err.Error(), err)
					}
				}
				if decision := h.checkSecurityAuditStage(c, reqLog, apiKey, subject, domain.ContentModerationProtocolOpenAIResponses, model, payload, "subsequent_turn"); decision != nil && !decision.AllowNextStage {
					writeSecurityAuditWSError(ctx, wsConn, decision)
					return openaiws.NewOpenAIWSClientCloseError(securityAuditWSCloseStatus(decision), securityAuditWSCloseReason(decision), nil)
				}
				return nil
			},
			MapRequestModel: func(turn int, originalModel string) (string, error) {
				model := strings.TrimSpace(originalModel)
				if model == "" {
					model = reqModel
				}
				if model != reqModel && !h.compositeWSModelSwitchAllowed(wsAttemptCtx, apiKey, model) {
					return "", newOpenAIWSUnsupportedModelSwitchError(model)
				}
				mapping, _ := h.gatewayService.ResolveChannelMappingAndRestrict(wsAttemptCtx, apiKey.GroupID, model)
				mappedModelUnchanged := false
				if previous, ok := turnChannelMapping.Latest(); ok && previous.turn < turn {
					mappedModelUnchanged = strings.TrimSpace(previous.mapping.MappedModel) == strings.TrimSpace(mapping.MappedModel)
				}
				if turn > 1 && !mappedModelUnchanged && !account.IsModelSupported(model) && !account.IsModelSupported(mapping.MappedModel) {
					return "", newOpenAIWSUnsupportedModelSwitchError(mapping.MappedModel)
				}
				turnChannelMapping.Store(turn, model, mapping)
				return mapping.MappedModel, nil
			},
			BeforeTurn: func(turn int) error {
				// turn==1 的会话屏蔽已由握手层检查覆盖；连接内 flag 只拦截后续 turn。
				if cyberBlockedThisConn {
					return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, cyberSessionBlockedClientMsg, nil)
				}
				turnBillingCtx := turnBillingAPIKeys.begin(wsAttemptCtx, h.apiKeyService, turn, apiKey)
				turnCtx, turnAt := h.gatewayService.WithOpenAITurnPricingContext(turnBillingCtx, apiKey.GroupID)
				if _, vetoed, reason := h.gatewayService.ProfitControlVetoLatest(turnCtx, account); vetoed {
					reqLog.Info("openai.websocket_turn_profit_vetoed", zap.Int("turn", turn), zap.Int64("account_id", account.ID), zap.String("reason", reason))
					return openaiws.NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater, "account is no longer eligible for this connection, please reconnect", nil)
				}
				turnPricing.freeze(turnAt)
				if turn == 1 {
					return nil
				}
				// A long-lived connection can outlive a simple-mode key's spending
				// window; standard mode keeps its per-connection check unchanged.
				checkSimpleModeTurnBilling := func() error {
					if h.cfg == nil || h.cfg.RunMode != config.RunModeSimple || !h.cfg.SimpleMode.KeyRateLimitEnabled {
						return nil
					}
					turnKey := turnBillingAPIKeys.forTurn(turn, apiKey)
					if err := h.billingCacheService.CheckBillingEligibility(ctx, turnKey.User, turnKey, turnKey.Group, subscription, gatewaycore.QuotaPlatform(ctx, turnKey)); err != nil {
						return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "billing check failed", err)
					}
					return nil
				}
				if err := checkSimpleModeTurnBilling(); err != nil {
					return err
				}
				// 防御式清理：避免异常路径下旧槽位覆盖导致泄漏。
				releaseTurnSlots()
				// 非首轮 turn 需要重新抢占并发槽位，避免长连接空闲占槽。
				userReleaseFunc, userAcquired, err := acquireUserTurnSlot()
				if err != nil {
					return openaiws.NewOpenAIWSClientCloseError(openAIWSConcurrencyCloseStatus(err), "failed to acquire user concurrency slot", err)
				}
				if !userAcquired {
					return openaiws.NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater, "too many concurrent requests, please retry later", nil)
				}
				// The user slot may have been queued; concurrent turns can exhaust
				// the key's allowance meanwhile, so re-check at admission time.
				if err := checkSimpleModeTurnBilling(); err != nil {
					if userReleaseFunc != nil {
						userReleaseFunc()
					}
					return err
				}
				var accountReleaseFunc func()
				var accountAcquired bool
				if h.concurrencyHelper.concurrencyService.PriorityAdmissionEnabledForRequest(c.Request.Context()) {
					streamStarted := false
					accountReleaseFunc, err = h.concurrencyHelper.AcquireAccountSlotWithPriorityWaitTimeout(
						c,
						account.ID,
						accountMaxConcurrency,
						accountMaxWaiting,
						accountWaitTimeout,
						priorityAdmissionPendingBytes(c),
						false,
						&streamStarted,
					)
					accountAcquired = err == nil
				} else {
					accountReleaseFunc, accountAcquired, err = h.concurrencyHelper.TryAcquireAccountSlot(c.Request.Context(), account.ID, accountMaxConcurrency)
				}
				if err != nil {
					if userReleaseFunc != nil {
						userReleaseFunc()
					}
					return openaiws.NewOpenAIWSClientCloseError(openAIWSConcurrencyCloseStatus(err), "failed to acquire account concurrency slot", err)
				}
				if !accountAcquired {
					if userReleaseFunc != nil {
						userReleaseFunc()
					}
					return openaiws.NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater, "account is busy, please retry later", nil)
				}
				if err := h.gatewayService.EnsureAccountSchedulableAfterWait(c.Request.Context(), apiKey.GroupID, sessionHash, account.ID); err != nil {
					if accountReleaseFunc != nil {
						accountReleaseFunc()
					}
					if userReleaseFunc != nil {
						userReleaseFunc()
					}
					return openaiws.NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater, "account scheduling changed; reconnect to reschedule", err)
				}
				if _, vetoed, reason := h.gatewayService.ProfitControlVetoLatest(turnCtx, account); vetoed {
					if accountReleaseFunc != nil {
						accountReleaseFunc()
					}
					if userReleaseFunc != nil {
						userReleaseFunc()
					}
					reqLog.Info("openai.websocket_turn_post_slot_profit_vetoed", zap.Int("turn", turn), zap.Int64("account_id", account.ID), zap.String("reason", reason))
					return openaiws.NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater, "account is no longer eligible for this connection, please reconnect", nil)
				}
				currentUserRelease = wrapReleaseOnDone(turnCtx, userReleaseFunc)
				currentAccountRelease = wrapReleaseOnDone(turnCtx, accountReleaseFunc)
				return nil
			},
			AfterTurn: func(turn int, result *domain.OpenAIForwardResult, turnErr error) {
				// Keep the first reservation across failover but release it once
				// that turn finishes and its usage has been submitted.
				if turn == 1 && turnErr == nil {
					defer inflightRelease()
				}
				usageCtx := openAIWSTurnUsageContext(attemptUsageCtx, turn)
				// F1: cyber 标记按 turn 生命周期清理——defer 保证任意早返回路径都执行；
				// CyberBlocked 必须在 submit 前同步预捕获（task 闭包由 worker 池异步执行，
				// 届时 defer 已清除标记）。
				defer func() {
					clearCyberPolicyAttemptState(c, !cyberBlockPendingAfterFailover)
				}()
				releaseTurnSlots()
				turnRequestedModel := reqModel
				turnMapping := channelMappingWS
				if snapshot, ok := turnChannelMapping.Load(turn); ok {
					if snapshot.requestedModel != "" {
						turnRequestedModel = snapshot.requestedModel
					}
					turnMapping = snapshot.mapping
				}
				turnUpstreamModel := ""
				if result != nil {
					turnUpstreamModel = strings.TrimSpace(result.UpstreamModel)
				}
				if turnUpstreamModel == "" {
					mappedModel := turnMapping.MappedModel
					if strings.TrimSpace(mappedModel) == "" {
						mappedModel = turnRequestedModel
					}
					turnUpstreamModel = account.GetMappedModel(mappedModel)
				}
				turnUsageFields := turnMapping.ToUsageFields(turnRequestedModel, turnUpstreamModel)
				// 可信用户命中 cyber 仍记录审计，但不触发连接内后续 turn 屏蔽。
				cyberMarked := gatewaycore.GetOpsCyberPolicy(c) != nil && !h.gatewayService.CyberPolicyLogOnly(c.Request.Context(), apiKey)
				if frame := auditPayload.Swap(nil); frame != nil && (gatewaycore.GetOpsCyberPolicy(c) != nil || gatewayprotocol.GetOpsOpenAISafety(c) != nil) {
					updateMarkedOpenAIUsage(c, result)
					turnBody := *frame
					blockKey := gatewaycore.CyberSessionBlockKey(apiKey.ID, c, turnBody)
					if blockKey == "" {
						blockKey = cyberBlockKey
					}
					h.recordCyberPolicyIfMarkedWithUsageContext(usageCtx, c, apiKey, account, subscription, turnRequestedModel, turnErr != nil && result == nil, blockKey, turnUsageFields, appbilling.HashUsageRequestPayload(turnBody), turnBody)
				}
				cyberBlockedThisConn, cyberBlockPendingAfterFailover = advanceOpenAIWSCyberBlockState(
					cyberBlockedThisConn, cyberBlockPendingAfterFailover, cyberMarked, turnErr,
				)
				if turnErr != nil && !settleMarkedOpenAIResult(c, result) {
					if result == nil || result.ImageCount <= 0 {
						return
					}
					reqLog.Warn("openai.websocket_partial_error_with_image_result",
						zap.Int64("account_id", account.ID),
						zap.Int("image_count", result.ImageCount),
						zap.Error(turnErr),
					)
				}
				if result == nil {
					return
				}
				result.BillingModel = openAIWSTurnBillingModel(result, turnMapping, turnRequestedModel, turnUpstreamModel)
				reqLog.Debug("openai.websocket_turn_billing",
					zap.Int("turn", turn),
					zap.String("turn_requested_model", turnRequestedModel),
					zap.String("turn_upstream_model", turnUpstreamModel),
					zap.String("billing_model", result.BillingModel),
				)
				// 排除 spark 影子:其 codex_* 仅由 QueryUsage(/wham/usage bengalfox)更新(外审第7轮 P1)。
				if account.Type == domain.AccountTypeOAuth && !account.IsShadow() {
					h.gatewayService.UpdateCodexUsageSnapshotFromHeaders(ctx, account.ID, result.ResponseHeaders)
				}
				h.gatewayService.ReportOpenAIAccountStreamScheduleResult(account.ID, turnUpstreamModel, openAIForwardSucceededForScheduling(result), openAIFirstTokenForTTFT(result, imageIntent), true)
				inboundEndpoint := GetInboundEndpoint(c)
				upstreamEndpoint := resolveOpenAIUpstreamEndpoint(c, account, result)
				quotaPlatform := gatewaycore.QuotaPlatform(wsAttemptCtx, apiKey)
				sessionID := gatewaycore.ExtractClientSessionID(c)
				turnRecordPricingAt := turnPricing.current()
				turnBillingAPIKey := turnBillingAPIKeys.forTurn(turn, apiKey)
				cyberBlocked := gatewaycore.GetOpsCyberPolicy(c) != nil
				nativeV2 := nativeCompactionV2.Load()
				h.submitOpenAIUsageRecordTask(usageCtx, result, func(taskCtx context.Context) {
					if err := h.gatewayService.RecordUsage(taskCtx, &gatewaycore.OpenAIRecordUsageInput{
						Result:             result,
						APIKey:             turnBillingAPIKey,
						User:               apiKey.User,
						Account:            account,
						Subscription:       subscription,
						InboundEndpoint:    inboundEndpoint,
						UpstreamEndpoint:   upstreamEndpoint,
						UserAgent:          userAgent,
						IPAddress:          clientIP,
						SessionID:          sessionID,
						RequestPayloadHash: requestPayloadHash,
						APIKeyService:      h.apiKeyService,
						QuotaPlatform:      quotaPlatform,
						PricingAt:          turnRecordPricingAt,
						ChannelUsageFields: turnUsageFields,
						CyberBlocked:       cyberBlocked,
						NativeCompactionV2: nativeV2,
					}); err != nil {
						reqLog.Error("openai.websocket_record_usage_failed",
							zap.Int64("account_id", account.ID),
							zap.String("request_id", result.RequestID),
							zap.Error(err),
						)
					}
				})
			},
		}

		wsFirstMessage := wsAttemptMessage
		// 切组/会话失配防护：previous_response_id 未在当前分组命中粘连账号（StickyPreviousHit=false），
		// 说明该会话链不属于本次调度到的账号，原样转发会触发上游会话链鉴权失败（“鉴权失败，请检查 API Key”）。
		// 故剥离首包里的 previous_response_id，改用首包内 input 重建上下文；带 function_call_output 或
		// enforce owner affinity 的续链必须保留原锚点。仅作用于首轮首包，后续 turn 由 WS 转发层处理。
		if shouldStripOpenAIWSPreviousResponseID(
			previousResponseID,
			scheduleDecision.StickyPreviousHit,
			previousResponseCanMove,
			gatewaycore.CodexContinuationSchedulingAffinityActive(ctx),
		) {
			wsFirstMessage = gatewayprotocol.RemovePreviousResponseIDFromBody(wsFirstMessage)
			wsAttemptMessage = append([]byte(nil), wsFirstMessage...)
			reqLog.Debug("openai.websocket_previous_response_id_stripped_cross_group",
				zap.Int64("account_id", account.ID),
				zap.String("schedule_layer", scheduleDecision.Layer),
			)
		}

		// WebSocket 首包可能很大，hash 必须在 hooks 外算成字符串，避免 AfterTurn 闭包保活请求体。
		requestPayloadHash = appbilling.HashUsageRequestPayload(wsFirstMessage)
		nativeCompactionV2.Store(gatewaycore.HasCompactionTriggerInInput(wsFirstMessage))

		if err := h.gatewayService.ProxyResponsesWebSocketFromClient(wsAttemptCtx, c, wsConn, account, token, wsFirstMessage, hooks); err != nil {
			var failoverErr *domain.UpstreamFailoverError
			if errors.As(err, &failoverErr) {
				retryPayload, retryCurrentTurn := openaiws.OpenAIWSCurrentTurnRetryPayload(err)
				nextAttemptMessage, retrySafe := openAIWSNextAttemptMessage(wsAttemptMessage, retryPayload, retryCurrentTurn)
				if !retrySafe {
					closeOpenAIWSFailoverExhausted(wsConn, failoverErr)
					return
				}
				wsAttemptMessage = nextAttemptMessage
				if retryCurrentTurn {
					previousResponseID = ""
					// A tool result can switch models mid-connection. Schedule
					// its replay with the mapping already admitted for this turn.
					if current, ok := turnChannelMapping.Latest(); ok && current.turn > 1 &&
						current.requestedModel != "" && current.requestedModel == gjson.GetBytes(retryPayload, "model").Str {
						attemptModel, attemptMapping = current.requestedModel, current.mapping
					}
					reqLog.Warn("openai.websocket_current_turn_failover_retry",
						zap.Int64("account_id", account.ID),
						zap.Int("upstream_status", failoverErr.StatusCode),
						zap.Int("retry_payload_bytes", len(retryPayload)),
					)
				}
				if handleWSFailover(account, failoverErr) {
					continue
				}
				return
			}

			if errors.Is(context.Cause(ctx), appscheduler.ErrOpenAIWSIngressLeaseLost) {
				reqLog.Warn("openai.websocket_ingress_lease_lost",
					zap.Int64("account_id", account.ID),
					zap.Error(err),
				)
				closeOpenAIClientWS(wsConn, coderws.StatusTryAgainLater, "websocket ingress capacity lease lost; please reconnect")
				return
			}

			var closeErr *openaiws.OpenAIWSClientCloseError
			hasClientCloseErr := errors.As(err, &closeErr)
			if openAIWSIngressEndedByClient(err) {
				fields := []zap.Field{zap.Int64("account_id", account.ID)}
				if hasClientCloseErr {
					fields = append(fields, zap.String("reason", closeErr.Reason()))
					closeOpenAIClientWS(wsConn, closeErr.StatusCode(), closeErr.Reason())
				} else {
					fields = append(fields, zap.Error(err))
					closeOpenAIClientWS(wsConn, coderws.StatusNormalClosure, "")
				}
				reqLog.Info("openai.websocket_ingress_closed_normally", fields...)
				return
			}

			if shouldReportOpenAIWSProxyAccountFailure(err) {
				h.gatewayService.ReportOpenAIAccountStreamScheduleResult(account.ID, account.GetMappedModel(attemptModel), false, nil, true)
			}
			closeStatus, closeReason := summarizeWSCloseErrorForLog(err)
			proxyFailedFields := []zap.Field{
				zap.Int64("account_id", account.ID),
				zap.Error(err),
				zap.String("close_status", closeStatus),
				zap.String("close_reason", closeReason),
			}
			if account.Proxy != nil {
				proxyFailedFields = append(proxyFailedFields,
					zap.Int64("proxy_id", account.Proxy.ID),
					zap.String("proxy_name", account.Proxy.Name),
					zap.String("proxy_host", account.Proxy.Host),
					zap.Int("proxy_port", account.Proxy.Port),
				)
			} else if account.ProxyID != nil {
				proxyFailedFields = append(proxyFailedFields, zap.Int64p("proxy_id", account.ProxyID))
			}
			reqLog.Warn("openai.websocket_proxy_failed", proxyFailedFields...)
			if hasClientCloseErr {
				closeOpenAIClientWS(wsConn, closeErr.StatusCode(), closeErr.Reason())
				return
			}
			closeOpenAIClientWS(wsConn, coderws.StatusInternalError, "upstream websocket proxy failed")
			return
		}
		reqLog.Info("openai.websocket_ingress_closed", zap.Int64("account_id", account.ID))
		return
	}

}

// advanceOpenAIWSCyberBlockState permits only the in-flight failover attempt;
// once that logical turn finishes the connection rejects subsequent turns.
func advanceOpenAIWSCyberBlockState(blocked, pending, marked bool, turnErr error) (bool, bool) {
	var failoverErr *domain.UpstreamFailoverError
	isFailover := errors.As(turnErr, &failoverErr)
	if blocked {
		return true, false
	}
	if marked {
		if isFailover {
			return false, true
		}
		return true, false
	}
	if pending && !isFailover {
		return true, false
	}
	return blocked, pending
}

// compositeWSModelSwitchAllowed reports whether a later turn may switch a
// composite connection to model. The target platform and account are chosen per
// connection, so only a model routed to the same platform without a rewrite can
// continue; anything else must reconnect and resolve its route again.
func (h *OpenAIGatewayHandler) compositeWSModelSwitchAllowed(ctx context.Context, apiKey *domain.APIKey, model string) bool {
	if apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != domain.PlatformComposite {
		return true
	}
	target, ok := routing.ResolvedTargetPlatformFromContext(ctx)
	if !ok {
		return false
	}
	decision, err := h.compositeResolver.Resolve(ctx, apiKey.Group.ID, model, routing.CompositeRouteEndpointResponses)
	return err == nil && decision.Matched && decision.TargetPlatform == target && strings.TrimSpace(decision.UpstreamModel) == model
}
