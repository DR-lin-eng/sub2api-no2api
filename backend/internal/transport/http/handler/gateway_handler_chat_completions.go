package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// ChatCompletions handles OpenAI Chat Completions API endpoint for Anthropic platform groups.
// POST /v1/chat/completions
// This converts Chat Completions requests to Anthropic format (via Responses format chain),
// forwards to Anthropic upstream, and converts responses back to Chat Completions format.
func (h *GatewayHandler) ChatCompletions(c *gin.Context) {
	streamStarted := false

	requestStart := time.Now()

	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		h.chatCompletionsErrorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}

	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		h.chatCompletionsErrorResponse(c, http.StatusInternalServerError, "api_error", "User context not found")
		return
	}
	reqLog := requestLogger(
		c,
		"handler.gateway.chat_completions",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID),
	)

	// Read request body
	body, err := readLenientJSONRequestBodyWithPrealloc(c.Request, h.cfg)
	if err != nil {
		if maxErr, ok := extractMaxBytesError(err); ok {
			h.chatCompletionsErrorResponse(c, http.StatusRequestEntityTooLarge, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
			return
		}
		if handleRequestBodyReadError(c, err) {
			return
		}
		status, message := requestBodyReadFailure(requestLogger(c, "handler.request_body"), c.Request, err)
		h.chatCompletionsErrorResponse(c, status, "invalid_request_error", message)
		return
	}

	if len(body) == 0 {
		h.chatCompletionsErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "Request body is empty")
		return
	}
	h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(body)))

	setOpsRequestContext(c, "", false)

	// Validate JSON
	if !gjson.ValidBytes(body) {
		logRequestBodyParseFailure(reqLog, body, nil)
		h.chatCompletionsErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body")
		return
	}
	if message, valid := validateChatCompletionsOutputTokenLimits(body); !valid {
		h.chatCompletionsErrorResponse(c, http.StatusBadRequest, "invalid_request_error", message)
		return
	}

	// Extract model and stream
	modelResult := gjson.GetBytes(body, "model")
	if !modelResult.Exists() || modelResult.Type != gjson.String || modelResult.String() == "" {
		h.chatCompletionsErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return
	}
	reqModel := modelResult.String()
	ensureCompositeTargetPlatform(c, apiKey, reqModel)
	if !compositeTargetPlatformResolved(c, apiKey, reqModel) {
		h.chatCompletionsErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "Model is not supported by composite groups")
		return
	}
	if rejectSystemOneOnlyPlatform(c, apiKey, h.chatCompletionsErrorResponse) {
		return
	}
	if cappedBody, changed, policyErr := applyAnthropicCompatEffortPolicyForRequest(c, apiKey, body); policyErr != nil {
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalPolicyDenied)
		h.chatCompletionsErrorResponse(c, http.StatusForbidden, "permission_error", policyErr.Error())
		return
	} else if changed {
		body = cappedBody
	}

	reqStream, ok := parseOpenAICompatibleStream(body)
	if !ok {
		h.chatCompletionsErrorResponse(c, http.StatusBadRequest, "invalid_request_error", invalidStreamFieldTypeMessage)
		return
	}
	if domain.IsGPTImageGenerationModel(reqModel) {
		h.chatCompletionsErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "This model is not supported on the Chat Completions endpoint")
		return
	}
	reqLog = reqLog.With(zap.String("model", reqModel), zap.Bool("stream", reqStream))

	setOpsRequestContext(c, reqModel, reqStream)
	c.Request = c.Request.WithContext(h.gatewayService.WithImageScheduling(c.Request.Context(), reqModel))
	setOpsEndpointContext(c, "", int16(domain.RequestTypeFromLegacy(reqStream, false)))
	pricingCtx, pricingAt := appscheduler.WithGatewayTokenRequestPricing(c.Request.Context())
	c.Request = c.Request.WithContext(pricingCtx)

	// Claude Code only restriction: /v1/chat/completions is never a Claude Code
	// endpoint. With a fallback group, account selection schedules it in the
	// fallback group, so sticky bindings use that group too; channel mapping and
	// billing stay on the API key group, as on /v1/messages. Without a fallback
	// group it is rejected here.
	routingGroupID := apiKey.GroupID
	if apiKey.Group != nil && apiKey.Group.ClaudeCodeOnly {
		if apiKey.Group.FallbackGroupID == nil {
			h.chatCompletionsErrorResponse(c, http.StatusForbidden, "permission_error",
				"This group is restricted to Claude Code clients (/v1/messages only)")
			return
		}
		routingGroupID = h.gatewayService.ResolveClaudeCodeRoutingGroupID(c.Request.Context(), apiKey.GroupID)
	}

	// 解析渠道级模型映射
	channelMapping, _ := h.gatewayService.ResolveChannelMappingAndRestrict(c.Request.Context(), apiKey.GroupID, reqModel)
	if compositePoolAttemptPolicyApplies(c, apiKey) {
		channelMapping = appbilling.ChannelMappingResult{MappedModel: reqModel}
	}

	if geminiImageGenerationRejected(c, apiKey, nil, reqModel, channelMapping.MappedModel) {
		h.chatCompletionsErrorResponse(c, http.StatusBadRequest, "invalid_request_error", gatewayprotocol.ImageGenerationPermissionMessage())
		return
	}
	if decision := h.checkSecurityAudit(c, reqLog, apiKey, subject, domain.ContentModerationProtocolOpenAIChat, reqModel, body); decision != nil && !decision.AllowNextStage {
		h.openAISecurityAuditError(c, decision)
		return
	}

	// Error passthrough binding
	if h.errorPassthroughService != nil {
		errorpolicy.BindErrorPassthroughService(c, h.errorPassthroughService)
	}

	subscription, _ := middleware2.GetSubscriptionFromContext(c)

	ops.SetOpsLatencyMs(c, ops.OpsAuthLatencyMsKey, time.Since(requestStart).Milliseconds())

	slotCtx, nonStreamDrain, cleanupDrain := h.prepareNonStreamDisconnectDrain(c, reqLog, reqStream)
	defer cleanupDrain()
	userReleaseFunc, err := h.concurrencyHelper.AcquireUserSlotWithWait(c, subject.UserID, subject.Concurrency, reqStream, &streamStarted)
	if err != nil {
		if shouldLogConcurrencyAcquireError(err) {
			reqLog.Warn("gateway.cc.user_slot_acquire_failed", zap.Error(err))
		}
		h.handleConcurrencyError(c, err, "user", streamStarted)
		return
	}
	userReleaseFunc = wrapReleaseOnDone(slotCtx, userReleaseFunc)
	if userReleaseFunc != nil {
		defer userReleaseFunc()
	}

	// 2. Re-check billing
	if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), apiKey.User, apiKey, apiKey.Group, subscription, gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)); err != nil {
		reqLog.Info("gateway.cc.billing_check_failed", zap.Error(err))
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		h.chatCompletionsErrorResponse(c, status, code, message)
		return
	}
	inflightRelease, err := reserveInflightBalance(c.Request.Context(), h.billingCacheService, h.gatewayService, apiKey, subscription, tokenInflightEstimate(reqModel, body))
	if err != nil {
		reqLog.Info("gateway.cc.inflight_balance_reservation_rejected", zap.Error(err))
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		h.chatCompletionsErrorResponse(c, status, code, message)
		return
	}
	defer inflightRelease()

	// Parse request for session hash
	// body was validated above and only rewritten through sjson since then.
	bodyRef := gatewayprotocol.NewRequestBodyRef(body)
	parsedReq, _ := gatewayprotocol.ParseGatewayRequestValidated(bodyRef, "chat_completions")
	if parsedReq == nil {
		parsedReq = &gatewayprotocol.ParsedRequest{Model: reqModel, Stream: reqStream, Body: bodyRef}
	}
	parsedReq.SessionContext = &gatewayprotocol.SessionContext{
		ClientIP:  ip.GetClientIP(c),
		UserAgent: c.GetHeader("User-Agent"),
		APIKeyID:  apiKey.ID,
	}
	sessionHash := h.gatewayService.GenerateSessionHash(parsedReq)
	groupPlatform := effectiveAPIKeyPlatform(c, apiKey)
	selectionSessionHash := sessionHash
	if groupPlatform == domain.PlatformGemini && selectionSessionHash != "" {
		selectionSessionHash = "gemini:" + selectionSessionHash
	}

	// 3. Account selection + failover loop
	fs := NewFailoverState(h.maxAccountSwitches, false)
	if groupPlatform == domain.PlatformGemini {
		fs = NewFailoverState(h.maxAccountSwitchesGemini, false)
	}

	schedulingCtx := c.Request.Context()
	schedulingGroupID := apiKey.GroupID
	sticky := h.gatewayService.NewForwardStickySession(selectionSessionHash)
	defer sticky.Rollback(c.Request.Context())
	poolDenials := newCompositePoolPlatformDenials()
	if h.rejectCompositePoolCyberSessionBlocked(c, apiKey, body, reqModel, cyberBlockFormatChat) {
		return
	}

	for {
		if failoverClientGone(c) {
			return
		}
		selection, err := h.gatewayService.SelectAccountWithLoadAwareness(sticky.SelectionContext(poolDenials.context(schedulingCtx)), schedulingGroupID, selectionSessionHash, reqModel, fs.FailedAccountIDs, "", int64(0))
		if err != nil {
			if poolDenials.terminal(c.Request.Context(), err, fs.LastFailoverErr) {
				respondCompositePoolAttemptPolicyFailure(c, poolDenials.last, h.chatCompletionsErrorResponse)
				return
			}

			if errors.Is(err, appscheduler.ErrPriorityAdmissionUnavailable) {
				h.chatCompletionsErrorResponse(c, http.StatusServiceUnavailable, "api_error", "Service temporarily unavailable, please retry later")
				return
			}
			if len(fs.FailedAccountIDs) == 0 || (poolDenials.last.ChannelRestricted && fs.LastFailoverErr == nil) {
				cls := classifySelectionError(c, poolDenials.context(schedulingCtx), h.gatewayService, apiKey, reqModel, reqModel, groupPlatform, err)
				if !cls.ModelNotFound && cls.Status != http.StatusTooManyRequests {
					markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
					cls.Message = "No available accounts: " + err.Error()
				}
				cls = customizeCompositeNoAccountResponse(c, apiKey, err, cls)
				h.chatCompletionsErrorResponse(c, cls.Status, cls.ErrType, cls.Message)
				return
			}
			action := fs.HandleSelectionExhausted(c.Request.Context())
			switch action {
			case FailoverContinue:
				continue
			case FailoverCanceled:
				failoverClientGone(c)
				return
			default:
				if fs.LastFailoverErr != nil {
					h.handleCCFailoverExhausted(c, fs.LastFailoverErr, streamStarted)
				} else {
					h.chatCompletionsErrorResponse(c, http.StatusBadGateway, "server_error", "All available accounts exhausted")
				}
				return
			}
		}
		account := selection.Account
		selectionCtx, schedulingKey, fallbackSelected := compositeSelectionScope(schedulingCtx, apiKey, selection)
		if fallbackSelected {
			schedulingCtx, schedulingGroupID = selectionCtx, schedulingKey.GroupID
		}
		setOpsSelectedAccount(c, account.ID, account.Platform)

		// 4. Acquire account concurrency slot
		accountReleaseFunc := selection.ReleaseFunc
		if !selection.Acquired {
			if selection.WaitPlan == nil {
				markOpsRoutingCapacityLimited(c)
				h.chatCompletionsErrorResponse(c, http.StatusServiceUnavailable, "api_error", "No available accounts")
				return
			}
			if h.concurrencyHelper.concurrencyService.PriorityAdmissionEnabledForRequest(c.Request.Context()) {
				accountReleaseFunc, err = h.concurrencyHelper.AcquireAccountSlotWithPriorityWaitTimeout(
					c,
					account.ID,
					selection.WaitPlan.MaxConcurrency,
					selection.WaitPlan.MaxWaiting,
					selection.WaitPlan.Timeout,
					int64(len(body)),
					reqStream,
					&streamStarted,
				)
			} else {
				accountReleaseFunc, err = h.concurrencyHelper.AcquireAccountSlotWithWaitTimeout(
					c,
					account.ID,
					selection.WaitPlan.MaxConcurrency,
					selection.WaitPlan.Timeout,
					reqStream,
					&streamStarted,
				)
			}
			if err != nil {
				if shouldLogConcurrencyAcquireError(err) {
					reqLog.Warn("gateway.cc.account_slot_acquire_failed", zap.Int64("account_id", account.ID), zap.Error(err))
				}
				h.handleConcurrencyError(c, err, "account", streamStarted)
				return
			}
			if err := h.gatewayService.EnsureAccountSchedulableAfterWait(c.Request.Context(), routingGroupID, selectionSessionHash, account.ID); err != nil {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				if errors.Is(err, gatewaycore.ErrAccountSchedulingChanged) {
					reqLog.Info("gateway.cc.account_reschedule_after_wait", zap.Int64("account_id", account.ID))
					fs.ExcludeAccount(account.ID)
					continue
				}
				reqLog.Warn("gateway.cc.account_recheck_after_wait_failed", zap.Int64("account_id", account.ID), zap.Error(err))
				h.chatCompletionsErrorResponse(c, http.StatusServiceUnavailable, "api_error", "Account scheduling state is unavailable")
				return
			}
		}
		admissionCtx := appscheduler.ContextWithSelectionProfitGate(c.Request.Context(), selection)
		latest, vetoed, reason := h.gatewayService.GatewayProfitControlVetoLatest(admissionCtx, account)
		if vetoed {
			if accountReleaseFunc != nil {
				accountReleaseFunc()
			}
			reqLog.Debug("gateway.cc.account_slot_profit_vetoed", zap.Int64("account_id", account.ID), zap.String("reason", reason))
			if fs.RecordProfitVeto(account.ID) == FailoverExhausted {
				reqLog.Warn("gateway.cc.profit_veto_attempts_exhausted", zap.Int("profit_veto_count", fs.ProfitVetoCount()))
				h.chatCompletionsErrorResponse(c, http.StatusServiceUnavailable, "api_error", profitVetoExhaustedMessage)
				return
			}
			continue
		}
		account = latest
		selection.Account = latest
		accountReleaseFunc = wrapReleaseOnDone(slotCtx, accountReleaseFunc)

		if groupPlatform == domain.PlatformGemini && account.Platform != domain.PlatformGemini {
			if accountReleaseFunc != nil {
				accountReleaseFunc()
			}
			fs.ExcludeAccount(account.ID)
			continue
		}

		attemptCtx := selectionCtx
		attemptChannelMapping := channelMapping
		billingChannelMapping := channelMapping
		delegatedForward := false
		var delegatedResult *domain.OpenAIForwardResult
		if routing.CompositePoolActive(attemptCtx) {
			policy := evaluateCompositePoolAttemptPolicyForBillingGroup(attemptCtx, h.billingCacheService, h.openAIGatewayService, apiKey, schedulingKey, subscription, account, reqModel, false)
			if policy.Failure.denied() {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				poolDenials.reject(account, policy.Failure)
				if !policy.Failure.deniesPlatform() {
					fs.ExcludeAccount(account.ID)
				}
				continue
			}
			attemptCtx, attemptChannelMapping = policy.AttemptCtx, policy.Mapping
		}
		if fallbackSelected && !routing.CompositePoolActive(selectionCtx) {
			model := reqModel
			if rewritten, ok := routing.ResolvedUpstreamModelFromContext(selectionCtx); ok {
				model = rewritten
			}
			attemptChannelMapping, _ = h.gatewayService.ResolveChannelMappingAndRestrict(selectionCtx, schedulingKey.GroupID, model)
			if !attemptChannelMapping.Mapped && model != reqModel {
				attemptChannelMapping.Mapped, attemptChannelMapping.MappedModel = true, model
			}
			if err := h.billingCacheService.CheckUserPlatformQuotaEligibilityForRequest(attemptCtx, apiKey.User, apiKey.Group, subscription, account.Platform); err != nil {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				respondCompositePoolAttemptPolicyFailure(c, compositePoolAttemptPolicyFailure{QuotaErr: err}, h.chatCompletionsErrorResponse)
				return
			}
		}
		if !fallbackSelected {
			billingChannelMapping = attemptChannelMapping
		}
		// 5. Forward request
		sticky.Admit(c.Request.Context(), selection)
		writerSizeBeforeForward := gatewaycore.OpenAICompactKeepaliveAdjustedWrittenSize(c)
		forwardBody := body
		if attemptChannelMapping.Mapped {
			forwardBody = h.gatewayService.ReplaceModelInBody(body, attemptChannelMapping.MappedModel)
		}
		policyBody, changed, policyErr := applyCompositePoolReasoningPolicy(c, selectionCtx, schedulingKey, account, forwardBody)
		if fallbackSelected {
			policyBody, changed, policyErr = applySelectedAccountReasoningPolicy(c, schedulingKey, account, forwardBody)
		}
		if policyErr != nil {
			if accountReleaseFunc != nil {
				accountReleaseFunc()
			}
			ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalPolicyDenied)
			h.chatCompletionsErrorResponse(c, http.StatusForbidden, "permission_error", policyErr.Error())
			return
		} else if changed {
			forwardBody = policyBody
		}
		attemptCtx = bindAttemptEffort(attemptCtx, c, schedulingKey, account, body, false)
		var result *domain.ForwardResult
		setActualUpstreamEndpoint(c, "")
		if (routing.CompositePoolActive(selectionCtx) || fallbackSelected) && compositePoolAccountDelegatesChatCompletionsToOpenAI(account) {
			delegatedForward = true
			if h.openAIGatewayService == nil {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				h.chatCompletionsErrorResponse(c, http.StatusServiceUnavailable, "api_error", "OpenAI compatibility service is unavailable")
				return
			}
			delegatedResult, err = h.openAIGatewayService.ForwardAsChatCompletions(attemptCtx, c, account, forwardBody, "", "")
			result = adaptOpenAIForwardResultToForwardResult(delegatedResult)
			clearAttemptSafety(c, err)
			h.recordDelegatedCyberPolicyIfMarked(attemptCtx, c, apiKey, account, subscription, reqModel, body, err != nil && delegatedResult == nil, billingChannelMapping)
		} else if account.Platform == domain.PlatformGemini {
			if h.geminiCompatService == nil {
				h.chatCompletionsErrorResponse(c, http.StatusBadGateway, "upstream_error", "Gemini compatibility service is not configured")
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				return
			}
			result, err = h.geminiCompatService.ForwardAsChatCompletions(attemptCtx, c, account, forwardBody)
		} else if shouldUseAntigravityCompat(account) {
			if h.antigravityGatewayService == nil {
				h.chatCompletionsErrorResponse(c, http.StatusBadGateway, "upstream_error", "Antigravity compatibility service is not configured")
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				return
			}
			setActualUpstreamEndpoint(c, EndpointAntigravityGenerateContent)
			result, err = h.antigravityGatewayService.ForwardAsChatCompletions(attemptCtx, c, account, forwardBody, parsedReq)
		} else {
			result, err = h.gatewayService.ForwardAsChatCompletions(attemptCtx, c, account, forwardBody, parsedReq)
		}

		if !delegatedForward {
			clearAttemptSafety(c, err)
			result = h.recordGatewaySafety(c, apiKey, account, subscription, reqModel, body, billingChannelMapping, result, err, reqStream)
		}
		nonStreamDrain.noteForward(account, result, err)
		if accountReleaseFunc != nil {
			accountReleaseFunc()
		}

		// 提交 usage 记录。成功路径与"流中断但 Forward 已观测到 usage 的部分结果"
		// 错误路径共用；failover 错误恒定 result=nil，不会重复计费。
		submitForwardUsage := func(result *domain.ForwardResult) {
			logNonStreamDisconnectBilling(c, reqLog, nonStreamDrain, account, result)
			if delegatedResult != nil {
				h.submitDelegatedOpenAIUsage(c, delegatedOpenAIUsage{Result: delegatedResult, APIKey: apiKey, Account: account, Subscription: subscription, QuotaPlatform: gatewaycore.QuotaPlatform(attemptCtx, apiKey), PricingAt: pricingAt, RequestPayloadHash: appbilling.HashUsageRequestPayload(body), ChannelUsageFields: clientRequestedUsageFields(c, billingChannelMapping, reqModel, delegatedResult.UpstreamModel)})
				return
			}

			userAgent := c.GetHeader("User-Agent")
			clientIP := ip.GetClientIP(c)
			requestPayloadHash := appbilling.HashUsageRequestPayload(body)
			inboundEndpoint := GetInboundEndpoint(c)
			upstreamEndpoint := GetUpstreamEndpoint(c, account.Platform)

			quotaPlatform := gatewaycore.QuotaPlatform(attemptCtx, apiKey)
			sessionID := gatewaycore.ExtractClientSessionID(c)
			channelUsageFields := clientRequestedUsageFields(c, billingChannelMapping, reqModel, result.UpstreamModel)
			cyber := gatewaycore.GetOpsCyberPolicy(c) != nil
			h.submitUsageRecordTask(c.Request.Context(), func(ctx context.Context) {
				if err := h.gatewayService.RecordUsage(ctx, &gatewaycore.RecordUsageInput{
					CyberBlocked:       cyber,
					Result:             result,
					QuotaPlatform:      quotaPlatform,
					APIKey:             apiKey,
					User:               apiKey.User,
					Account:            account,
					Subscription:       subscription,
					PricingAt:          pricingAt,
					InboundEndpoint:    inboundEndpoint,
					UpstreamEndpoint:   upstreamEndpoint,
					UserAgent:          userAgent,
					IPAddress:          clientIP,
					RequestPayloadHash: requestPayloadHash,
					APIKeyService:      h.apiKeyService,
					SessionID:          sessionID,
					ChannelUsageFields: channelUsageFields,
				}); err != nil {
					reqLog.Error("gateway.cc.record_usage_failed",
						zap.Int64("account_id", account.ID),
						zap.Error(err),
					)
				}
			})
		}

		if err != nil {
			var failoverErr *domain.UpstreamFailoverError
			if errors.As(err, &failoverErr) {
				sticky.Failed(c.Request.Context(), account, reqModel)
				if gatewaycore.OpenAICompactKeepaliveAdjustedWrittenSize(c) != writerSizeBeforeForward {
					// The forwarder already wrote output and its own terminal event.
					return
				}
				if c.Writer.Written() {
					streamStarted = true
				}
				if h.gatewayService.IsDistillationGroupRequest(c, account) {
					h.handleCCFailoverExhausted(c, failoverErr, streamStarted)
					return
				}
				action := fs.HandleFailoverError(c.Request.Context(), h.gatewayService, account.ID, account.Platform, account.GetPoolModeRetryCount(), failoverErr)
				switch action {
				case FailoverContinue:
					continue
				case FailoverExhausted:
					h.handleCCFailoverExhausted(c, fs.LastFailoverErr, streamStarted)
					return
				case FailoverCanceled:
					failoverClientGone(c)
					return
				}
			}
			upstreamErrorAlreadyCommunicated := compositePoolDelegatedForwardErrorAlreadyCommunicated(c, delegatedForward, writerSizeBeforeForward, err)
			wroteFallback := false
			if !upstreamErrorAlreadyCommunicated {
				wroteFallback = h.ensureForwardErrorResponse(c, streamStarted)
			}
			reqLog.Error("gateway.cc.forward_failed",
				zap.Int64("account_id", account.ID),
				zap.Bool("fallback_error_response_written", wroteFallback),
				zap.Bool("upstream_error_response_already_written", upstreamErrorAlreadyCommunicated),
				zap.Error(err),
			)
			// The committed response cannot fail over; route the client's retry
			// through scheduling instead of back to this sticky account.
			h.gatewayService.ReleaseStickySessionAfterCommittedNoContent(context.WithoutCancel(c.Request.Context()), schedulingKey.GroupID, selectionSessionHash, account.ID, err)
			if result != nil {
				submitForwardUsage(result)
			}
			return
		}

		sticky.Commit(c.Request.Context(), account.ID)
		// 6. Record usage
		submitForwardUsage(result)
		return
	}
}

