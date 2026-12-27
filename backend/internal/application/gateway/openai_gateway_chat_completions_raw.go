package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

// openaiCCRawAllowedHeaders 是 CC 直转路径专用的客户端 header 透传白名单。
//
// **关键**：不能复用 openaiAllowedHeaders——后者含 Codex 客户端专属 header
// （originator / session_id / x-codex-turn-state / x-codex-turn-metadata / conversation_id），
// 这些在 ChatGPT OAuth 上游是必需的，但透传给 DeepSeek/Kimi/GLM 等第三方
// OpenAI 兼容上游会造成：
//   - 完全忽略（多数友好厂商）——隐性污染上游统计
//   - 400 "unknown parameter"（严格上游）——可见错误
//
// 这里仅放行通用 HTTP header；content-type / authorization / accept 由上下文
// 显式设置，不依赖透传。
//
// 参见决策记录：
// pensieve/short-term/maxims/dont-reuse-shared-headers-whitelist-across-different-upstream-trust-domains
var openaiCCRawAllowedHeaders = map[string]bool{
	"accept-language": true,
	"user-agent":      true,
}

// forwardAsRawChatCompletions 直转客户端的 Chat Completions 请求到上游
// `{base_url}/v1/chat/completions`，**不**做 CC↔Responses 协议转换。
//
// 适用场景：account.platform=openai && account.type=apikey && 上游已被探测确认
// 不支持 /v1/responses 端点（如 DeepSeek/Kimi/GLM/Qwen 等第三方 OpenAI 兼容上游）。
//
// 与 ForwardAsChatCompletions 的关键差异：
//
//   - 不调用 apicompat.ChatCompletionsToResponses，body 仅做模型 ID 改写
//   - 上游 URL 拼到 /v1/chat/completions 而非 /v1/responses
//   - 流式响应 SSE 直接透传给客户端（上游 chunk 已是 CC 格式）
//   - 非流式响应 JSON 直接透传，仅按需提取 usage
//   - 不应用 codex OAuth transform（APIKey 路径无 OAuth）
//   - 不注入 prompt_cache_key（OAuth 专属机制）
//
// 调用入口：openai_gateway_chat_completions.go::ForwardAsChatCompletions
// 在函数顶部按 openai_compat.ShouldUseResponsesAPI 分流。
func (s *OpenAIGatewayService) forwardAsRawChatCompletions(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
	defaultMappedModel string,
) (*domain.OpenAIForwardResult, error) {
	return s.forwardAsRawChatCompletionsWithStartTime(ctx, c, account, body, defaultMappedModel, time.Now())
}

