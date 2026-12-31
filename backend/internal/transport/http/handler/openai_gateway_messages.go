package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// Messages handles Anthropic Messages API requests routed to OpenAI platform.
// POST /v1/messages (when group platform is OpenAI)
func (h *OpenAIGatewayHandler) Messages(c *gin.Context) {
	streamStarted := false
	defer h.recoverAnthropicMessagesPanic(c, &streamStarted)

	requestStart := time.Now()

	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		h.anthropicErrorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}

	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		h.anthropicErrorResponse(c, http.StatusInternalServerError, "api_error", "User context not found")
		return
	}
	reqLog := requestLogger(
		c,
		"handler.openai_gateway.messages",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID),
	)

	// 检查分组是否允许 /v1/messages 调度
	if !allowOpenAICompatibleMessagesDispatch(c, apiKey) {
		h.anthropicErrorResponse(c, http.StatusForbidden, "permission_error",
			"This group does not allow /v1/messages dispatch")
		return
	}

	if !h.ensureResponsesDependencies(c, reqLog) {
		return
	}

	body, err := readLenientJSONRequestBodyWithPrealloc(c.Request, h.cfg)
	if err != nil {
		if maxErr, ok := extractMaxBytesError(err); ok {
			h.anthropicErrorResponse(c, http.StatusRequestEntityTooLarge, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
			return
		}
		if handleRequestBodyReadError(c, err) {
			return
		}
		status, message := requestBodyReadFailure(requestLogger(c, "handler.request_body"), c.Request, err)
		h.anthropicErrorResponse(c, status, "invalid_request_error", message)
		return
	}
	if len(body) == 0 {
		h.anthropicErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "Request body is empty")
		return
	}
	h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(body)))

	if !gjson.ValidBytes(body) {
		logRequestBodyParseFailure(reqLog, body, nil)
		h.anthropicErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body")
		return
	}

	modelResult := gjson.GetBytes(body, "model")
	if !modelResult.Exists() || modelResult.Type != gjson.String || modelResult.String() == "" {
		h.anthropicErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return
	}
	reqModel := modelResult.String()
	// Composite dispatch has already selected its final public alias.
	if apiKey.Group == nil || apiKey.Group.Platform != domain.PlatformComposite {
		if normalized := domain.NormalizeClaudeCodeLongContextModel(reqModel); normalized != reqModel && strings.TrimSpace(normalized) != "" {
			reqModel = normalized
			body = h.gatewayService.ReplaceModelInBody(body, reqModel)
		}
	}
	ensureCompositeTargetPlatform(c, apiKey, reqModel)
	if !openAICompatibleTextTargetAllowed(c, apiKey, reqModel) {
		h.anthropicErrorResponse(c, http.StatusBadRequest, "invalid_request_error", "Model is not supported by this OpenAI-compatible endpoint for composite groups")
		return
	}
	bindOpenAIReasoningEffortPolicyForMessagesRequest(c, apiKey, body)
	preferredMappedModel := resolveOpenAIMessagesDispatchMappedModelForContext(c, apiKey, reqModel)
	reqStream := gjson.GetBytes(body, "stream").Bool()

	reqLog = reqLog.With(zap.String("model", reqModel), zap.Bool("stream", reqStream))

	setOpsRequestContext(c, reqModel, reqStream)
	setOpsEndpointContext(c, "", int16(domain.RequestTypeFromLegacy(reqStream, false)))
	pricingCtx, pricingAt := h.gatewayService.WithOpenAIRequestPricingContext(c.Request.Context(), apiKey.GroupID)
	c.Request = c.Request.WithContext(pricingCtx)

	if decision := h.checkSecurityAudit(c, reqLog, apiKey, subject, domain.ContentModerationProtocolAnthropicMessages, reqModel, body); decision != nil && !decision.AllowNextStage {
		h.anthropicSecurityAuditError(c, decision)
		return
	}

	// 解析渠道级模型映射
	channelMappingMsg, _ := h.gatewayService.ResolveChannelMappingAndRestrict(c.Request.Context(), apiKey.GroupID, reqModel)
	if compositePoolAttemptPolicyApplies(c, apiKey) {
		channelMappingMsg = appbilling.ChannelMappingResult{MappedModel: reqModel}
	}
	routingModel := domain.NormalizeOpenAICompatRequestedModel(reqModel)
	if channelMappingMsg.Mapped {
		routingModel = domain.NormalizeOpenAICompatRequestedModel(channelMappingMsg.MappedModel)
	}
	mappedBodyForMessages := newOpenAIModelMappedBodyCache(body, h.gatewayService.ReplaceModelInBody)

	// 绑定错误透传服务，允许 service 层在非 failover 错误场景复用规则。
	if h.errorPassthroughService != nil {
		errorpolicy.BindErrorPassthroughService(c, h.errorPassthroughService)
	}

	subscription, _ := middleware2.GetSubscriptionFromContext(c)
	requestPlatform := openAICompatibleRequestPlatform(c.Request.Context(), apiKey)

	ops.SetOpsLatencyMs(c, ops.OpsAuthLatencyMsKey, time.Since(requestStart).Milliseconds())
	routingStart := time.Now()

	userReleaseFunc, acquired := h.acquireResponsesUserSlot(c, subject.UserID, subject.Concurrency, reqStream, &streamStarted, reqLog)
	if !acquired {
		return
	}
	if userReleaseFunc != nil {
		defer userReleaseFunc()
	}

	if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), apiKey.User, apiKey, apiKey.Group, subscription, gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)); err != nil {
		reqLog.Info("openai_messages.billing_eligibility_check_failed", zap.Error(err))
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		h.anthropicStreamingAwareError(c, status, code, message, streamStarted)
		return
	}
	inflightRelease, err := reserveInflightBalance(c.Request.Context(), h.billingCacheService, h.gatewayService, apiKey, subscription, tokenInflightEstimate(reqModel, body))
	if err != nil {
		reqLog.Info("openai_messages.inflight_balance_reservation_rejected", zap.Error(err))
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		h.anthropicStreamingAwareError(c, status, code, message, streamStarted)
		return
	}
	defer inflightRelease()

	sessionHash := h.gatewayService.GenerateSessionHashForRequest(c, apiKey.GroupID, body)
	defer h.gatewayService.ReleaseOpenAIContentSessionRequest(c.Request.Context(), apiKey.GroupID, sessionHash)
	promptCacheKey := h.gatewayService.ExtractSessionID(c, body)
	sessionHash, promptCacheKey = resolveOpenAIMessagesMetadataSession(sessionHash, promptCacheKey, reqModel, body)
	if h.rejectIfCyberSessionBlocked(c, apiKey, body, reqModel, cyberBlockFormatAnthropic) {
		return
	}

	maxAccountSwitches := h.maxAccountSwitches
	switchCount := 0
	var failedAccountIDs map[int64]struct{}
	profitVetoCount := 0
	// body is final here; hash it at most once per request, and only when a
	// usage or cyber-policy record needs it.
	usagePayloadHash := sync.OnceValue(func() string { return appbilling.HashUsageRequestPayload(body) })
	var sameAccountRetryCount map[int64]int
	var lastFailoverErr *domain.UpstreamFailoverError
	var oauth429FailoverState gatewaycore.OpenAIOAuth429FailoverState
	effectiveMappedModel := preferredMappedModel
	poolDenials := newCompositePoolPlatformDenials()

	for {
		if failoverClientGone(c) {
			return
		}
		currentRoutingModel := routingModel
		if effectiveMappedModel != "" {
			currentRoutingModel = effectiveMappedModel
		}
		reqLog.Debug("openai_messages.account_selecting", zap.Int("excluded_account_count", len(failedAccountIDs)))
		selection, scheduleDecision, err := h.gatewayService.SelectAccountWithSchedulerForCapability(
			accounttransport.WithOpenAIStreamScheduling(poolDenials.context(c.Request.Context()), reqStream),
			apiKey.GroupID,
			"", // no previous_response_id
			sessionHash,
			currentRoutingModel,
			failedAccountIDs,
			openaiws.OpenAIUpstreamTransportAny,
			domain.OpenAIEndpointCapabilityChatCompletions,
			false,
			false,
			true,
			requestPlatform,
		)
		if err != nil {
			if poolDenials.terminal(c.Request.Context(), err, lastFailoverErr) {
				respondCompositePoolAttemptPolicyFailure(c, poolDenials.last, func(c *gin.Context, status int, code, message string) {
					h.anthropicStreamingAwareError(c, status, code, message, streamStarted)
				})
				return
			}
			if failoverClientGone(c) {
				reqLog.Info("openai_messages.account_select_aborted_client_disconnected", zap.Error(err))
				return
			}
			reqLog.Warn("openai_messages.account_select_failed",
				zap.Error(openAICompatibleSelectionErrorForLog(err, requestPlatform)),
				zap.Int("excluded_account_count", len(failedAccountIDs)),
			)
			if errors.Is(err, appscheduler.ErrPriorityAdmissionUnavailable) {
				h.anthropicStreamingAwareError(c, http.StatusServiceUnavailable, "api_error", "Service temporarily unavailable, please retry later", streamStarted)
				return
			}
			if len(failedAccountIDs) == 0 || (poolDenials.last.ChannelRestricted && lastFailoverErr == nil) {
				if err != nil {
					cls := classifySelectionError(c, poolDenials.context(c.Request.Context()), h.gatewayService, apiKey, currentRoutingModel, reqModel, openAICompatibleRequestPlatform(c.Request.Context(), apiKey), err)
					cls = customizeCompositeNoAccountResponse(c, apiKey, err, cls)
					if !cls.ModelNotFound {
						markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
					}
					h.anthropicStreamingAwareError(c, cls.Status, cls.ErrType, cls.Message, streamStarted)
					return
				}
			} else {
				if lastFailoverErr != nil {
					h.handleAnthropicFailoverExhausted(c, lastFailoverErr, streamStarted)
				} else {
					h.anthropicStreamingAwareError(c, http.StatusBadGateway, "api_error", "Upstream request failed", streamStarted)
				}
				return
			}
		}
		if selection == nil || selection.Account == nil {
			cls := classifyOpenAICompatibleNoAccountErrorFromGin(c, h.gatewayService, apiKey, currentRoutingModel, reqModel)
			cls = customizeCompositeNoAccountResponse(c, apiKey, nil, cls)
			if !cls.ModelNotFound {
				markOpsRoutingCapacityLimited(c)
			}
			h.anthropicStreamingAwareError(c, cls.Status, cls.ErrType, cls.Message, streamStarted)
			return
		}
		account := selection.Account
		sessionHash = ensureOpenAIPoolModeSessionHash(sessionHash, account)
		reqLog.Debug("openai_messages.account_selected", zap.Int64("account_id", account.ID), zap.String("account_name", account.Name))
		_ = scheduleDecision
		setOpsSelectedAccount(c, account.ID, account.Platform)

		accountReleaseFunc, acquireOutcome := h.acquireResponsesAccountSlot(c, apiKey.GroupID, sessionHash, selection, reqStream, &streamStarted, reqLog)
		if acquireOutcome == accountSlotAcquireProfitVeto {
			if !recordOpenAIProfitVeto(&failedAccountIDs, account.ID, &profitVetoCount) {
				h.handleOpenAIProfitVetoExhausted(c, streamStarted, reqLog, profitVetoCount)
				return
			}
			continue
		}
		if acquireOutcome == accountSlotAcquireReschedule {
			addFailedAccountID(&failedAccountIDs, account.ID)
			continue
		}
		if acquireOutcome != accountSlotAcquireReady {
			return
		}
		account = selection.Account
		attemptCtx := c.Request.Context()
		attemptChannelMapping := channelMappingMsg
		if compositePoolAttemptPolicyApplies(c, apiKey) {
			policy := evaluateCompositePoolAttemptPolicy(attemptCtx, h.billingCacheService, h.gatewayService, apiKey, subscription, account, reqModel, false)
			if account.Platform == domain.PlatformOpenAI && !apiKey.Group.AllowMessagesDispatch {
				policy.Failure.MessagesDispatchForbidden = true
			}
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
			attemptCtx, attemptChannelMapping = policy.AttemptCtx, policy.Mapping
		}

		ops.SetOpsLatencyMs(c, ops.OpsRoutingLatencyMsKey, time.Since(routingStart).Milliseconds())
		forwardStart := time.Now()

		defaultMappedModel := strings.TrimSpace(effectiveMappedModel)
		// 应用渠道模型映射到请求体
		forwardBody := mappedBodyForMessages(attemptChannelMapping.Mapped, attemptChannelMapping.MappedModel)
		if policyBody, changed, policyErr := applyCompositePoolReasoningPolicy(c, c.Request.Context(), apiKey, account, forwardBody); policyErr != nil {
			if accountReleaseFunc != nil {
				accountReleaseFunc()
			}
			ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalPolicyDenied)
			h.anthropicStreamingAwareError(c, http.StatusForbidden, "permission_error", policyErr.Error(), streamStarted)
			return
		} else if changed {
			forwardBody = policyBody
		}
		if routing.CompositePoolActive(c.Request.Context()) {
			defaultMappedModel = ""
		}

		attemptCtx = bindAttemptEffort(attemptCtx, c, apiKey, account, body, true)
		writerSizeBeforeForward := gatewaycore.OpenAICompactKeepaliveAdjustedWrittenSize(c)
		result, err := func() (*domain.OpenAIForwardResult, error) {
			defer func() {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
			}()
			return h.gatewayService.ForwardAsAnthropic(attemptCtx, c, account, forwardBody, promptCacheKey, defaultMappedModel)
		}()
		cyberBlockKeyMsg, cyberPayloadHash := "", ""
		clearAttemptSafety(c, err)
		if gatewaycore.GetOpsCyberPolicy(c) != nil {
			updateMarkedOpenAIUsage(c, result)
			cyberBlockKeyMsg = gatewaycore.CyberSessionBlockKey(apiKey.ID, c, body)
			cyberPayloadHash = usagePayloadHash()
		}
		h.recordCyberPolicyIfMarkedWithUsageContext(attemptCtx, c, apiKey, account, subscription, reqModel, err != nil && result == nil, cyberBlockKeyMsg, clientRequestedUsageFields(c, attemptChannelMapping, reqModel, ""), cyberPayloadHash, body)
		forwardDurationMs := time.Since(forwardStart).Milliseconds()
		upstreamLatencyMs, _ := getContextInt64(c, ops.OpsUpstreamLatencyMsKey)
		responseLatencyMs := forwardDurationMs
		if upstreamLatencyMs > 0 && forwardDurationMs > upstreamLatencyMs {
			responseLatencyMs = forwardDurationMs - upstreamLatencyMs
		}
		ops.SetOpsLatencyMs(c, ops.OpsResponseLatencyMsKey, responseLatencyMs)
		if err == nil && result != nil && result.ImageCount <= 0 && result.FirstTokenMs != nil {
			ops.SetOpsLatencyMs(c, ops.OpsTimeToFirstTokenMsKey, int64(*result.FirstTokenMs))
		}
		if err != nil {
			if result == nil && h.handleOpenAIDispatchStop(c, err, streamStarted, true) {
				return
			}
			if settleMarkedOpenAIResult(c, result) {
				// The marked upstream result owns settlement, including partial usage.
			} else if result != nil && result.ImageCount > 0 {
				reqLog.Warn("openai_messages.forward_partial_error_with_image_result",
					zap.Int64("account_id", account.ID),
					zap.Int("image_count", result.ImageCount),
					zap.Error(err),
				)
			} else {
				var failoverErr *domain.UpstreamFailoverError
				if errors.As(err, &failoverErr) {
					if h.gatewayService.IsDistillationGroupRequest(c, account) {
						h.handleAnthropicFailoverExhausted(c, failoverErr, streamStarted)
						return
					}
					if failoverClientGone(c) {
						reqLog.Info("openai_messages.failover_aborted_client_disconnected",
							zap.Int64("account_id", account.ID),
							zap.Int("upstream_status", failoverErr.StatusCode),
						)
						return
					}
					if c.Writer.Written() {
						streamStarted = true
					}
					writerSizeAfterForward := gatewaycore.OpenAICompactKeepaliveAdjustedWrittenSize(c)
					if writerSizeAfterForward != writerSizeBeforeForward && result != nil && result.ClientOutputStarted {
						h.handleAnthropicFailoverExhausted(c, failoverErr, true)
						return
					}
					if h.isAnthropicClientFailoverError(failoverErr) {
						h.handleAnthropicFailoverExhausted(c, failoverErr, streamStarted)
						return
					}
					if writerSizeAfterForward != writerSizeBeforeForward {
						reqLog.Warn("openai_messages.retrying_after_pre_model_stream_error",
							zap.Int64("account_id", account.ID),
							zap.Int("writer_size_before", writerSizeBeforeForward),
							zap.Int("writer_size_after", writerSizeAfterForward),
							zap.Bool("retryable_on_same_account", failoverErr.RetryableOnSameAccount),
							zap.String("failover_message", strings.TrimSpace(gjson.GetBytes(failoverErr.ResponseBody, "error.message").String())),
							zap.Error(err),
						)
					}
					if failoverErr.ShouldReportAccountScheduleFailure() {
						h.gatewayService.ReportOpenAIAccountStreamScheduleResult(account.ID, account.GetMappedModel(currentRoutingModel), false, nil, reqStream)
					}
					if !failoverErr.ShouldRetryNextAccount() {
						h.handleAnthropicFailoverExhausted(c, failoverErr, streamStarted)
						return
					}
					// 池模式：同账号重试
					if failoverErr.RetryableOnSameAccount {
						retryLimit := account.GetPoolModeRetryCount()
						if retryCount, retry := tryIncrementSameAccountRetry(&sameAccountRetryCount, account.ID, retryLimit); retry {
							retryDelay := sameAccountRetryDelayFor(failoverErr, retryCount)
							reqLog.Warn("openai_messages.pool_mode_same_account_retry",
								zap.Int64("account_id", account.ID),
								zap.Int("upstream_status", failoverErr.StatusCode),
								zap.String("failover_message", strings.TrimSpace(gjson.GetBytes(failoverErr.ResponseBody, "error.message").String())),
								zap.Int("retry_limit", retryLimit),
								zap.Int("retry_count", retryCount),
								zap.Duration("retry_delay", retryDelay),
							)
							if !sleepWithContext(c.Request.Context(), retryDelay) {
								return
							}
							continue
						}
					}
					if failoverErr.Scope == domain.GatewayFailureScopeRequest && sessionHash != "" {
						c.Request = c.Request.WithContext(h.gatewayService.PreserveOpenAIStickyBindingForFailover(c.Request.Context(), apiKey.GroupID, sessionHash, account.ID))
					}
					h.gatewayService.RecordOpenAIAccountSwitch()
					addFailedAccountID(&failedAccountIDs, account.ID)
					lastFailoverErr = failoverErr
					if switchCount >= maxAccountSwitches {
						h.handleAnthropicFailoverExhausted(c, failoverErr, streamStarted)
						return
					}
					switchCount++
					if !failoverErr.IsOpenAIOAuthGatewayRateLimit() && h.gatewayService.ShouldStopOpenAIOAuth429Failover(account, failoverErr, switchCount, &oauth429FailoverState) {
						h.handleAnthropicFailoverExhausted(c, failoverErr, streamStarted)
						return
					}
					reqLog.Warn("openai_messages.upstream_failover_switching",
						zap.Int64("account_id", account.ID),
						zap.Int("upstream_status", failoverErr.StatusCode),
						zap.Int("switch_count", switchCount),
						zap.Int("max_switches", maxAccountSwitches),
					)
					continue
				}
				if result != nil && result.ClientDisconnect {
					reqLog.Info("openai_messages.client_disconnected",
						zap.Int64("account_id", account.ID),
						zap.Error(err),
					)
					return
				}

				if !skipOpenAIHTTPAccountReport(c, err) {
					h.gatewayService.ReportOpenAIAccountStreamScheduleResult(account.ID, account.GetMappedModel(currentRoutingModel), false, nil, reqStream)
				}

				wroteFallback := h.ensureAnthropicErrorResponse(c, streamStarted)
				reqLog.Warn("openai_messages.forward_failed",
					zap.Int64("account_id", account.ID),
					zap.Bool("fallback_error_response_written", wroteFallback),
					zap.Error(err),
				)
				return
			}
		}
		if !ops.IsClientRequestError(c) {
			if result != nil {
				h.gatewayService.ReportOpenAIAccountStreamScheduleResult(account.ID, account.GetMappedModel(currentRoutingModel), true, openAIFirstTokenForTTFT(result, false), reqStream)
			} else {
				h.gatewayService.ReportOpenAIAccountStreamScheduleResult(account.ID, account.GetMappedModel(currentRoutingModel), true, nil, reqStream)
			}
		}

		userAgent := c.GetHeader("User-Agent")
		clientIP := ip.GetClientIP(c)
		requestPayloadHash := usagePayloadHash()
		inboundEndpoint := GetInboundEndpoint(c)
		upstreamEndpoint := resolveOpenAIUpstreamEndpoint(c, account, result)
		quotaPlatform := gatewaycore.QuotaPlatform(attemptCtx, apiKey)
		sessionID := gatewaycore.ExtractClientSessionID(c)

		cyberBlocked := gatewaycore.GetOpsCyberPolicy(c) != nil
		channelUsageFields := clientRequestedUsageFields(c, attemptChannelMapping, reqModel, result.UpstreamModel)
		h.submitOpenAIUsageRecordTask(c.Request.Context(), result, func(ctx context.Context) {
			if err := h.gatewayService.RecordUsage(ctx, &gatewaycore.OpenAIRecordUsageInput{
				Result:             result,
				APIKey:             apiKey,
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
				PricingAt:          pricingAt,
				ChannelUsageFields: channelUsageFields,
				CyberBlocked:       cyberBlocked,
			}); err != nil {
				logger.L().With(
					zap.String("component", "handler.openai_gateway.messages"),
					zap.Int64("user_id", subject.UserID),
					zap.Int64("api_key_id", apiKey.ID),
					zap.Any("group_id", apiKey.GroupID),
					zap.String("model", reqModel),
					zap.Int64("account_id", account.ID),
				).Error("openai_messages.record_usage_failed", zap.Error(err))
			}
		})
		reqLog.Debug("openai_messages.request_completed",
			zap.Int64("account_id", account.ID),
			zap.Int("switch_count", switchCount),
		)
		return
	}
}

