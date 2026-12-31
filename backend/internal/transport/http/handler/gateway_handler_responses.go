package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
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
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai_compat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// Responses handles OpenAI Responses API endpoint for Anthropic platform groups.
// POST /v1/responses
// This converts Responses API requests to Anthropic format, forwards to Anthropic
// upstream, and converts responses back to Responses format.
func (h *GatewayHandler) Responses(c *gin.Context) {
	streamStarted := false

	requestStart := time.Now()

	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		h.responsesErrorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}

	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		h.responsesErrorResponse(c, http.StatusInternalServerError, "api_error", "User context not found")
		return
	}
	reqLog := requestLogger(
		c,
		"handler.gateway.responses",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID),
	)

	// Read request body
	body, err := readLenientJSONRequestBodyWithPrealloc(c.Request, h.cfg)
	if err != nil {
		if maxErr, ok := extractMaxBytesError(err); ok {
			h.responsesErrorResponse(c, http.StatusRequestEntityTooLarge, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
			return
		}
		if handleRequestBodyReadError(c, err) {
			return
		}
		status, message := requestBodyReadFailure(requestLogger(c, "handler.request_body"), c.Request, err)
		h.responsesErrorResponse(c, status, "invalid_request_error", message)
		return
	}

	if len(body) == 0 {
		h.responsesErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "Request body is empty")
		return
	}
	h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(body)))

	setOpsRequestContext(c, "", false)

	// Validate JSON
	if !gjson.ValidBytes(body) {
		logRequestBodyParseFailure(reqLog, body, nil)
		h.responsesErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body")
		return
	}

	if h.openAIGatewayService != nil && openaivideo.MayContainVideoReference(body) {
		if _, matched, _ := openaivideo.Reference(body); matched &&
			(openaivideo.ClientRead(body) || h.openAIGatewayService.IsCodexVideoReadBridgeEnabled(c.Request.Context(), nil, apiKey) ||
				h.openAIGatewayService.IsCodexVideoReadBridgeEnabledForAPIKey(c.Request.Context(), apiKey)) {
			msg := "video_read requires an OpenAI OAuth or video_read-enabled API key group"
			if openaivideo.ClientRead(body) {
				msg = "client video_read requires a native OpenAI Responses account"
			}
			h.responsesErrorResponse(c, http.StatusBadRequest, "invalid_request_error", msg)
			return
		}
	}

	// Extract model and stream using gjson (like OpenAI handler)
	modelResult := gjson.GetBytes(body, "model")
	if !modelResult.Exists() || modelResult.Type != gjson.String || modelResult.String() == "" {
		h.responsesErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return
	}
	reqModel := modelResult.String()
	ensureCompositeTargetPlatform(c, apiKey, reqModel)
	if !compositeTargetPlatformResolved(c, apiKey, reqModel) {
		h.responsesErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "Model is not supported by composite groups")
		return
	}
	if rejectSystemOneOnlyPlatform(c, apiKey, h.responsesErrorResponse) {
		return
	}
	if cappedBody, changed, policyErr := applyAnthropicCompatEffortPolicyForRequest(c, apiKey, body); policyErr != nil {
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalPolicyDenied)
		h.responsesErrorResponse(c, http.StatusForbidden, "permission_error", policyErr.Error())
		return
	} else if changed {
		body = cappedBody
	}

	reqStream, ok := parseOpenAICompatibleStream(body)
	if !ok {
		h.responsesErrorResponse(c, http.StatusBadRequest, "invalid_request_error", invalidStreamFieldTypeMessage)
		return
	}
	reqLog = reqLog.With(zap.String("model", reqModel), zap.Bool("stream", reqStream))

	setOpsRequestContext(c, reqModel, reqStream)
	c.Request = c.Request.WithContext(h.gatewayService.WithImageScheduling(c.Request.Context(), reqModel))
	if openai_compat.ShouldRejectGPT56ResponsesExplicitCache(reqModel, body) {
		h.responsesInvalidRequestParamErrorResponse(
			c,
			http.StatusBadRequest,
			"unsupported_parameter",
			"Unsupported parameter: 'explicit_cache' is not supported for GPT-5.6 Responses requests. Use prompt_cache_options with prompt_cache_breakpoint for explicit prompt caching.",
			openai_compat.ExplicitCacheParam,
		)
		return
	}
	setOpsEndpointContext(c, "", int16(domain.RequestTypeFromLegacy(reqStream, false)))
	requestCtx := c.Request.Context()
	requestCtx, pricingAt := appscheduler.WithGatewayTokenRequestPricing(requestCtx)
	if gatewaycore.IsImageGenerationIntentForPlatformValidated("/v1/responses", reqModel, body, openAICompatibleRequestPlatform(c.Request.Context(), apiKey)) {
		requestCtx = domain.WithOpenAIImageGenerationIntent(requestCtx)
	}
	c.Request = c.Request.WithContext(requestCtx)

	// Claude Code only restriction: /v1/responses is never a Claude Code
	// endpoint. With a fallback group, account selection schedules it in the
	// fallback group, so sticky bindings use that group too; channel mapping and
	// billing stay on the API key group, as on /v1/messages. Without a fallback
	// group it is rejected here.
	routingGroupID := apiKey.GroupID
	if apiKey.Group != nil && apiKey.Group.ClaudeCodeOnly {
		if apiKey.Group.FallbackGroupID == nil {
			h.responsesErrorResponse(c, http.StatusForbidden, "permission_error",
				"This group is restricted to Claude Code clients (/v1/messages only)")
			return
		}
		routingGroupID = h.gatewayService.ResolveClaudeCodeRoutingGroupID(requestCtx, apiKey.GroupID)
	}

	// 解析渠道级模型映射
	channelMapping, _ := h.gatewayService.ResolveChannelMappingAndRestrict(requestCtx, apiKey.GroupID, reqModel)
	if compositePoolAttemptPolicyApplies(c, apiKey) {
		channelMapping = appbilling.ChannelMappingResult{MappedModel: reqModel}
	}

	if geminiImageGenerationRejected(c, apiKey, nil, reqModel, channelMapping.MappedModel) {
		h.responsesErrorResponse(c, http.StatusBadRequest, "invalid_request_error", gatewayprotocol.ImageGenerationPermissionMessage())
		return
	}
	if decision := h.checkSecurityAudit(c, reqLog, apiKey, subject, domain.ContentModerationProtocolOpenAIResponses, reqModel, body); decision != nil && !decision.AllowNextStage {
		h.responsesSecurityAuditError(c, decision)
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
	requestCtx = c.Request.Context()
	userReleaseFunc, err := h.concurrencyHelper.AcquireUserSlotWithWait(c, subject.UserID, subject.Concurrency, reqStream, &streamStarted)
	if err != nil {
		if shouldLogConcurrencyAcquireError(err) {
			reqLog.Warn("gateway.responses.user_slot_acquire_failed", zap.Error(err))
		}
		h.handleConcurrencyError(c, err, "user", streamStarted)
		return
	}
	userReleaseFunc = wrapReleaseOnDone(slotCtx, userReleaseFunc)
	if userReleaseFunc != nil {
		defer userReleaseFunc()
	}

	// 2. Re-check billing
	if err := h.billingCacheService.CheckBillingEligibility(requestCtx, apiKey.User, apiKey, apiKey.Group, subscription, gatewaycore.QuotaPlatform(requestCtx, apiKey)); err != nil {
		reqLog.Info("gateway.responses.billing_check_failed", zap.Error(err))
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		h.responsesErrorResponse(c, status, code, message)
		return
	}
	inflightRelease, err := reserveInflightBalance(requestCtx, h.billingCacheService, h.gatewayService, apiKey, subscription, tokenInflightEstimate(reqModel, body))
	if err != nil {
		reqLog.Info("gateway.responses.inflight_balance_reservation_rejected", zap.Error(err))
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		h.responsesErrorResponse(c, status, code, message)
		return
	}
	defer inflightRelease()

	// Parse request for session hash
	// body was validated above and only rewritten through sjson since then.
	bodyRef := gatewayprotocol.NewRequestBodyRef(body)
	parsedReq, _ := gatewayprotocol.ParseGatewayRequestValidated(bodyRef, "responses")
	if parsedReq == nil {
		parsedReq = &gatewayprotocol.ParsedRequest{Model: reqModel, Stream: reqStream, Body: bodyRef}
	}
	parsedReq.SessionContext = &gatewayprotocol.SessionContext{
		ClientIP:  ip.GetClientIP(c),
		UserAgent: c.GetHeader("User-Agent"),
		APIKeyID:  apiKey.ID,
	}
	sessionHash := h.gatewayService.GenerateSessionHash(parsedReq)

	// 3. Account selection + failover loop
	fs := NewFailoverState(h.maxAccountSwitches, false)

	schedulingCtx := requestCtx
	schedulingGroupID := apiKey.GroupID
	sticky := h.gatewayService.NewForwardStickySession(sessionHash)
	defer sticky.Rollback(c.Request.Context())
	poolDenials := newCompositePoolPlatformDenials()
	if h.rejectCompositePoolCyberSessionBlocked(c, apiKey, body, reqModel, cyberBlockFormatResponses) {
		return
	}

	for {
		if failoverClientGone(c) {
			return
		}
		selection, err := h.gatewayService.SelectAccountWithLoadAwareness(sticky.SelectionContext(poolDenials.context(schedulingCtx)), schedulingGroupID, sessionHash, reqModel, fs.FailedAccountIDs, "", int64(0))
		if err != nil {
			if poolDenials.terminal(c.Request.Context(), err, fs.LastFailoverErr) {
				respondCompositePoolAttemptPolicyFailure(c, poolDenials.last, h.responsesErrorResponse)
				return
			}

			if errors.Is(err, appscheduler.ErrPriorityAdmissionUnavailable) {
				h.responsesErrorResponse(c, http.StatusServiceUnavailable, "api_error", "Service temporarily unavailable, please retry later")
				return
			}
			if len(fs.FailedAccountIDs) == 0 || (poolDenials.last.ChannelRestricted && fs.LastFailoverErr == nil) {
				cls := classifySelectionError(c, poolDenials.context(schedulingCtx), h.gatewayService, apiKey, reqModel, reqModel, effectiveAPIKeyPlatform(c, apiKey), err)
				if !cls.ModelNotFound && cls.Status != http.StatusTooManyRequests {
					markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
					cls.Message = "No available accounts: " + err.Error()
				}
				cls = customizeCompositeNoAccountResponse(c, apiKey, err, cls)
				h.responsesErrorResponse(c, cls.Status, cls.ErrType, cls.Message)
				return
			}
			action := fs.HandleSelectionExhausted(requestCtx)
			switch action {
			case FailoverContinue:
				continue
			case FailoverCanceled:
				failoverClientGone(c)
				return
			default:
				if fs.LastFailoverErr != nil {
					h.handleResponsesFailoverExhausted(c, fs.LastFailoverErr, streamStarted)
				} else {
					h.responsesErrorResponse(c, http.StatusBadGateway, "server_error", "All available accounts exhausted")
				}
				return
			}
		}
		account := selection.Account
		selectionCtx, schedulingKey, fallbackSelected := compositeSelectionScope(schedulingCtx, apiKey, selection)
		if fallbackSelected {
			schedulingCtx, schedulingGroupID = selectionCtx, schedulingKey.GroupID
		}
		if (routing.CompositePoolActive(selectionCtx) || (fallbackSelected && schedulingKey.Group != nil && schedulingKey.Group.Platform == domain.PlatformComposite)) && compositePoolAccountDelegatesResponsesToOpenAI(account) && strings.TrimSpace(gjson.GetBytes(body, "previous_response_id").String()) != "" {
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
			h.responsesErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "previous_response_id is not supported for this composite model; resend the full conversation")
			return
		}

		setOpsSelectedAccount(c, account.ID, account.Platform)

		// 4. Acquire account concurrency slot
		accountReleaseFunc := selection.ReleaseFunc
		if !selection.Acquired {
			if selection.WaitPlan == nil {
				markOpsRoutingCapacityLimited(c)
				h.responsesErrorResponse(c, http.StatusServiceUnavailable, "api_error", "No available accounts")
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
					reqLog.Warn("gateway.responses.account_slot_acquire_failed", zap.Int64("account_id", account.ID), zap.Error(err))
				}
				h.handleConcurrencyError(c, err, "account", streamStarted)
				return
			}
			if err := h.gatewayService.EnsureAccountSchedulableAfterWait(c.Request.Context(), routingGroupID, sessionHash, account.ID); err != nil {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				if errors.Is(err, gatewaycore.ErrAccountSchedulingChanged) {
					reqLog.Info("gateway.responses.account_reschedule_after_wait", zap.Int64("account_id", account.ID))
					fs.ExcludeAccount(account.ID)
					continue
				}
				reqLog.Warn("gateway.responses.account_recheck_after_wait_failed", zap.Int64("account_id", account.ID), zap.Error(err))
				h.responsesErrorResponse(c, http.StatusServiceUnavailable, "api_error", "Account scheduling state is unavailable")
				return
			}
		}
		admissionCtx := appscheduler.ContextWithSelectionProfitGate(requestCtx, selection)
		latest, vetoed, reason := h.gatewayService.GatewayProfitControlVetoLatest(admissionCtx, account)
		if vetoed {
			if accountReleaseFunc != nil {
				accountReleaseFunc()
			}
			reqLog.Debug("gateway.responses.account_slot_profit_vetoed", zap.Int64("account_id", account.ID), zap.String("reason", reason))
			if fs.RecordProfitVeto(account.ID) == FailoverExhausted {
				reqLog.Warn("gateway.responses.profit_veto_attempts_exhausted", zap.Int("profit_veto_count", fs.ProfitVetoCount()))
				h.responsesErrorResponse(c, http.StatusServiceUnavailable, "api_error", profitVetoExhaustedMessage)
				return
			}
			continue
		}
		account = latest
		selection.Account = latest
		accountReleaseFunc = wrapReleaseOnDone(slotCtx, accountReleaseFunc)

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
				respondCompositePoolAttemptPolicyFailure(c, compositePoolAttemptPolicyFailure{QuotaErr: err}, h.responsesErrorResponse)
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
			h.responsesErrorResponse(c, http.StatusForbidden, "permission_error", policyErr.Error())
			return
		} else if changed {
			forwardBody = policyBody
		}
		attemptCtx = bindAttemptEffort(attemptCtx, c, schedulingKey, account, body, false)
		var result *domain.ForwardResult
		setActualUpstreamEndpoint(c, "")
		if (routing.CompositePoolActive(selectionCtx) || fallbackSelected) && compositePoolAccountDelegatesResponsesToOpenAI(account) {
			delegatedForward = true
			if h.openAIGatewayService == nil {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				h.responsesErrorResponse(c, http.StatusServiceUnavailable, "api_error", "OpenAI compatibility service is unavailable")
				return
			}
			delegatedResult, err = h.openAIGatewayService.Forward(attemptCtx, c, account, forwardBody)
			result = adaptOpenAIForwardResultToForwardResult(delegatedResult)
			clearAttemptSafety(c, err)
			h.recordDelegatedCyberPolicyIfMarked(attemptCtx, c, apiKey, account, subscription, reqModel, body, err != nil && delegatedResult == nil, billingChannelMapping)
		} else if account.Platform == domain.PlatformGemini {
			if h.geminiCompatService == nil {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				h.responsesErrorResponse(c, http.StatusServiceUnavailable, "api_error", "Gemini compatibility service is unavailable")
				return
			}
			result, err = h.geminiCompatService.ForwardAsResponses(attemptCtx, c, account, forwardBody)
		} else if shouldUseAntigravityCompat(account) {
			if h.antigravityGatewayService == nil {
				h.responsesErrorResponse(c, http.StatusBadGateway, "upstream_error", "Antigravity compatibility service is not configured")
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				return
			}
			setActualUpstreamEndpoint(c, EndpointAntigravityGenerateContent)
			result, err = h.antigravityGatewayService.ForwardAsResponses(attemptCtx, c, account, forwardBody, parsedReq)
		} else {
			result, err = h.gatewayService.ForwardAsResponses(attemptCtx, c, account, forwardBody, parsedReq)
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
					reqLog.Error("gateway.responses.record_usage_failed",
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
				if h.gatewayService.IsDistillationGroupRequest(c, account) {
					h.handleResponsesFailoverExhausted(c, failoverErr, streamStarted)
					return
				}
				// Can't failover if streaming content already sent
				if c.Writer.Written() {
					streamStarted = true
				}
				if !openAIForwardMayFailover(c, writerSizeBeforeForward, failoverErr) {
					h.handleResponsesFailoverExhausted(c, failoverErr, true)
					return
				}
				action := fs.HandleFailoverError(requestCtx, h.gatewayService, account.ID, account.Platform, account.GetPoolModeRetryCount(), failoverErr)
				switch action {
				case FailoverContinue:
					continue
				case FailoverExhausted:
					h.handleResponsesFailoverExhausted(c, fs.LastFailoverErr, streamStarted)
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
			reqLog.Error("gateway.responses.forward_failed",
				zap.Int64("account_id", account.ID),
				zap.Bool("fallback_error_response_written", wroteFallback),
				zap.Bool("upstream_error_response_already_written", upstreamErrorAlreadyCommunicated),
				zap.Error(err),
			)
			// The committed response cannot fail over; route the client's retry
			// through scheduling instead of back to this sticky account.
			h.gatewayService.ReleaseStickySessionAfterCommittedNoContent(context.WithoutCancel(requestCtx), schedulingKey.GroupID, sessionHash, account.ID, err)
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

// responsesErrorResponse writes an error in OpenAI Responses API format.
func (h *GatewayHandler) responsesErrorResponse(c *gin.Context, status int, code, message string) {
	if gatewayprotocol.SSEStarted(c) {
		h.handleStreamingAwareError(c, status, code, message, true)
		return
	}
	markOpsLocalBusinessLimited429(c, status)
	c.JSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
	})
}

func (h *GatewayHandler) responsesInvalidRequestParamErrorResponse(c *gin.Context, status int, code, message, param string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
			"param":   param,
			"type":    "invalid_request_error",
		},
	})
}