func (s *OpenAIGatewayService) forwardAsRawChatCompletionsWithStartTime(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, defaultMappedModel string, startTime time.Time) (*domain.OpenAIForwardResult, error) {
	SetActualOpenAIUpstreamEndpoint(c, grokChatRawEndpoint)

	// 1. Parse minimal fields needed for routing/billing
	originalModel := gjson.GetBytes(body, "model").String()
	if originalModel == "" {
		writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return nil, fmt.Errorf("missing model in request")
	}
	clientStream := gjson.GetBytes(body, "stream").Bool()

	// 1b. Extract service tier from the raw body before any transformation.
	serviceTier := extractOpenAIServiceTierFromBody(body)

	// 2. Resolve model mapping (same as ForwardAsChatCompletions)
	billingModel := domain.ResolveOpenAIForwardModel(account, originalModel, defaultMappedModel)
	upstreamModel := domain.NormalizeOpenAIModelForUpstream(account, billingModel)
	body, effortErr := s.prepareGPT63HTTP(ctx, c, account, body, upstreamModel, gpt63ChatOnly, writeChatCompletionsError)
	if effortErr != nil {
		return nil, effortErr
	}

	modelCtx := ctx
	grokCacheIdentity := ""
	if account.Platform == domain.PlatformGrok {
		modelCtx = withGrokTeamRateLimitModel(ctx, upstreamModel)
		// Resolve before image bridging or other body rewrites so the fallback is
		// anchored to the client's stable conversation prefix.
		grokCacheIdentity = gatewayprotocol.ResolveGrokCacheIdentity(c, body, "", upstreamModel)
	}
	if requiresResponsesForToolCalls(upstreamModel) && (len(gjson.GetBytes(body, "tools").Array()) > 0 || len(gjson.GetBytes(body, "functions").Array()) > 0) {
		err := fmt.Errorf("%s requires Responses for tool calls; this account only supports Chat Completions", domain.NormalizeKnownOpenAICodexModel(upstreamModel))
		writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, err
	}
	reasoningEffort := extractOpenAIReasoningEffortFromBody(body, upstreamModel, billingModel, originalModel)
	// 国产模型默认 effort 补充：需要 mappedModel 判定，推迟到 billingModel 算出之后。
	reasoningEffort = gatewayprotocol.ApplyThinkingEnabledFallback(reasoningEffort, body, billingModel)

	// 3. Rewrite model in body (no protocol conversion)
	upstreamBody := body
	if upstreamModel != originalModel {
		upstreamBody = approuting.ReplaceModelInBody(body, upstreamModel)
	}
	if domain.IsOpenAIGPT62Model(upstreamModel) || domain.IsOpenAIGPT63Model(upstreamModel) {
		for _, field := range []string{"temperature", "top_p", "logprobs", "top_logprobs"} {
			var stripErr error
			upstreamBody, stripErr = sjson.DeleteBytes(upstreamBody, field)
			if stripErr != nil {
				return nil, fmt.Errorf("remove unsupported OpenAI reasoning parameter %s: %w", field, stripErr)
			}
		}
	}
	if rawEffort := gjson.GetBytes(upstreamBody, "reasoning_effort").String(); rawEffort != "" {
		if gatewayprotocol.IsOpenAIReasoningOnlyModel(upstreamModel) {
			if normalizedEffort := gatewayprotocol.NormalizeOpenAIReasoningEffortForModel(rawEffort, upstreamModel); normalizedEffort != "" && normalizedEffort != rawEffort {
				var normalizeErr error
				upstreamBody, normalizeErr = sjson.SetBytes(upstreamBody, "reasoning_effort", normalizedEffort)
				if normalizeErr != nil {
					return nil, fmt.Errorf("normalize OpenAI reasoning effort: %w", normalizeErr)
				}
			}
		}
	}
	if normalizedBody, normalized := NormalizeGLMOpenAIReasoningEffort(upstreamBody, upstreamModel); normalized {
		upstreamBody = normalizedBody
	}
	if account.Platform == domain.PlatformGrok {
		normalizedGrokBody, normalizeErr := gatewayprotocol.NormalizeGrokReasoningEffortFields(upstreamBody, upstreamModel)
		if normalizeErr != nil {
			return nil, fmt.Errorf("normalize Grok reasoning effort: %w", normalizeErr)
		}
		upstreamBody = normalizedGrokBody
		cleanedBody, sanitizeErr := gatewayprotocol.SanitizeGrokResponsesUnsupportedFields(upstreamBody)
		if sanitizeErr != nil {
			return nil, fmt.Errorf("sanitize Grok unsupported fields: %w", sanitizeErr)
		}
		upstreamBody = cleanedBody
	}

	if account.IsCNProvider() {
		normalized, capErr := finalCNEffort(ctx, c, account, upstreamBody, upstreamModel, false, writeChatCompletionsError)
		if capErr != nil {
			return nil, capErr
		}
		upstreamBody = normalized
		if effective := extractOpenAIReasoningEffortFromBody(upstreamBody, upstreamModel); effective != nil {
			reasoningEffort = effective
		}
	}
	// 4. Apply OpenAI fast policy on the CC body
	updatedBody, policyErr := s.ApplyOpenAIFastPolicyToBody(ctx, account, upstreamModel, upstreamBody)
	if policyErr != nil {
		var blocked *OpenAIFastBlockedError
		if errors.As(policyErr, &blocked) {
			ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalPolicyDenied)
			writeChatCompletionsError(c, http.StatusForbidden, "permission_error", blocked.Message)
		}
		return nil, policyErr
	}
	upstreamBody = updatedBody
	if s.usesCodexTierBilling(account) {
		serviceTier = extractOpenAIServiceTierFromBody(upstreamBody)
	}
	if account.Platform == domain.PlatformGrok {
		normalizedGrokBody, normalizeErr := stripRedundantGrokChatViewImageTool(upstreamBody)
		if normalizeErr != nil {
			return nil, fmt.Errorf("strip redundant Grok Chat view_image tool: %w", normalizeErr)
		}
		upstreamBody = normalizedGrokBody
	}

	// Grok Composer does not accept image_url parts directly, but Grok Build
	// can describe the images first. Bridge only this exact failure mode.
	token, tokenKind, err := s.InternalGetRequestCredential(modelCtx, c, account)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("account %d missing %s credential", account.ID, tokenKind)
	}

	var bridgeUsage domain.OpenAIUsage
	if account.Platform == domain.PlatformGrok {
		bridgedBody, usage, bridged, bridgeErr := s.bridgeGrokComposerImageInputs(modelCtx, c, account, upstreamBody, token)
		if bridgeErr != nil {
			var failoverErr *domain.UpstreamFailoverError
			if !errors.As(bridgeErr, &failoverErr) && c != nil && c.Writer != nil && !c.Writer.Written() {
				writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", bridgeErr.Error())
			}
			return nil, bridgeErr
		}
		if bridged {
			upstreamBody = bridgedBody
			addOpenAIUsage(&bridgeUsage, usage)
		}
	}

	if clientStream {
		var usageErr error
		upstreamBody, usageErr = ensureOpenAIChatStreamUsage(upstreamBody)
		if usageErr != nil {
			return nil, fmt.Errorf("enable stream usage: %w", usageErr)
		}
	}
	if account.Platform == domain.PlatformGrok {
		upstreamBody, err = stripGrokChatPromptCacheKey(upstreamBody)
		if err != nil {
			return nil, fmt.Errorf("remove Responses-only Grok prompt cache key: %w", err)
		}
	}

	logger.L().Debug("openai chat_completions raw: forwarding without protocol conversion",
		zap.Int64("account_id", account.ID),
		zap.String("original_model", originalModel),
		zap.String("billing_model", billingModel),
		zap.String("upstream_model", upstreamModel),
		zap.Bool("stream", clientStream),
	)

	// 5. Build and send upstream request via the shared CC pipeline
	targetURL, err := s.rawChatCompletionsURL(account)
	if err != nil {
		return nil, err
	}
	upstreamBody, err = normalizeStrictChatDeveloperRoles(account, targetURL, upstreamBody)
	if err != nil {
		writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, err
	}
	upstreamBody = EnsureOpenAIChatReasoningContentOptIn(account, upstreamBody)
	customUA := account.GetOpenAIUserAgent()
	if customUA == "" && account.IsGrokOAuth() {
		customUA = GrokUpstreamUserAgent
	}
	resp, err := s.sendCCUpstreamRequest(modelCtx, c, account, targetURL, upstreamBody, clientStream, token, customUA, grokCacheIdentity)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	// 7. Handle error response with failover
	if resp.StatusCode >= 400 {
		respBody, upstreamMsg := s.readOpenAIUpstreamError(resp)
		if account.Platform == domain.PlatformGrok {
			kind := "http_error"
			if s.shouldFailoverGrokUpstreamError(resp.StatusCode, respBody) {
				kind = "failover"
			}
			ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
				Platform:           account.Platform,
				AccountID:          account.ID,
				AccountName:        account.Name,
				UpstreamStatusCode: resp.StatusCode,
				UpstreamRequestID:  appsettings.FirstNonEmpty(resp.Header.Get("x-request-id"), resp.Header.Get("xai-request-id")),
				Kind:               kind,
				Message:            upstreamMsg,
			})
			s.handleGrokAccountUpstreamError(modelCtx, account, resp.StatusCode, resp.Header, respBody)
			if s.shouldFailoverGrokUpstreamError(resp.StatusCode, respBody) {
				return nil, &domain.UpstreamFailoverError{
					StatusCode:             resp.StatusCode,
					ResponseBody:           respBody,
					ResponseHeaders:        resp.Header.Clone(),
					RetryableOnSameAccount: account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode),
				}
			}
			return s.handleChatCompletionsErrorResponse(resp, c, account, billingModel)
		}
		if foErr := s.failoverOpenAIUpstreamHTTPError(ctx, c, account, resp, respBody, upstreamMsg, upstreamModel); foErr != nil {
			return nil, foErr
		}
		return s.handleChatCompletionsErrorResponse(resp, c, account, billingModel)
	}

	if account.Platform == domain.PlatformGrok {
		s.updateGrokUsageFromResponse(modelCtx, account, resp.Header, resp.StatusCode)
	}

	// 8. Forward response
	var result *domain.OpenAIForwardResult
	var forwardErr error
	if clientStream {
		result, forwardErr = s.streamRawChatCompletions(c, resp, account, originalModel, billingModel, upstreamModel, reasoningEffort, serviceTier, startTime, len(body))
	} else {
		result, forwardErr = s.bufferRawChatCompletions(c, resp, account, originalModel, billingModel, upstreamModel, reasoningEffort, serviceTier, startTime)
	}
	if result != nil {
		addOpenAIUsage(&result.Usage, bridgeUsage)
		result.UpstreamEndpoint = grokChatRawEndpoint
	}
	return result, forwardErr
}

