package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go.uber.org/zap"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// ForwardAsChatCompletions accepts an OpenAI Chat Completions API request body,
// converts it to Anthropic Messages format (chained via Responses format),
// forwards to the Anthropic upstream, and converts the response back to Chat
// Completions format. This enables Chat Completions clients to access Anthropic
// models through Anthropic platform groups.
func (s *GatewayService) ForwardAsChatCompletions(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
	parsed *gatewayprotocol.ParsedRequest,
) (*domain.ForwardResult, error) {
	startTime := time.Now()

	// 1. Parse Chat Completions request
	var ccReq apicompat.ChatCompletionsRequest
	if err := apicompat.DecodeChatCompletionsRequest(body, &ccReq); err != nil {
		return nil, fmt.Errorf("parse chat completions request: %w", err)
	}
	originalModel := ccReq.Model
	clientStream := ccReq.Stream
	includeUsage := ccReq.StreamOptions != nil && ccReq.StreamOptions.IncludeUsage

	// Resolve aliases before deciding whether visible reasoning may be replayed.
	mappedModel := resolveClaudeForwardModel(account, originalModel)
	if gatewayprotocol.ResolveThinkingProtocol(mappedModel) == gatewayprotocol.ThinkingProtocolAnthropicStrict || isClaudeAnthropicModel(mappedModel) {
		gatewayprotocol.DropChatHistoryReasoning(ccReq.Messages)
	}

	// 2. Convert CC → Responses → Anthropic (chained conversion)
	responsesReq, err := apicompat.ChatCompletionsToResponsesWithOptions(&ccReq, apicompat.ChatCompletionsToResponsesOptions{MinOutputTokens: gatewayprotocol.ConfiguredMinOutputTokens(s.cfg), ReplayAnthropicThinking: chatReplaysAnthropicThinking(mappedModel)})
	if err != nil {
		gatewayprotocol.WriteChatInputAudioValidationError(c, err)
		return nil, fmt.Errorf("convert chat completions to responses: %w", err)
	}

	responsesReq.Model = mappedModel

	anthropicReq, err := apicompat.ResponsesToAnthropicRequest(responsesReq)
	if err != nil {
		writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, fmt.Errorf("convert responses to anthropic: %w", err)
	}

	// 3. Force upstream streaming
	anthropicReq.Stream = true
	reqStream := true

	// 4. Enable top-level automatic prompt caching for Claude API-key upstreams
	applyChatCompletionsAnthropicAutoCache(account, mappedModel, body, anthropicReq)

	logger.L().Debug("gateway forward_as_chat_completions: model mapping applied",
		zap.Int64("account_id", account.ID),
		zap.String("original_model", originalModel),
		zap.String("mapped_model", mappedModel),
		zap.Bool("client_stream", clientStream),
	)

	// 5. Marshal Anthropic request body
	anthropicBody, err := jsonx.Marshal(anthropicReq)
	if err != nil {
		return nil, fmt.Errorf("marshal anthropic request: %w", err)
	}
	if !account.IsOAuth() {
		anthropicBody = withChatCompletionsMetadataUserID(body, anthropicBody)
		if account.Platform == domain.PlatformAnthropic && account.Type == domain.AccountTypeAPIKey && isClaudeAnthropicModel(mappedModel) {
			anthropicBody = withClaudeChatSessionFallback(c, anthropicBody)
		}
	}

	if err := validateClaude55Request(anthropicBody, mappedModel); err != nil {
		writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, err
	}

	// 6. Apply Claude Code mimicry for OAuth accounts.
	// Chat Completions 协议进来的请求永远不是 Claude Code 客户端，所以对 OAuth 账号
	// 必须完整执行 /v1/messages 主路径上的伪装链路（system 重写 + normalize + metadata 注入），
	// 否则会被 Anthropic 判为第三方应用并扣 extra usage。
	// 见 applyClaudeCodeOAuthMimicryToBody 的 godoc。
	isClaudeCode := false
	shouldMimicClaudeCode := account.IsOAuth() && !isClaudeCode

	if shouldMimicClaudeCode {
		anthropicBody = s.applyClaudeCodeOAuthMimicryToBody(ctx, c, account, anthropicBody, anthropicReq.System, mappedModel)
	}

	// 7. Distillation groups do not carry or synthesize any cache fields.
	if s.IsDistillationGroupRequest(c, account) {
		anthropicBody = stripDistillationCacheFields(anthropicBody)
	} else {
		anthropicBody = enforceCacheControlLimit(anthropicBody)
	}

	// 8. Get access token
	token, tokenType, err := s.GetAccessToken(ctx, account)
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	// 9. Get proxy URL
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	var resp *http.Response
	for retried := false; ; {
		// 10. Build upstream request
		upstreamCtx, releaseUpstreamCtx := detachStreamUpstreamContext(ctx, reqStream)
		upstreamReq, _, err := s.BuildUpstreamRequest(upstreamCtx, c, account, anthropicBody, token, tokenType, mappedModel, reqStream, shouldMimicClaudeCode)
		releaseUpstreamCtx()
		if err != nil {
			return nil, fmt.Errorf("build upstream request: %w", err)
		}

		// 11. Send request
		resp, err = accounttransport.DoAccountHTTPUpstreamWithTLS(s.httpUpstream, upstreamReq, proxyURL, account, ResolveGatewayTLSProfile(s.tlsFPProfileService, account))
		if err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			return nil, s.handleUpstreamTransportError(ctx, c, account, err, domain.OpsUpstreamErrorEvent{
				UpstreamURL: ops.SafeUpstreamURL(upstreamReq.URL.String()),
			})
		}
		if retried || resp.StatusCode != http.StatusBadRequest || !chatReplaysAnthropicThinking(mappedModel) || ctx.Err() != nil {
			break
		}
		edits := thinkingBlockDeletions(anthropicBody)
		if len(edits) == 0 {
			break
		}
		rejection, readErr := s.readUpstreamErrorBody(resp)
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(rejection))
		if readErr != nil || !gjson.ValidBytes(rejection) || gjson.GetBytes(rejection, "usage").Exists() || ops.IsResponseCommitted(c) || openAIStreamClientOutputStarted(c, false) || (!s.isThinkingBlockSignatureError(rejection) && (s.settingService == nil || !s.isSignatureErrorPattern(ctx, account, rejection))) {
			break
		}
		next, ok := jsonview.Apply(anthropicBody, edits)
		if !ok || !gjson.ValidBytes(next) {
			break
		}
		anthropicBody = next
		retried = true
	}
	defer func() { _ = resp.Body.Close() }()

	// 12. Handle error response with failover
	if resp.StatusCode >= 400 {
		respBody, _ := s.readUpstreamErrorBody(resp)
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(respBody))

		upstreamMsg := strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(respBody))
		upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(upstreamMsg)
		if s.rateLimitService != nil && gatewayOptionalRateLimitService(s.rateLimitService).HandleUpstreamInsufficientBalance(ctx, account, resp.StatusCode, respBody) {
			return nil, &domain.UpstreamFailoverError{
				StatusCode:             resp.StatusCode,
				ResponseBody:           respBody,
				RetryableOnSameAccount: false,
			}
		}

		safeguard := gatewayprotocol.MarkClaudeSafeguardErrorForAccount(c, account, resp.StatusCode, respBody, nil, originalModel, mappedModel)
		shouldDisable := false
		if !safeguard && s.rateLimitService != nil {
			shouldDisable = s.rateLimitService.HandleUpstreamError(ctx, account, resp.StatusCode, resp.Header, respBody, mappedModel)
		}
		if !safeguard && (shouldDisable || s.shouldFailoverUpstreamError(resp.StatusCode)) {
			ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
				Platform:           account.Platform,
				AccountID:          account.ID,
				AccountName:        account.Name,
				UpstreamStatusCode: resp.StatusCode,
				UpstreamRequestID:  resp.Header.Get("x-request-id"),
				Kind:               "failover",
				Message:            upstreamMsg,
			})
			return nil, &domain.UpstreamFailoverError{
				StatusCode:             resp.StatusCode,
				ResponseBody:           respBody,
				RetryableOnSameAccount: !shouldDisable && account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode),
			}
		}

		// Non-failover error: keep the upstream status in Ops, but do not leak
		// upstream-only statuses or messages (for example 410 Gone from a
		// migrated base URL) to the client. Configured passthrough rules win.
		ops.InternalSetOpsUpstreamError(c, resp.StatusCode, upstreamMsg, "")
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  resp.Header.Get("x-request-id"),
			Kind:               "http_error",
			Message:            upstreamMsg,
		})
		if status, errType, errMsg, matched := errorpolicy.ApplyErrorPassthroughRule(
			c, account.Platform, resp.StatusCode, respBody,
			http.StatusBadGateway, "server_error", "Upstream request failed",
		); matched {
			writeGatewayCCError(c, status, errType, errMsg)
			return nil, fmt.Errorf("upstream error: %d (passthrough rule matched)", resp.StatusCode)
		}

		if safeguard {
			writeGatewayCCError(c, GetOpsCyberPolicy(c).UpstreamStatus, "invalid_request_error", upstreamMsg)
			return nil, fmt.Errorf("upstream safeguard rejection")
		}
		statusCode, message := MapCompatClientError(resp.StatusCode, upstreamMsg)
		writeGatewayCCError(c, statusCode, "server_error", message)
		return nil, fmt.Errorf("upstream error: %d %s", resp.StatusCode, upstreamMsg)
	}

	// 13. Extract reasoning effort from CC request body
	reasoningEffort := gatewayprotocol.ExtractCCReasoningEffortFromBody(body, mappedModel, originalModel)
	// 国产模型默认 effort 补充：本路径是客户端 CC 请求 → Anthropic 上游，
	// 如果上游是 passback-required 国产模型 (Kimi-anthropic / GLM-anthropic / MiniMax)
	// 且客户端在 body 里传了 thinking.type=enabled，补中默认 effort。
	reasoningEffort = gatewayprotocol.ApplyThinkingEnabledFallback(reasoningEffort, body, mappedModel)

	if resp.StatusCode >= 200 && resp.StatusCode < 300 && s.rateLimitService != nil && account.IsAnthropicOAuthOrSetupToken() {
		s.rateLimitService.UpdateSessionWindow(ctx, account, resp.Header)
	}

	// 14. Handle normal response
	// Read Anthropic SSE → convert to Responses events → convert to CC format
	var result *domain.ForwardResult
	var handleErr error
	if clientStream {
		writerSizeBeforeStream := c.Writer.Size()
		result, handleErr = s.handleCCStreamingFromAnthropic(resp, c, originalModel, mappedModel, reasoningEffort, startTime, includeUsage)
		var sseErr *sseStreamErrorEventError
		switch {
		case errors.As(handleErr, &sseErr):
			if gatewayprotocol.MarkClaudeSafeguardErrorForAccount(c, account, http.StatusOK, []byte(sseErr.RawData), sseErr.ObservedUsage, originalModel, mappedModel) {
				if c.Writer.Size() == writerSizeBeforeStream {
					writeGatewayCCError(c, 400, "invalid_request_error", GetOpsCyberPolicy(c).Message)
				}
				if sseErr.ObservedUsage != nil {
					result = &domain.ForwardResult{Model: originalModel, UpstreamModel: mappedModel, Stream: true, Usage: *sseErr.ObservedUsage, RequestID: resp.Header.Get("x-request-id")}
				}
				return result, fmt.Errorf("upstream safeguard rejection")
			}
			return nil, s.sseStreamErrorEventFailover(ctx, c, account, resp, sseErr.RawData, mappedModel, c.Writer.Size() != writerSizeBeforeStream)
		case errors.Is(handleErr, errAnthropicNativeStreamIdle) && s.rateLimitService != nil:
			s.rateLimitService.HandleStreamTimeout(ctx, account, originalModel)
		}
	} else {
		result, handleErr = s.handleCCBufferedFromAnthropic(resp, c, originalModel, mappedModel, reasoningEffort, startTime)
	}

	return result, handleErr
}