// handleResponsesFailoverExhausted writes a failover-exhausted error in Responses format.
func (h *GatewayHandler) handleResponsesFailoverExhausted(c *gin.Context, lastErr *domain.UpstreamFailoverError, streamStarted bool) {
	if streamStarted {
		return // Can't write error after stream started
	}
	if lastErr != nil {
		copyFailoverRetryAfter(c, lastErr.ResponseHeaders)
	}
	if lastErr != nil && lastErr.IsOpenAIInvalidPromptPolicyError() {
		h.responsesErrorResponse(c, http.StatusBadRequest, "invalid_request_error", gatewayprotocol.OpenAIInvalidPromptPolicyClientMessage)
		return
	}
	if lastErr != nil && lastErr.IsCredentialFailure() {
		status, message := credentialFailoverClientResponse(lastErr)
		h.responsesErrorResponse(c, status, "server_error", message)
		return
	}
	statusCode := http.StatusBadGateway
	if lastErr != nil && lastErr.StatusCode > 0 {
		statusCode = lastErr.StatusCode
	}
	if lastErr != nil && gatewaycore.IsOpenAISilentRefusalErrorBody(lastErr.ResponseBody) {
		ops.SetOpsUpstreamError(c, statusCode, gatewaycore.OpenAISilentRefusalClientMessage(), "")
		h.responsesErrorResponse(c, http.StatusBadGateway, "upstream_error", gatewaycore.OpenAISilentRefusalClientMessage())
		return
	}
	h.responsesErrorResponse(c, statusCode, "server_error", "All available accounts exhausted")
}