func (s *OpenAIGatewayService) rawChatCompletionsURL(account *domain.Account) (string, error) {
	if account.Platform == domain.PlatformGrok {
		targetURL, err := grokupstream.BuildGrokChatCompletionsURL(account, s.cfg)
		if err != nil {
			return "", fmt.Errorf("invalid grok base_url: %w", err)
		}
		return targetURL, nil
	}

	return s.openAIChatCompletionsTargetURL(account)
}

// streamRawChatCompletions 透传上游 CC SSE 流到客户端，并提取 usage（包括
// 末尾 [DONE] 之前的 chunk 中的 usage 字段，按 OpenAI CC 协议）。
//
// usage 字段仅在客户端请求 stream_options.include_usage=true 时出现于上游响应中。
// 网关会对上游强制打开 include_usage 以保证计费完整，并原样向下游透传 usage，
// 让级联代理或下游计费系统也能拿到完整用量。
func (s *OpenAIGatewayService) streamRawChatCompletions(
	c *gin.Context,
	resp *http.Response,
	account *domain.Account,
	originalModel string,
	billingModel string,
	upstreamModel string,
	reasoningEffort *string,
	serviceTier *string,
	startTime time.Time,
	requestBodyLen int,
) (*domain.OpenAIForwardResult, error) {
	observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	}
	requestID := resp.Header.Get("x-request-id")
	writeStreamHeaders := s.newStreamHeaderWriter(c, resp.Header)
	streamCtx := context.Background()
	if c != nil && c.Request != nil {
		streamCtx = c.Request.Context()
	}
	coalesceFlushes := s.settingService != nil && gatewaySettings(s.settingService).IsStreamModePerformanceEnabled(streamCtx)

	var usage domain.OpenAIUsage
	var firstTokenMs *int
	clientDisconnected := false
	clientOutputStarted := false
	flushPending := false
	flushToClient := func() {
		if flushPending && !clientDisconnected && clientOutputStarted {
			c.Writer.Flush()
		}
		flushPending = false
	}
	// A slow client flush must not consume the upstream read timeout.
	streamReader, watchdog := guardChatStreamReads(resp.Body, s.cfg)
	if coalesceFlushes {
		streamReader = &flushBeforeUpstreamRead{r: streamReader, flush: flushToClient}
	}
	if watchdog != nil {
		defer watchdog.stop()
	}
	scanner, scanLease := s.newUpstreamSSEScanner(streamReader)
	defer scanLease.release()
	pendingLines := make([]string, 0, 8)
	pendingBytes := 0
	refusalDetector := newOpenAIChatSilentRefusalDetector(requestBodyLen)
	var terminal openAIRawStreamTerminalState
	var policyFailure error
	upstreamBlankLineFilter := gatewayprotocol.NewSSENoopBlankLineFilter()

	flushPendingLines := func(logMessage string) bool {
		if clientDisconnected || len(pendingLines) == 0 {
			return !clientDisconnected
		}
		if !clientOutputStarted {
			writeStreamHeaders()
		}
		for _, pending := range pendingLines {
			if _, werr := c.Writer.WriteString(s.replaceModelInSSELine(pending, upstreamModel, originalModel) + "\n"); werr != nil {
				clientDisconnected = true
				logger.L().Debug(logMessage,
					zap.Error(werr),
					zap.String("request_id", requestID),
				)
				break
			}
		}
		pendingLines = pendingLines[:0]
		pendingBytes = 0
		clientOutputStarted = !clientDisconnected
		return !clientDisconnected
	}

	writeLine := func(line string) {
		if clientDisconnected {
			return
		}
		if !clientOutputStarted && !refusalDetector.ShouldReleaseClientOutput() {
			pendingLines = append(pendingLines, line)
			pendingBytes += len(line) + 1
			if pendingBytes >= appbilling.OpenAIStreamPreOutputBufferLimit {
				flushPendingLines("openai chat_completions raw: client disconnected while flushing bounded pre-output buffer")
			}
			return
		}
		if !clientOutputStarted && !flushPendingLines("openai chat_completions raw: client disconnected while flushing pending output") {
			return
		}
		if !clientOutputStarted {
			writeStreamHeaders()
			clientOutputStarted = true
		}
		if _, werr := c.Writer.WriteString(s.replaceModelInSSELine(line, upstreamModel, originalModel) + "\n"); werr != nil {
			clientDisconnected = true
			logger.L().Debug("openai chat_completions raw: client disconnected, continuing to drain upstream for billing",
				zap.Error(werr),
				zap.String("request_id", requestID),
			)
		}
	}

	for scanner.Scan() {
		line := scanner.Text()
		if !upstreamBlankLineFilter.KeepString(line) {
			continue
		}
		if payload, ok := gatewayprotocol.ExtractOpenAISSEDataLine(line); ok && strings.TrimSpace(payload) != "[DONE]" {
			gatewayprotocol.MarkChatStreamSafety(c, payload, requestID)
			normalized := normalizeOllamaReasoningResponse(account, upstreamModel, []byte(payload))
			if string(normalized) != payload {
				line = line[:len(line)-len(payload)] + string(normalized)
			}
		}
		refusalDetector.ObserveSSELine(line)
		if payload, ok := gatewayprotocol.ExtractOpenAISSEDataLine(line); ok {
			if _, policy := openAIUpstreamPolicyErrorDetails([]byte(payload)); policy {
				markOpenAICyberPolicyEvent(c, []byte(payload), http.StatusOK, &usage)
				policyFailure, _ = writeOpenAIUpstreamPolicyErrorForEndpoint(c, http.StatusOK, []byte(payload))
				_ = resp.Body.Close()
				break
			}
			trimmedPayload := strings.TrimSpace(payload)
			terminal.ObserveDataLine(trimmedPayload)
			if trimmedPayload != "[DONE]" {
				observer.ObserveOpenAI([]byte(payload), strings.TrimSpace(gjson.Get(payload, "type").String()))
				usageOnlyChunk := isOpenAIChatUsageOnlyStreamChunk(payload)
				if u := ExtractCCStreamUsage(payload); u != nil {
					usage = *u
				}
				if firstTokenMs == nil && !usageOnlyChunk {
					elapsed := int(time.Since(startTime).Milliseconds())
					firstTokenMs = &elapsed
				}
			}
		}
		line = stripEmptyChatToolCallIdentityFromSSELine(line)

		writeLine(line)
		if coalesceFlushes {
			flushPending = true
			continue
		}
		if line == "" {
			if !clientDisconnected && clientOutputStarted {
				c.Writer.Flush()
			}
			continue
		}
		if !coalesceFlushes && !clientDisconnected && clientOutputStarted {
			c.Writer.Flush()
		}
	}

	flushToClient()

	resultWithUsage := func() *domain.OpenAIForwardResult {
		return &domain.OpenAIForwardResult{
			ImageCountUnmeasured:          true,
			ResponseHeaders:               resp.Header,
			RequestID:                     requestID,
			Usage:                         usage,
			Model:                         originalModel,
			BillingModel:                  billingModel,
			UpstreamModel:                 upstreamModel,
			UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
			UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),
			ReasoningEffort:               reasoningEffort,
			ServiceTier:                   serviceTier,
			Stream:                        true,
			Duration:                      time.Since(startTime),
			FirstTokenMs:                  firstTokenMs,
		}
	}

	if policyFailure != nil {
		return resultWithUsage(), policyFailure
	}

	scanErr := scanner.Err()
	if watchdog != nil && watchdog.didTimeout() {
		if terminal.Terminated() {
			scanErr = nil
		} else {
			scanErr = errAnthropicNativeStreamIdle
			if !clientDisconnected && streamCtx.Err() == nil && s.rateLimitService != nil {
				s.rateLimitService.HandleStreamTimeout(streamCtx, account, upstreamModel)
			}
		}
	}
	if scanErr != nil {
		if !errors.Is(scanErr, context.Canceled) && !errors.Is(scanErr, context.DeadlineExceeded) {
			logger.L().Warn("openai chat_completions raw: stream read error",
				zap.Error(scanErr),
				zap.String("request_id", requestID),
			)
		}
	}

	clientAborted := clientDisconnected ||
		errors.Is(scanErr, context.Canceled) ||
		errors.Is(scanErr, context.DeadlineExceeded)
	if !clientAborted && terminal.IsTruncated(clientOutputStarted) {
		cause := scanErr
		if cause == nil {
			cause = ErrOpenAIUpstreamStreamTruncated
		}
		logger.L().Warn("openai chat_completions raw: upstream stream truncated before terminal chunk",
			zap.Error(cause),
			zap.String("request_id", requestID),
			zap.Int64("account_id", account.ID),
			zap.String("upstream_model", upstreamModel),
			zap.Bool("saw_sse_data", terminal.sawDataLine),
			zap.Bool("client_output_started", clientOutputStarted),
		)
		if !clientOutputStarted {
			return nil, newOpenAIRawStreamTruncatedFailoverError(c, account, requestID, cause)
		}
		recordOpenAIRawStreamTruncation(c, account, requestID, cause, "http_error")
		return resultWithUsage(), newOpenAIUpstreamStreamReadError(cause)
	}

	if scanErr == nil && !clientDisconnected && !clientOutputStarted {
		if refusalDetector.IsSilentRefusal() {
			return nil, newOpenAISilentRefusalFailoverError(c, account, requestID)
		}
		if len(pendingLines) > 0 {
			if flushPendingLines("openai chat_completions raw: client disconnected during final flush") {
				c.Writer.Flush()
			}
		}
	}

	return resultWithUsage(), nil
}