// handleCCBufferedFromAnthropic reads Anthropic SSE events, assembles the full
// response, then converts Anthropic → Responses → Chat Completions.
func (s *GatewayService) handleCCBufferedFromAnthropic(
	resp *http.Response,
	c *gin.Context,
	originalModel string,
	mappedModel string,
	reasoningEffort *string,
	startTime time.Time,
) (*domain.ForwardResult, error) {
	gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	requestID := resp.Header.Get("x-request-id")

	maxLineSize := appbilling.DefaultMaxLineSize
	if s.cfg != nil && s.cfg.Gateway.MaxLineSize > 0 {
		maxLineSize = s.cfg.Gateway.MaxLineSize
	}
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(resp.Body, maxLineSize)
	defer gatewayprotocol.PutSSEScannerBuf64K(scanBuf)

	var finalResp *apicompat.AnthropicResponse
	var thinkingCollector apicompat.AnthropicSignedThinkingCollector
	preserveSignedThinking := approuting.IsClaude55SignedThinkingModel(mappedModel)
	var usage domain.ClaudeUsage

	for scanner.Scan() {
		line := scanner.Text()
		// SSE 规范允许 `event:xxx`（冒号后无空格）：Kimi 等 Anthropic 兼容上游
		// 返回紧凑格式，严格匹配 "event: " 会丢弃全部事件（#4653 同根因）。
		if _, ok := extractOpenAISSEEventLine(line); !ok {
			continue
		}

		if !scanner.Scan() {
			break
		}
		payload, ok := gatewayprotocol.ExtractOpenAISSEDataLine(scanner.Text())
		if !ok {
			continue
		}

		var event apicompat.AnthropicStreamEvent
		if err := jsonx.Unmarshal([]byte(payload), &event); err != nil {
			continue
		}
		observeAnthropicCompatibilityPayload(c, []byte(payload))
		if event.Type == "error" && gatewayprotocol.MarkClaudeSafeguardError(c, "", http.StatusOK, []byte(payload), &usage) {
			writeGatewayCCError(c, 400, "invalid_request_error", GetOpsCyberPolicy(c).Message)
			return nil, fmt.Errorf("upstream safeguard rejection")
		}
		gatewayprotocol.MarkClaudeRefusalPayload(c, "", []byte(payload), &usage)

		// message_start carries the initial response structure and cache usage
		if event.Type == "message_start" && event.Message != nil {
			finalResp = event.Message
			gatewayprotocol.MergeAnthropicUsage(&usage, event.Message.Usage)
		}

		// message_delta carries final usage and stop_reason
		if event.Type == "message_delta" {
			if event.Usage != nil {
				gatewayprotocol.MergeAnthropicUsage(&usage, *event.Usage)
			}
			if event.Delta != nil && event.Delta.StopReason != "" && finalResp != nil {
				finalResp.StopReason = apicompat.AnthropicStopReasonPtr(event.Delta.StopReason)
			}
		}
		if event.Type == "content_block_start" && event.ContentBlock != nil && finalResp != nil {
			finalResp.Content = append(finalResp.Content, *event.ContentBlock)
			if preserveSignedThinking {
				thinkingCollector.Start(len(finalResp.Content)-1, *event.ContentBlock)
			}
		}
		if event.Type == "content_block_delta" && event.Delta != nil && finalResp != nil && event.Index != nil {
			idx := *event.Index
			if idx >= 0 && idx < len(finalResp.Content) {
				switch event.Delta.Type {
				case "text_delta":
					finalResp.Content[idx].Text += event.Delta.Text
				case "thinking_delta", "signature_delta":
					if preserveSignedThinking {
						thinkingCollector.Delta(idx, event.Delta)
					} else if event.Delta.Type == "thinking_delta" {
						finalResp.Content[idx].Thinking += event.Delta.Thinking
					}
				case "input_json_delta":
					finalResp.Content[idx].Input = appendRawJSON(finalResp.Content[idx].Input, event.Delta.PartialJSON)
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			logger.L().Warn("forward_as_cc buffered: read error",
				zap.Error(err),
				zap.String("request_id", requestID),
			)
		}
	}

	if finalResp == nil {
		writeGatewayCCError(c, http.StatusBadGateway, "server_error", "Upstream stream ended without a response")
		return nil, fmt.Errorf("upstream stream ended without response")
	}

	// Update usage from accumulated delta
	normalizeAnthropicEventUsageForResponses(&apicompat.AnthropicStreamEvent{Message: finalResp}, usage)

	// Chain: Anthropic → Responses → Chat Completions
	if approuting.IsClaude55SignedThinkingModel(mappedModel) {
		finalResp.Model = mappedModel
	}
	var thinkingReplayError *apicompat.ResponsesError
	if preserveSignedThinking {
		thinkingReplayError = thinkingCollector.Apply(finalResp)
	}
	responsesResp := apicompat.AnthropicToResponsesResponse(finalResp)
	if thinkingReplayError != nil {
		responsesResp.Status = "failed"
		responsesResp.Error = thinkingReplayError
	}
	ccResp := apicompat.ResponsesToChatCompletionsWithOptions(responsesResp, originalModel, apicompat.ResponsesToChatCompletionsOptions{AnthropicReasoningDetails: chatReplaysAnthropicThinking(mappedModel)})

	if s.responseHeaderFilter != nil {
		responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	}
	// 非流式响应必须是 application/json。上游被强制流式后会返回
	// Content-Type: text/event-stream，经 WriteFilteredHeaders 透传后会污染
	// 响应头；而 c.Data/c.JSON 走 Gin 的 writeContentType（仅当头不存在时才设置），
	// 无法覆盖已存在的 SSE 头。这里显式 Set 强制改回 JSON，避免下游中间层
	// （如 new-api）按 Content-Type 误判为流式。
	c.Writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	// Marshal then bytes-replace so tool name mapping is reversed at byte level
	// (parity with Parrot non-stream flow that marshals → restore → emit).
	if responsesResp.Error != nil {
		writeChatCompletionsError(c, http.StatusBadGateway, responsesResp.Error.Code, responsesResp.Error.Message)
	} else if respBytes, err := jsonx.Marshal(ccResp); err == nil {
		respBytes = reverseToolNamesIfPresent(c, respBytes)
		c.Data(http.StatusOK, "application/json; charset=utf-8", respBytes)
	} else {
		c.JSON(http.StatusOK, ccResp)
	}

	return &domain.ForwardResult{
		UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),

		RequestID:       requestID,
		ResponseHeaders: resp.Header,
		Usage:           usage,
		Model:           originalModel,
		UpstreamModel:   mappedModel,
		ReasoningEffort: reasoningEffort,
		Stream:          false,
		Duration:        time.Since(startTime),
	}, nil
}

// handleCCStreamingFromAnthropic reads Anthropic SSE events, converts each
// to Responses events, then to Chat Completions chunks, and writes them.
func (s *GatewayService) handleCCStreamingFromAnthropic(
	resp *http.Response,
	c *gin.Context,
	originalModel string,
	mappedModel string,
	reasoningEffort *string,
	startTime time.Time,
	includeUsage bool,
) (*domain.ForwardResult, error) {
	gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	requestID := resp.Header.Get("x-request-id")

	if s.responseHeaderFilter != nil {
		responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	}
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)

	// Use Anthropic→Responses state machine, then convert Responses→CC
	anthState := apicompat.NewAnthropicEventToResponsesState()
	anthState.Model = originalModel
	anthState.PreserveThinkingSignatures = approuting.IsClaude55SignedThinkingModel(mappedModel)
	ccState := apicompat.NewResponsesEventToChatState()
	ccState.Model = originalModel
	ccState.AnthropicReasoningDetails = chatReplaysAnthropicThinking(mappedModel)
	ccState.IncludeUsage = includeUsage

	var usage domain.ClaudeUsage
	var firstTokenMs *int
	firstChunk := true
	writerSizeBeforeStream := c.Writer.Size()

	stream := newAnthropicCompatStream(s.cfg, c, resp, "forward_as_cc", requestID)
	defer stream.stop()

	resultWithUsage := func() *domain.ForwardResult {
		return &domain.ForwardResult{
			UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
			UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),

			RequestID:        requestID,
			ResponseHeaders:  resp.Header,
			Usage:            usage,
			Model:            originalModel,
			UpstreamModel:    mappedModel,
			ReasoningEffort:  reasoningEffort,
			Stream:           true,
			Duration:         time.Since(startTime),
			FirstTokenMs:     firstTokenMs,
			ClientDisconnect: stream.clientDisconnected,
		}
	}

	toolRestorer := newToolNameStreamRestorer(c)
	writeRawChunk := func(chunk apicompat.ChatCompletionsChunk) bool {
		sse, err := apicompat.ChatChunkToSSE(chunk)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprint(c.Writer, sse); err != nil {
			return true // client disconnected
		}
		return false
	}
	writeChunk := func(chunk apicompat.ChatCompletionsChunk) bool {
		for _, restored := range toolRestorer.RestoreChatChunk(chunk) {
			if writeRawChunk(restored) {
				return true
			}
		}
		return false
	}

	processAnthropicEvent := func(event *apicompat.AnthropicStreamEvent) {
		if event == nil {
			return
		}
		if event.Type == "ping" {
			if stream.clientDisconnected {
				return
			}
			if _, err := fmt.Fprint(c.Writer, ": ping\n\n"); err != nil {
				stream.markClientDisconnected()
				return
			}
			c.Writer.Flush()
			return
		}
		if firstChunk {
			firstChunk = false
			ms := int(time.Since(startTime).Milliseconds())
			firstTokenMs = &ms
		}

		// Extract usage from message_delta
		if event.Type == "message_delta" && event.Usage != nil {
			gatewayprotocol.MergeAnthropicUsage(&usage, *event.Usage)
		}
		// Also capture usage from message_start (carries cache fields)
		if event.Type == "message_start" && event.Message != nil {
			gatewayprotocol.MergeAnthropicUsage(&usage, event.Message.Usage)
		}
		if stream.clientDisconnected {
			return
		}

		// Chain: Anthropic event → Responses events → CC chunks
		normalizeAnthropicEventUsageForResponses(event, usage)
		syncAnthropicResponsesUsage(anthState, usage)
		responsesEvents := apicompat.AnthropicEventToResponsesEvents(event, anthState)
		for _, resEvt := range responsesEvents {
			ccChunks := apicompat.ResponsesEventToChatChunks(&resEvt, ccState)
			for _, chunk := range ccChunks {
				if disconnected := writeChunk(chunk); disconnected {
					stream.markClientDisconnected()
					return
				}
			}
		}
		c.Writer.Flush()
	}

	for {
		line, ok := stream.nextLine()
		if !ok {
			break
		}
		// 与缓冲路径一致：接受 SSE 紧凑格式（冒号后无空格，#4653 同根因）。
		if _, ok := extractAnthropicCompatSSEField(line, "event"); !ok {
			continue
		}

		dataLine, ok := stream.nextLine()
		if !ok {
			break
		}
		payload, ok := extractAnthropicCompatSSEField(dataLine, "data")
		if !ok {
			continue
		}

		var event apicompat.AnthropicStreamEvent
		if err := jsonx.Unmarshal(payload, &event); err != nil {
			continue
		}

		observeAnthropicCompatibilityPayload(c, []byte(payload))
		gatewayprotocol.MarkClaudeRefusalPayload(c, "", []byte(payload), &usage)
		if event.Type == "error" {
			gatewayprotocol.MarkClaudeSafeguardError(c, "", http.StatusOK, payload, &usage)
		}
		stream.observe(&event, payload)
		if stream.upstreamErrType != "" {
			break
		}
		// Forward received usage regardless of the client stream_options.
		ccState.IncludeUsage = ccState.IncludeUsage || anthropicChatStreamHasUsage(&event, payload)
		processAnthropicEvent(&event)
	}

	if failure := stream.failure(); failure != nil {
		return finishAnthropicCompatStreamFailure(c, writerSizeBeforeStream, failure, resultWithUsage(), func() {
			writeAnthropicCompatCCStreamFailure(c, failure)
		})
	}
	if stream.clientDisconnected {
		return resultWithUsage(), nil
	}

	// Finalize both state machines
	finalResEvents := apicompat.FinalizeAnthropicResponsesStream(anthState)
	for _, resEvt := range finalResEvents {
		ccChunks := apicompat.ResponsesEventToChatChunks(&resEvt, ccState)
		for _, chunk := range ccChunks {
			writeChunk(chunk) //nolint:errcheck
		}
	}
	finalCCChunks := apicompat.FinalizeResponsesChatStream(ccState)
	for _, chunk := range finalCCChunks {
		writeChunk(chunk) //nolint:errcheck
	}
	if flushed, ok := toolRestorer.flushChatChunk(ccState.ID, "chat.completion.chunk", ccState.Created, ccState.Model); ok {
		writeRawChunk(flushed) //nolint:errcheck
	}

	// Write [DONE] marker
	fmt.Fprint(c.Writer, "data: [DONE]\n\n") //nolint:errcheck
	c.Writer.Flush()

	return resultWithUsage(), nil
}

