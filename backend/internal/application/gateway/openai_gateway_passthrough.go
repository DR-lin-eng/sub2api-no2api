package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

const openAIPassthroughTransportRetryReason domain.GatewayFailureReason = "openai_passthrough_transport_retry"

func markOpenAIPassthroughTransportRetry(err *domain.UpstreamFailoverError) {
	if err == nil {
		return
	}
	err.RetryableOnSameAccount = true
	err.Reason = openAIPassthroughTransportRetryReason
}

func (s *OpenAIGatewayService) forwardOpenAIPassthrough(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
	canonicalImageIntentBody []byte,
	reqModel string,
	attemptImageIntentInvalidated bool,
	reasoningEffort *string,
	reqStream bool,
	startTime time.Time,
) (*domain.OpenAIForwardResult, error) {
	responseHeaderSnapshot := cloneOpenAIUncommittedResponseHeaders(c)
	budget := openAIPassthroughBudgetForContext(c)
	replaySafe := openAIPassthroughRequestReplaySafe(
		c,
		reqModel,
		body,
		canonicalImageIntentBody,
		attemptImageIntentInvalidated,
	)
	setOpenAIStreamReplaySafe(c, replaySafe)
	resetOpenAITransportRetryState(c)
	agentTaskRecoveryTried := false
	var fingerprintIDs *codexFingerprintIDs
	if account != nil && account.Type == domain.AccountTypeOAuth &&
		(!gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) || s.codexFullSimulationEnabledForAccount(c, account)) {
		fingerprintIDs = resolveCodexFingerprintIDsFromGinContext(account, c)
	}
	// Reset the request-scoped plan even when this attempt uses an API-key or
	// legacy compact account. Failover reuses the Gin context across attempts.
	stageCodexFingerprintIDs(c, fingerprintIDs)
	compactModelFallbackRetried := false
	for completedRetries := 0; ; completedRetries++ {
		if completedRetries > 0 && ctx != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
		}
		result, err := s.forwardOpenAIPassthroughOnce(
			ctx,
			c,
			account,
			body,
			canonicalImageIntentBody,
			reqModel,
			attemptImageIntentInvalidated,
			reasoningEffort,
			reqStream,
			startTime,
			&agentTaskRecoveryTried,
			fingerprintIDs,
			budget,
			&compactModelFallbackRetried,
			replaySafe,
		)
		if IsOpenAIDispatchStopped(err) {
			return result, err
		}
		if signal, ok := asOpenAICompactFallbackSignal(err); ok && !gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) {
			// Legacy /compact already selected its compact model inside the
			// attempt. Comparing the original client body would resend it.
			retryBody, fallbackModel, retry := s.prepareOpenAICompactFallbackRetry(
				ctx, c, account, reqModel, body, http.StatusBadRequest, signal.message, signal.payload, compactModelFallbackRetried,
			)
			if retry {
				body = retryBody
				attemptImageIntentInvalidated = true
				reasoningEffort = extractOpenAIReasoningEffortFromBody(body, fallbackModel, reqModel)
				compactModelFallbackRetried = true
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI passthrough] retrying compact request with fallback model: %s", fallbackModel)
				continue
			}
		}
		err = normalizeOpenAIPassthroughRetrySafety(err, replaySafe)
		if err != nil && replaySafe {
			if retry, retryErr := s.retryOpenAIHTTP200Failure(ctx, c, account, body, canonicalImageIntentBody, nil, err); retryErr != nil {
				return result, retryErr
			} else if retry {
				continue
			}
		}
		if err == nil {
			if replaySafe && openAITransportTimeoutPending(c) {
				s.ClearAccountSchedulingBlockIfReason(account.ID, "transport_timeout")
			}
			resetOpenAITransportRetryState(c)
			return result, nil
		}
		restoreOpenAIUncommittedResponseHeaders(c, responseHeaderSnapshot)

		if ctx != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return result, ctxErr
			}
		}
		var failoverErr *domain.UpstreamFailoverError
		if !errors.As(err, &failoverErr) || !failoverErr.RetryableOnSameAccount {
			return result, err
		}
		if failoverErr.Reason != openAIPassthroughTransportRetryReason {
			return result, err
		}
		if completedRetries >= len(openAIPassthroughTransportRetryBackoffs) {
			// The service has exhausted the same-account retry budget. The handler
			// must switch accounts immediately instead of applying its pool retry.
			failoverErr.RetryableOnSameAccount = false
			if replaySafe && openAITransportTimeoutPending(c) {
				s.BlockAccountScheduling(account, time.Now().Add(gatewayprotocol.OpenAITransportTimeoutRuntimeCooldown), "transport_timeout")
			}
			resetOpenAITransportRetryState(c)
			return result, err
		}

		delay := openAIPassthroughTransportRetryBackoffs[completedRetries]
		logger.FromContext(ctx).With(
			zap.String("component", "service.openai_gateway"),
			zap.Int64("account_id", account.ID),
			zap.Int("retry_count", completedRetries+1),
			zap.Int("retry_max", len(openAIPassthroughTransportRetryBackoffs)),
			zap.Duration("retry_delay", delay),
			zap.Error(err),
		).Warn("openai.passthrough_response_retry")
		if waitErr := waitOpenAITransportRetry(ctx, delay); waitErr != nil {
			return result, waitErr
		}
	}
}