func resolveOpenAIMessagesMetadataSession(sessionHash, promptCacheKey, reqModel string, body []byte) (string, string) {
	// Anthropic metadata.user_id 只作为账号粘性信号。上游 GPT/Codex 缓存键
	// 交给 ForwardAsAnthropic 从 cache_control 或完整消息 digest 派生，避免
	// 固定 metadata key 压住后续 turn 的缓存滚动。
	if sessionHash != "" {
		return sessionHash, promptCacheKey
	}
	if userID := strings.TrimSpace(gjson.GetBytes(body, "metadata.user_id").String()); userID != "" {
		seed := reqModel + "-" + userID
		sessionHash = gatewayprotocol.DeriveSessionHashFromSeed(seed)
	}
	return sessionHash, promptCacheKey
}

// anthropicErrorResponse writes an error in Anthropic Messages API format.
func (h *OpenAIGatewayHandler) anthropicErrorResponse(c *gin.Context, status int, errType, message string) {
	h.anthropicErrorResponseWithCode(c, status, errType, "", message)
}

func (h *OpenAIGatewayHandler) anthropicErrorResponseWithCode(c *gin.Context, status int, errType, code, message string) {
	markOpsLocalBusinessLimited429(c, status)
	errorObject := gin.H{"type": errType, "message": message}
	if code != "" {
		errorObject["code"] = code
	}
	c.JSON(status, gin.H{"type": "error", "error": errorObject})
}