// writeGatewayCCError writes an error in OpenAI Chat Completions format for
// the Anthropic-upstream CC forwarding path.
func writeGatewayCCError(c *gin.Context, statusCode int, errType, message string) {
	ops.MarkResponseCommitted(c)
	if gatewaySSEStarted(c) {
		ops.MarkOpsStreamError(c, errType, message, statusCode)
		data, _ := jsonx.Marshal(gin.H{"error": gin.H{"type": errType, "message": message}})
		_, _ = fmt.Fprintf(c.Writer, "data: %s\n\n", data)
		c.Writer.Flush()
		return
	}
	c.JSON(statusCode, gin.H{
		"error": gin.H{
			"type":    errType,
			"message": message,
		},
	})
}

// anthropicChatStreamHasUsage distinguishes an explicit usage object from
// omitted/null usage before the Anthropic->Responses conversion loses that distinction.
func anthropicChatStreamHasUsage(event *apicompat.AnthropicStreamEvent, payload []byte) bool {
	switch event.Type {
	case "message_start":
		return event.Message != nil && gjson.GetBytes(payload, "message.usage").IsObject()
	case "message_delta":
		return event.Usage != nil
	default:
		return false
	}
}

// chatReplaysAnthropicThinking reports whether Chat carries signed thinking blocks for the
// upstream model: one that signs them, under a name /v1/messages also treats as Claude.
// A prefixed spelling such as anthropic/claude-opus-5-5 passes the first test only.
func chatReplaysAnthropicThinking(mappedModel string) bool {
	return approuting.IsClaude55SignedThinkingModel(mappedModel) && ShouldPreFilterThinkingBlocks(mappedModel)
}