func (s *OpenAIGatewayService) forwardOpenAIPassthroughOnce(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
	canonicalImageIntentBody []byte,
	reqModel string,
	attemptImageIntentInvalidated bool,
	reasoningEffort *string,
	reqStream bool,
	startTime time.Time,
	agentTaskRecoveryTried *bool,
	fingerprintIDs *codexFingerprintIDs,
	budget *openAIPassthroughRetryBudget,
	compactModelFallbackRetried *bool,
	replaySafe bool,
) (*domain.OpenAIForwardResult, error) {
	compactModelRewritten := false
	if !*compactModelFallbackRetried && gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) {
		compactMappedModel := s.resolveOpenAICompactFallbackModel(account, reqModel)
		if compactMappedModel != "" && compactMappedModel != reqModel {
			nextBody, setErr := sjson.SetBytes(body, "model", compactMappedModel)
			if setErr != nil {
				return nil, fmt.Errorf("set compact passthrough model: %w", setErr)
			}
			body = nextBody
			compactModelRewritten = true
			attemptImageIntentInvalidated = true
		}
	}
	if account != nil && account.Platform == domain.PlatformOpenAI {
		if sanitized, changed, sanitizeErr := sanitizeOpenAIResponsesRequestAccessPrograms(c, body); sanitizeErr != nil {
			return nil, sanitizeErr
		} else if changed {
			body = sanitized
		}
	}
	promptCacheKey := openAIPassthroughTurnStateKey(c, account, body)

	if account != nil && (account.Type == domain.AccountTypeOAuth || account.UsesOpenAICodexProtocol()) {

		if isOpenAICodexModel(reqModel) && !gjson.GetBytes(body, "instructions").Exists() {
			resolvedModel := domain.NormalizeOpenAIModelForUpstream(account, reqModel)
			if resolvedModel == "" {
				resolvedModel = reqModel
			}
			nextBody, setErr := sjson.SetBytes(body, "instructions", DefaultCodexSynthInstructions(resolvedModel))
			if setErr != nil {
				return nil, fmt.Errorf("set passthrough codex instructions: %w", setErr)
			}
			body = nextBody
		}

		normalizedBody, normalized, err := normalizeOpenAIPassthroughOAuthBody(body, gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c))
		if err != nil {
			return nil, err
		}
		if normalized {
			body = normalizedBody
		}
		if account.IsOpenAIOAuth() {
			responsesLite := isOpenAIResponsesLiteHeader(c.GetHeader(gatewayprotocol.ResponsesLiteHeader)) || isOpenAIResponsesLiteWebSocketPayload(body)
			replayBody, replayChanged, replayErr := normalizeOpenAIOAuthReplayHistoryForAccount(body, account, gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c), responsesLite)
			if replayErr != nil {
				return nil, fmt.Errorf("normalize passthrough Responses replay history: %w", replayErr)
			}
			if replayChanged {
				body = replayBody
			}
		}
		if !gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) || (fingerprintIDs != nil && fingerprintIDs.fullSimulation) {
			fingerprintedBody, fingerprinted, fingerprintErr := applyCodexFingerprintClientMetadataToBody(body, fingerprintIDs, c)
			if fingerprintErr != nil {
				return nil, fingerprintErr
			}
			if fingerprinted {
				body = fingerprintedBody
			}
		}
		// The OAuth upstream requires stream=true, but the downstream response
		// shape follows the client's original stream flag. The caller already
		// captured that flag before normalization; compact requests are always
		// unary.
		if gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) {
			reqStream = false
		}
	}

	sanitizedBody, sanitized, err := sanitizeEmptyBase64InputImagesInOpenAIBody(body)
	if err != nil {
		return nil, err
	}
	if sanitized {
		body = sanitizedBody
	}

	// Apply OpenAI fast policy to the passthrough body (filter/block by service_tier).
	// 统一使用 upstream 视角的 model：透传路径下 body 已经过 compact 映射 +
	// OAuth normalize，body 中的 model 字段即上游真正会看到的 slug。
	// 这样可以与 chat-completions / messages / native /responses 入口的
	// upstreamModel 保持一致，避免 whitelist 命中差异。当 body 中没有
	// model 字段时退回 reqModel。
	policyModel := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	if policyModel == "" {
		policyModel = reqModel
	}
	checked, policyErr := s.prepareGPT63HTTP(ctx, c, account, body, policyModel, gpt63Passthrough, nil)
	if policyErr != nil {
		return nil, policyErr
	}
	if compactModelRewritten || (len(checked) > 0 && &checked[0] != &body[0]) {
		body = checked
		reasoningEffort = gatewayprotocol.ApplyThinkingEnabledFallback(extractOpenAIReasoningEffortFromBody(body, policyModel, reqModel), body, policyModel)
	}
	updatedBody, policyErr := s.ApplyOpenAIFastPolicyToBody(ctx, account, policyModel, body)
	if policyErr != nil {
		var blocked *OpenAIFastBlockedError
		if errors.As(policyErr, &blocked) {
			WriteOpenAIFastPolicyBlockedResponse(c, blocked)
		}
		return nil, policyErr
	}
	body = updatedBody

	apiKey := gatewayprotocol.GetAPIKeyFromContext(c)
	// 同一 attempt 的最终 model/body 只判定一次，权限检查与后续图片状态设置共用该结果。
	imageIntent := resolveOpenAIPassthroughImageIntent(
		c,
		reqModel,
		canonicalImageIntentBody,
		policyModel,
		body,
		attemptImageIntentInvalidated,
		IsImageGenerationIntent,
	)
	if imageIntent && !gatewayprotocol.GroupAllowsImageGeneration(gatewayprotocol.ApiKeyGroup(apiKey)) {
		ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusForbidden, gin.H{
			"error": gin.H{
				"type":    "permission_error",
				"message": gatewayprotocol.ImageGenerationPermissionMessage(),
			},
		})
		return nil, errors.New("image generation disabled for group")
	}
	imageBillingModel := ""
	imageSizeTier := ""
	imageInputSize := ""
	if imageIntent {
		var imageCfgErr error
		imageCfg, imageCfgErr := resolveOpenAIResponsesImageBillingConfigDetailedFromBody(body, reqModel)
		if imageCfgErr != nil {
			ops.InternalSetOpsUpstreamError(c, http.StatusBadRequest, imageCfgErr.Error(), "")
			c.JSON(http.StatusBadRequest, gin.H{
				"error": gin.H{
					"type":    "invalid_request_error",
					"message": imageCfgErr.Error(),
					"param":   "size",
				},
			})
			return nil, imageCfgErr
		}
		imageBillingModel = imageCfg.Model
		imageSizeTier = imageCfg.SizeTier
		imageInputSize = imageCfg.InputSize
	}

	logger.LegacyPrintf("service.openai_gateway",
		"[OpenAI 自动透传] 命中自动透传分支: account=%d name=%s type=%s model=%s stream=%v",
		account.ID,
		account.Name,
		account.Type,
		reqModel,
		reqStream,
	)
	if reqStream && c != nil && c.Request != nil {
		if timeoutHeaders := collectOpenAIPassthroughTimeoutHeaders(c.Request.Header); len(timeoutHeaders) > 0 {
			streamWarnLogger := logger.FromContext(ctx).With(
				zap.String("component", "service.openai_gateway"),
				zap.Int64("account_id", account.ID),
				zap.Strings("timeout_headers", timeoutHeaders),
			)
			if s.isOpenAIPassthroughTimeoutHeadersAllowed() {
				streamWarnLogger.Warn("OpenAI passthrough 透传请求包含超时相关请求头，且当前配置为放行，可能导致上游提前断流")
			} else {
				streamWarnLogger.Warn("OpenAI passthrough 检测到超时相关请求头，将按配置过滤以降低断流风险")
			}
		}
	}

	// Protect the credential lookup as well as the later upstream header wait.
	defer s.StartOpenAIResponsePreparationKeepalive(ctx, c, account, reqStream)()
	token, _, err := s.openAIInferenceCredential(ctx, account)
	if err != nil {
		return nil, err
	}

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	if c != nil {
		c.Set("openai_passthrough", true)
		setOpenAIHTTPToolResultRetry(c, account, body)
	}

	var resp *http.Response
	reasoningEffortValue := ""
	if reasoningEffort != nil {
		reasoningEffortValue = strings.TrimSpace(*reasoningEffort)
	}
	firstOutputTimeout := time.Duration(0)
	if reqStream && account != nil && account.Platform == domain.PlatformOpenAI {
		firstOutputTimeout = s.openAIFirstOutputTimeoutWithContext(ctx, reasoningEffortValue)
	}
	var actualModel string
	openAIAuthRecoveryTried := false
	for {
		upstreamCtx, releaseUpstreamCtx := detachOpenAIUpstreamContext(ctx, account)
		var headerGuard *openAIFirstOutputHeaderGuard
		if firstOutputTimeout > 0 {
			upstreamCtx, headerGuard = newOpenAIFirstOutputHeaderGuard(
				upstreamCtx, releaseUpstreamCtx, startTime.Add(firstOutputTimeout),
			)
		}
		syncOpenAIResponsesInstructionsEcho(c, body)
		upstreamReq, buildErr := s.buildUpstreamRequestOpenAIPassthroughWithFingerprint(upstreamCtx, c, account, body, token, fingerprintIDs)
		if headerGuard == nil {
			releaseUpstreamCtx()
		}
		if buildErr != nil {
			if headerGuard != nil {
				headerGuard.close()
			}
			return nil, buildErr
		}
		attempt, maxAttempts, reserved := budget.reserve()
		if !reserved {
			used, limit := budget.snapshot()
			if used == 0 {
				used = attempt
			}
			if limit == 0 {
				limit = maxAttempts
			}
			if headerGuard != nil {
				headerGuard.close()
			}
			if replaySafe && openAITransportTimeoutPending(c) {
				s.BlockAccountScheduling(account, time.Now().Add(gatewayprotocol.OpenAITransportTimeoutRuntimeCooldown), "transport_timeout")
				resetOpenAITransportRetryState(c)
			}
			logger.FromContext(ctx).With(
				zap.String("component", "service.openai_gateway"),
				zap.Int64("account_id", account.ID),
				zap.Int("attempts_used", used),
				zap.Int("attempt_budget", limit),
			).Warn("openai.passthrough_attempt_budget_exhausted")
			return nil, budget.exhaustedError()
		}

		actualModel = strings.TrimSpace(gjson.GetBytes(body, "model").String())
		if actualModel == "" {
			actualModel = strings.TrimSpace(reqModel)
		}
		if c != nil {
			c.Set(ops.OpsUpstreamModelKey, actualModel)
		}
		// Route preparation already installed a fresh observer for attempt 1.
		if attempt > 1 || gatewayprotocol.UpstreamResponseModelObserverFromContext(c) == nil {
			beginAccountUpstreamResponseModelObservation(c, account)
		}
		upstreamStart := time.Now()
		resp, err = s.doOpenAIResponsesWithCompressionRecovery(ctx, c, upstreamReq, proxyURL, account, reqStream, canonicalImageIntentBody, budget)
		if IsOpenAIDispatchStopped(err) || isOpenAIOAuthPrincipalChangedError(err) {
			if headerGuard != nil {
				headerGuard.close()
			}
			return nil, err
		}
		ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
		if headerGuard != nil && headerGuard.stopHeaderWait() {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			headerGuard.close()
			return nil, s.newOpenAIFirstOutputTimeoutError(
				ctx, c, account, startTime, reqModel, reasoningEffortValue,
				firstOutputTimeout, "passthrough_response_headers", nil,
			)
		}
		if err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			if headerGuard != nil {
				headerGuard.close()
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			// Transport-level failure (proxy/DNS/TCP/TLS — no HTTP response). Convert to
			// a failover so the handler switches to a healthy account, and temporarily
			// unschedule the account on durable faults (e.g. rejected proxy credentials).
			transportCtx := ctx
			if replaySafe && isOpenAITransportTimeout(err) && !accounttransport.IsOpenAIStreamResponseHeaderTimeout(err) {
				markOpenAITransportTimeoutPending(c)
				transportCtx = withOpenAITransportRetryCandidate(ctx)
			}
			failoverErr := s.handleOpenAIUpstreamTransportError(transportCtx, c, account, err, true)
			if typed, ok := failoverErr.(*domain.UpstreamFailoverError); ok && !gatewayprotocol.ClassifyOpenAITransportError(err).Persistent() {
				markOpenAIPassthroughTransportRetry(typed)
			}
			return nil, failoverErr
		}
		if headerGuard != nil {
			resp.Body = &openAIRequestContextReadCloser{ReadCloser: resp.Body, cleanup: headerGuard.close}
		}
		if resp.StatusCode < http.StatusBadRequest {
			break
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			_ = resp.Body.Close()
			return nil, ctxErr
		}

		// Keep a bounded replayable error body for the ordinary handler.
		probeBody, upstreamMsg, complete := s.readOpenAIUpstreamErrorWithCompleteness(resp)
		if denied := openAIWorkspaceIPFailure(account, resp.StatusCode, resp.Header, probeBody); denied != nil {
			return nil, denied
		}
		if resp.StatusCode >= 500 && openAIHTTPToolResultRetry(c, account, probeBody) {
			return nil, s.toolResultFailover(ctx, c, account, resp.Header, probeBody, reqModel)
		}
		if retryBody, fallbackModel, retry := s.prepareOpenAICompactFallbackRetry(
			ctx, c, account, reqModel, body, resp.StatusCode, upstreamMsg, probeBody, *compactModelFallbackRetried || !complete,
		); retry {
			body = retryBody
			reasoningEffort = extractOpenAIReasoningEffortFromBody(body, fallbackModel, reqModel)
			reasoningEffortValue = ""
			if reasoningEffort != nil {
				reasoningEffortValue = *reasoningEffort
			}
			*compactModelFallbackRetried = true
			continue
		}
		if agentTaskRecoveryTried != nil && !*agentTaskRecoveryTried && s.isAgentIdentityAccount(ctx, account) && openaiupstream.IsAgentIdentityTaskInvalidHTTPResponse(resp.StatusCode, probeBody) {
			*agentTaskRecoveryTried = true
			expectedTaskID := account.GetCredential("task_id")
			if recoveryErr := s.recoverAgentIdentityTask(ctx, account, expectedTaskID); recoveryErr != nil {
				return nil, fmt.Errorf("agent identity task recovery failed: %w", recoveryErr)
			}
			continue
		}
		if !openAIAuthRecoveryTried && s.openAITokenProvider != nil &&
			shouldRefreshOpenAIOAuth401(account, resp.StatusCode, probeBody) {
			openAIAuthRecoveryTried = true
			if refreshedToken, refreshErr := s.tryRefreshOpenAIRequestToken(ctx, c, account, "http_passthrough"); refreshErr != nil {
				return nil, refreshErr
			} else if refreshedToken != "" {
				_ = resp.Body.Close()
				token = refreshedToken
				continue
			}
		}

		if next, retry, retryErr := retryAccountBoundHistory(ctx, c, resp.StatusCode, complete, body, probeBody); retryErr != nil {
			return nil, retryErr
		} else if retry {
			body = next
			continue
		}

		// Retry account failures before committing downstream output. Deterministic
		// request errors are returned directly without exhausting the account pool.
		if !markUpstreamSafety(c, account, resp.StatusCode, probeBody, resp.Header.Get("x-request-id"), reqModel) && gatewayprotocol.GetOpsOpenAISafety(c) == nil && shouldFailoverOpenAIPassthroughResponse(account, resp.StatusCode, probeBody) {
			return nil, s.handleFailoverErrorResponsePassthrough(ctx, resp, c, account, body, probeBody)
		}
		return nil, s.handleErrorResponsePassthrough(ctx, resp, c, account, body, probeBody)
	}
	defer func() { _ = resp.Body.Close() }()
	serviceTier := extractOpenAIServiceTierFromBody(body)
	responseCtx := ctx
	if replaySafe {
		responseCtx = withOpenAITransportRetryCandidate(ctx)
	}

	// Error cooldowns must use the exact body model, including passthrough.
	var usage *domain.OpenAIUsage
	var firstTokenMs *int
	responseID := ""
	imageCount := 0
	var imageOutputSizes []string
	if reqStream {
		result, err := s.handleStreamingResponsePassthrough(
			responseCtx, resp, c, account, startTime, reqModel, actualModel, reasoningEffortValue,
		)
		if err != nil {
			if result != nil && openAIResponseHasReportedUsage(result.usage) {
				if _, compact := asOpenAICompactFallbackSignal(err); compact {
					return nil, fmt.Errorf("compact stream reported usage before failure: %s", err)
				}
				var failover *domain.UpstreamFailoverError
				if errors.As(err, &failover) && failover.Reason == openAIHTTP200GenericFailureReason {
					failover.Reason = ""
				}
			}
			return nil, err
		}
		usage = result.usage
		firstTokenMs = result.firstTokenMs
		responseID = strings.TrimSpace(result.responseID)
		imageCount = result.imageCount
		imageOutputSizes = result.imageOutputSizes
	} else {
		result, err := s.handleNonStreamingResponsePassthrough(responseCtx, resp, c, account, reqModel, actualModel)
		if err != nil {
			return nil, err
		}
		usage = result.usage
		responseID = strings.TrimSpace(result.responseID)
		imageCount = result.imageCount
		imageOutputSizes = result.imageOutputSizes
	}
	if account.IsOpenAIOAuth() {
		if turnState := extractOpenAICodexTurnState(resp.Header); turnState != "" {
			s.bindOpenAICompatSessionTurnState(ctx, c, account, promptCacheKey, turnState)
			s.bindOpenAIHTTPSharedTurnState(ctx, c, account, body, turnState)
		}
	}
	s.bindHTTPResponseAccount(ctx, c, account, responseID)

	// 排除 spark 影子:其 codex_* 仅由 QueryUsage(/wham/usage bengalfox)更新(外审第7轮 P1)。
	if !account.IsShadow() {
		if snapshot := gatewayprotocol.ParseCodexRateLimitHeaders(resp.Header); snapshot != nil {
			s.updateCodexUsageSnapshot(ctx, account.ID, snapshot)
		}
	}

	if usage == nil {
		usage = &domain.OpenAIUsage{}
	}

	forwardResult := &domain.OpenAIForwardResult{
		ResponseHeaders:               resp.Header,
		RequestID:                     resp.Header.Get("x-request-id"),
		ResponseID:                    responseID,
		Usage:                         *usage,
		Model:                         reqModel,
		HTTPPassthrough:               true,
		UpstreamModel:                 actualModel,
		UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),
		ServiceTier:                   serviceTier,
		ReasoningEffort:               reasoningEffort,
		Stream:                        reqStream,
		OpenAIWSMode:                  false,
		Duration:                      time.Since(startTime),
		FirstTokenMs:                  firstTokenMs,
		OpenAITiming:                  observedOpenAITiming(c),
	}
	if imageCount > 0 {
		forwardResult.ImageCount = imageCount
		forwardResult.ImageSize = imageSizeTier
		forwardResult.ImageInputSize = imageInputSize
		forwardResult.ImageOutputSizes = imageOutputSizes
		forwardResult.BillingModel = imageBillingModel
	}
	return forwardResult, nil
}