// anthropicStreamingAwareError handles errors that may occur during streaming,
// using Anthropic SSE error format.
func (h *OpenAIGatewayHandler) anthropicStreamingAwareError(c *gin.Context, status int, errType, message string, streamStarted bool) {
	markOpsLocalBusinessLimited429(c, status)
	if streamStarted {
		setSSEResponseHeaders(c)
		flusher, ok := c.Writer.(http.Flusher)
		if ok {
			errPayload, _ := json.Marshal(gin.H{
				"type": "error",
				"error": gin.H{
					"type":    errType,
					"message": message,
				},
			})
			fmt.Fprintf(c.Writer, "event: error\ndata: %s\n\n", errPayload) //nolint:errcheck
			flusher.Flush()
		}
		return
	}
	h.anthropicErrorResponse(c, status, errType, message)
}

// handleAnthropicFailoverExhausted maps upstream failover errors to Anthropic format.
func (h *OpenAIGatewayHandler) handleAnthropicFailoverExhausted(c *gin.Context, failoverErr *domain.UpstreamFailoverError, streamStarted bool) {
	if failoverErr != nil {
		ops.SetOpsUpstreamError(c, failoverErr.StatusCode, upstreamerror.ExtractUpstreamErrorMessage(failoverErr.ResponseBody), "")
		copyFailoverRetryAfter(c, failoverErr.ResponseHeaders)
		if failoverErr.Reason == gatewaycore.OpenAIWorkspaceIPDeniedReason {
			h.anthropicStreamingAwareError(c, http.StatusForbidden, "permission_error", gatewaycore.OpenAIWorkspaceIPDeniedMessage, streamStarted)
			return
		}
		if failoverErr.IsOpenAIOAuthGatewayRateLimit() {
			status := failoverErr.ClientStatusCode
			if status == 0 {
				status = http.StatusTooManyRequests
			}
			message := strings.TrimSpace(failoverErr.ClientMessage)
			if message == "" {
				message = "OpenAI OAuth account request rate limit exceeded"
			}
			errType := "rate_limit_error"
			if status == http.StatusServiceUnavailable {
				errType = "api_error"
			}
			h.anthropicStreamingAwareError(c, status, errType, message, streamStarted)
			return
		}
		if failoverErr.IsOpenAIInvalidPromptPolicyError() {
			h.anthropicStreamingAwareError(c, http.StatusBadRequest, "invalid_request_error", gatewayprotocol.OpenAIInvalidPromptPolicyClientMessage, streamStarted)
			return
		}
		if failoverErr.IsCredentialFailure() {
			status, message := credentialFailoverClientResponse(failoverErr)
			h.anthropicStreamingAwareError(c, status, "api_error", message, streamStarted)
			return
		}
		if status, errType, errMsg, ok := h.mapAnthropicFailoverBodyError(failoverErr); ok {
			h.anthropicStreamingAwareError(c, status, errType, errMsg, streamStarted)
			return
		}
	}
	status, errType, errMsg := h.mapUpstreamError(failoverErr.StatusCode)
	h.anthropicStreamingAwareError(c, status, errType, errMsg, streamStarted)
}