// thinkingBlockDeletions returns the edits that delete the thinking and redacted_thinking
// blocks of an Anthropic request, and any message left empty, each with one adjacent comma.
// It only reads body. Applying the edits leaves every other byte as first sent.
func thinkingBlockDeletions(body []byte) []jsonview.Edit {
	view := gatewayprotocol.RequestJSONReadOnlyString(body)
	var edits []jsonview.Edit
	deleteItems := func(items []gjson.Result, drop func(gjson.Result) bool) {
		kept := false
		for i, item := range items {
			if !drop(item) {
				kept = true
				continue
			}
			start, end := item.Index, item.Index+len(item.Raw)
			if kept {
				start = items[i-1].Index + len(items[i-1].Raw)
			} else if i+1 < len(items) {
				end = items[i+1].Index
			}
			if edit, ok := jsonview.NewEdit(gjson.Result{Index: start, Raw: view[start:end]}, ""); ok {
				edits = append(edits, edit)
			}
		}
	}
	isThinking := func(block gjson.Result) bool {
		t := block.Get("type").String()
		return t == "thinking" || t == "redacted_thinking"
	}
	deleteItems(gjson.Get(view, "messages").Array(), func(msg gjson.Result) bool {
		content := msg.Get("content")
		if !content.IsArray() {
			return false
		}
		blocks := content.Array()
		if len(blocks) > 0 && !slices.ContainsFunc(blocks, func(b gjson.Result) bool { return !isThinking(b) }) {
			return true
		}
		deleteItems(blocks, isThinking)
		return false
	})
	return edits
}