// ensureOpenAIChatStreamUsage 确保 raw Chat Completions 流式请求会让上游返回 usage。
// usage 也会继续向下游透传，支持级联代理和下游计费系统。
func ensureOpenAIChatStreamUsage(body []byte) ([]byte, error) {
	updated, err := sjson.SetBytes(body, "stream_options.include_usage", true)
	if err != nil {
		return body, err
	}
	return updated, nil
}

func isOpenAIChatUsageOnlyStreamChunk(payload string) bool {
	if strings.TrimSpace(payload) == "" {
		return false
	}
	if !gjson.Get(payload, "usage").Exists() {
		return false
	}
	choices := gjson.Get(payload, "choices")
	return choices.Exists() && choices.IsArray() && len(choices.Array()) == 0
}

// extractCCStreamUsage 从单个 CC 流式 chunk 的 payload 中提取 usage 字段。
// CC 协议中 usage 仅出现在末尾 chunk（且仅当 include_usage 生效时），
// 但上游可能在多个 chunk 中重复——总是用最新值。
func ExtractCCStreamUsage(payload string) *domain.OpenAIUsage {
	usageResult := gjson.Get(payload, "usage")
	if !usageResult.Exists() || !usageResult.IsObject() {
		return nil
	}
	u, ok := gatewayprotocol.OpenAIUsageFromGJSON(usageResult)
	if !ok {
		return nil
	}
	u.ServiceTier = gatewayprotocol.NormalizeOpenAIServiceTier(gjson.Get(payload, "service_tier").String())
	return &u
}