func (h *OpenAIGatewayHandler) isAnthropicClientFailoverError(failoverErr *domain.UpstreamFailoverError) bool {
	if failoverErr == nil || failoverErr.StatusCode < 400 || failoverErr.StatusCode >= 500 {
		return false
	}
	errType := strings.TrimSpace(gjson.GetBytes(failoverErr.ResponseBody, "error.type").String())
	return errType == "invalid_request_error"
}

func (h *OpenAIGatewayHandler) mapAnthropicFailoverBodyError(failoverErr *domain.UpstreamFailoverError) (int, string, string, bool) {
	if failoverErr == nil || len(failoverErr.ResponseBody) == 0 {
		return 0, "", "", false
	}
	errType := strings.TrimSpace(gjson.GetBytes(failoverErr.ResponseBody, "error.type").String())
	errMsg := strings.TrimSpace(gjson.GetBytes(failoverErr.ResponseBody, "error.message").String())
	if errType == "" || errMsg == "" {
		return 0, "", "", false
	}
	status := failoverErr.StatusCode
	if status < 400 || status >= 500 {
		status = http.StatusBadGateway
	}
	return status, errType, errMsg, true
}

// ensureAnthropicErrorResponse writes a fallback Anthropic error if no response was written.
func (h *OpenAIGatewayHandler) ensureAnthropicErrorResponse(c *gin.Context, streamStarted bool) bool {
	if c == nil || c.Writer == nil || c.Writer.Written() {
		return false
	}
	h.anthropicStreamingAwareError(c, http.StatusBadGateway, "api_error", "Upstream request failed", streamStarted)
	return true
}