// chatCompletionsErrorResponse writes an error in OpenAI Chat Completions format.
func (h *GatewayHandler) chatCompletionsErrorResponse(c *gin.Context, status int, errType, message string) {
	if gatewayprotocol.SSEStarted(c) {
		h.handleStreamingAwareError(c, status, errType, message, true)
		return
	}
	markOpsLocalBusinessLimited429(c, status)
	c.JSON(status, gin.H{
		"error": gin.H{
			"type":    errType,
			"message": message,
		},
	})
}

// handleCCFailoverExhausted writes a failover-exhausted error in CC format.
func (h *GatewayHandler) handleCCFailoverExhausted(c *gin.Context, lastErr *domain.UpstreamFailoverError, streamStarted bool) {
	if streamStarted {
		if c.Request == nil || c.Request.Context().Err() == nil {
			writeCCStreamError(c, "upstream_error", "All available accounts exhausted")
		}
		return
	}
	if lastErr != nil {
		copyFailoverRetryAfter(c, lastErr.ResponseHeaders)
	}
	if lastErr != nil && lastErr.IsCredentialFailure() {
		status, message := credentialFailoverClientResponse(lastErr)
		h.chatCompletionsErrorResponse(c, status, "server_error", message)
		return
	}
	statusCode := http.StatusBadGateway
	if lastErr != nil && lastErr.StatusCode > 0 {
		statusCode = lastErr.StatusCode
	}
	if lastErr != nil && gatewaycore.IsOpenAISilentRefusalErrorBody(lastErr.ResponseBody) {
		ops.SetOpsUpstreamError(c, statusCode, gatewaycore.OpenAISilentRefusalClientMessage(), "")
		h.chatCompletionsErrorResponse(c, http.StatusBadGateway, "upstream_error", gatewaycore.OpenAISilentRefusalClientMessage())
		return
	}
	h.chatCompletionsErrorResponse(c, statusCode, "server_error", "All available accounts exhausted")
}

// writeCCStreamError terminates an already-started Chat Completions stream
// with an OpenAI-format error event instead of a silent EOF.
func writeCCStreamError(c *gin.Context, errType, message string) {
	payload, err := json.Marshal(gin.H{"error": gin.H{"type": errType, "message": message}})
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(c.Writer, "data: %s\n\n", payload)
	c.Writer.Flush()
}