// bufferRawChatCompletions 透传上游 CC 非流式 JSON 响应。
func (s *OpenAIGatewayService) bufferRawChatCompletions(
	c *gin.Context,
	resp *http.Response,
	account *domain.Account,
	originalModel string,
	billingModel string,
	upstreamModel string,
	reasoningEffort *string,
	serviceTier *string,
	startTime time.Time,
) (*domain.OpenAIForwardResult, error) {
	requestID := resp.Header.Get("x-request-id")

	respBody, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, gatewayprotocol.OpenAITooLargeError)
	if err != nil {
		if !errors.Is(err, gatewayprotocol.ErrUpstreamResponseBodyTooLarge) {
			writeChatCompletionsError(c, http.StatusBadGateway, "api_error", "Failed to read upstream response")
		}
		return nil, fmt.Errorf("read upstream body: %w", err)
	}
	gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, 200, respBody, resp.Header.Get("x-request-id"))
	respBody = normalizeOllamaReasoningResponse(account, upstreamModel, respBody)
	if policyErr, handled := writeOpenAIUpstreamPolicyErrorForEndpoint(c, resp.StatusCode, respBody); handled {
		return nil, policyErr
	}

	observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	}
	observer.ObserveOpenAI(respBody, strings.TrimSpace(gjson.GetBytes(respBody, "type").String()))

	var usage domain.OpenAIUsage
	if parsedUsage, ok := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(respBody); ok {
		usage = parsedUsage
	}
	responseModel := gjson.GetBytes(respBody, "model").String()
	if requiresBillableGrokChatUsage(account, billingModel, upstreamModel, responseModel) && !hasBillableGrokChatUsage(usage) {
		upstreamRequestID := appsettings.FirstNonEmpty(requestID, resp.Header.Get("xai-request-id"))
		return nil, newGrokMissingUsageFailoverError(c, account, upstreamRequestID)
	}

	if s.responseHeaderFilter != nil {
		responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		c.Writer.Header().Set("Content-Type", ct)
	} else {
		c.Writer.Header().Set("Content-Type", "application/json")
	}
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(s.replaceModelInResponseBody(respBody, upstreamModel, originalModel))

	return &domain.OpenAIForwardResult{
		ImageCountUnmeasured:          true,
		ResponseHeaders:               resp.Header,
		RequestID:                     requestID,
		Usage:                         usage,
		Model:                         originalModel,
		BillingModel:                  billingModel,
		UpstreamModel:                 upstreamModel,
		UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),
		ReasoningEffort:               reasoningEffort,
		ServiceTier:                   serviceTier,
		Stream:                        false,
		Duration:                      time.Since(startTime),
	}, nil
}

// buildOpenAIChatCompletionsURL 拼接上游 Chat Completions 端点 URL。
//
//   - base 已是 /chat/completions：原样返回
//   - base 以 /v1 结尾：追加 /chat/completions
//   - base 以其他版本段结尾（如 /v4）：追加 /chat/completions
//   - 其他情况：追加 /v1/chat/completions
//
// 与 buildOpenAIResponsesURL 是姐妹函数。
func BuildOpenAIChatCompletionsURL(base string) string {
	return gatewayprotocol.BuildOpenAIEndpointURL(base, "/v1/chat/completions")
}