func (h *OpenAIGatewayHandler) validateFunctionCallOutputRequest(c *gin.Context, body []byte, reqLog *zap.Logger) bool {
	if !gatewaycore.OpenAIRequestBodyMayHaveInputItemType(c, body, "function_call_output") ||
		!gjson.GetBytes(body, `input.#(type=="function_call_output")`).Exists() {
		return true
	}

	validation := gatewaycore.ValidateFunctionCallOutputContextBytes(body)
	if !validation.HasFunctionCallOutput {
		return true
	}

	previousResponseID := gatewayprotocol.OpenAIRequestBodyField(c, body, "previous_response_id").String()
	if strings.TrimSpace(previousResponseID) != "" || validation.HasToolCallContext {
		return true
	}

	if validation.HasFunctionCallOutputMissingCallID {
		reqLog.Warn("openai.request_validation_failed",
			zap.String("reason", "function_call_output_missing_call_id"),
		)
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "function_call_output requires call_id on HTTP requests; continuation via previous_response_id is only supported on Responses WebSocket v2")
		return false
	}
	if validation.HasItemReferenceForAllCallIDs {
		return true
	}

	reqLog.Warn("openai.request_validation_failed",
		zap.String("reason", "function_call_output_missing_item_reference"),
	)
	h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "function_call_output requires item_reference ids matching each call_id on HTTP requests; continuation via previous_response_id is only supported on Responses WebSocket v2")
	return false
}
