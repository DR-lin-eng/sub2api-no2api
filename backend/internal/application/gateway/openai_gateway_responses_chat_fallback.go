package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

const OpenAIResponsesToolsUnsupportedReason domain.GatewayFailureReason = "openai_responses_tools_unsupported"

// forwardResponsesViaRawChatCompletions serves /v1/responses clients through an
// upstream that only supports /v1/chat/completions.
func (s *OpenAIGatewayService) forwardResponsesViaRawChatCompletions(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
	startTime time.Time,
) (*domain.OpenAIForwardResult, error) {

	var responsesReq apicompat.ResponsesRequest
	if err := jsonx.Unmarshal(body, &responsesReq); err != nil {
		writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body")
		return nil, fmt.Errorf("parse responses request: %w", err)
	}
	requestedStream := responsesReq.Stream
	deepSeekCompact := isOpenAINativeCompactionV2(c) &&
		HasCompactionTriggerInInput(body) &&
		isDeepSeekSemanticsChatUpstream(account, account.GetMappedModel(responsesReq.Model))
	compactRequest, hasCompatCompactionItem := inspectCompatCompactionInput(body)
	compactClientStream := compactRequest && requestedStream
	if deepSeekCompact {
		rewrittenBody, err := buildDeepSeekCompactChatBody(body)
		if err != nil {
			writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
			return nil, fmt.Errorf("build deepseek compact chat body: %w", err)
		}
		body = rewrittenBody
		compactRequest = true
		compactClientStream = requestedStream
		if err := jsonx.Unmarshal(body, &responsesReq); err != nil {
			writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse rewritten request body")
			return nil, fmt.Errorf("parse rewritten responses request: %w", err)
		}
	} else if hasCompatCompactionItem {
		rewrittenBody, err := rewriteCompatCompactRequestBody(body)
		if err != nil {
			writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
			return nil, fmt.Errorf("rewrite compact-compatible request: %w", err)
		}
		body = rewrittenBody
		if err := jsonx.Unmarshal(body, &responsesReq); err != nil {
			writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse rewritten request body")
			return nil, fmt.Errorf("parse rewritten responses request: %w", err)
		}
	}
	originalModel := strings.TrimSpace(responsesReq.Model)
	if originalModel == "" {
		writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return nil, fmt.Errorf("missing model in request")
	}

	clientStream := responsesReq.Stream
	serviceTier := extractOpenAIServiceTierFromBody(body)
	// custom 工具（如 codex 的 exec）降级为 function 工具转发，回程需按名字还原为
	// custom_tool_call 项，先记下名字集合；tool_search 工具同理，回程还原为
	// tool_search_call 项；namespace 子工具（如 MCP 工具）摊平转发，回程按映射还原
	// 为带 namespace 字段的 function_call 项。
	chatInput, err := apicompat.PrepareResponsesChatInput(&responsesReq)
	if err != nil {
		writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, fmt.Errorf("resolve responses tools: %w", err)
	}
	effectiveTools := chatInput.Tools
	billingModel := domain.ResolveOpenAIForwardModel(account, originalModel, "")
	upstreamModel := domain.NormalizeOpenAIModelForUpstream(account, billingModel)
	checked, effortErr := s.prepareGPT63HTTP(ctx, c, account, body, upstreamModel, gpt63Responses, nil)
	if effortErr != nil {
		return nil, effortErr
	}
	if len(checked) > 0 && &checked[0] != &body[0] {
		body = checked
		if responsesReq.Reasoning == nil {
			responsesReq.Reasoning = &apicompat.ResponsesReasoning{}
		}
		responsesReq.Reasoning.Effort = gjson.GetBytes(body, "reasoning.effort").String()
	}
	if domain.IsOpenAIGPT63Model(upstreamModel) || domain.IsOpenAIGPT62Model(upstreamModel) {
		responsesReq.Temperature = nil
		responsesReq.TopP = nil
	}

	persistent := account.IsOpenAIApiKey() && usesGPT63PersistentReasoning(body, upstreamModel)
	videoInput := hasResponsesVideoInput(effectiveTools, responsesReq.Input)
	if videoInput || persistent || (requiresResponsesForToolCalls(upstreamModel) && len(effectiveTools) > 0) {
		feature := "tool calls"
		if videoInput {
			feature = "video input"
		} else if persistent {
			feature = "persistent reasoning"
		}
		err := fmt.Errorf("%s requires Responses for %s; this account only supports Chat Completions", domain.NormalizeKnownOpenAICodexModel(upstreamModel), feature)
		if s.accountRepo != nil {
			return nil, &domain.UpstreamFailoverError{
				StatusCode: http.StatusBadRequest, Scope: domain.GatewayFailureScopeRequest,
				Reason: OpenAIResponsesToolsUnsupportedReason, NextAccountAction: domain.NextAccountRetry,
				ClientStatusCode: http.StatusBadRequest, ClientMessage: err.Error(),
			}
		}
		writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, err
	}
	customTools := apicompat.CustomToolNames(effectiveTools)
	toolSearch := apicompat.HasToolSearchTool(effectiveTools)
	namespaceTools := apicompat.NamespaceToolNames(effectiveTools)

	chatReq, err := chatInput.ChatRequest()
	if err != nil {
		writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, fmt.Errorf("convert responses to chat completions: %w", err)
	}

	chatReq.Model = upstreamModel
	if clientStream {
		chatReq.StreamOptions = &apicompat.ChatStreamOptions{IncludeUsage: true}
	}

	chatBody, err := jsonx.Marshal(chatReq)
	if err != nil {
		return nil, fmt.Errorf("marshal chat completions fallback request: %w", err)
	}
	chatBody = stripDeepSeekUnsupportedChatResponseFormat(account, chatBody)
	chatBody, err = s.ApplyOpenAIFastPolicyToBody(ctx, account, upstreamModel, chatBody)
	if err != nil {
		var blocked *OpenAIFastBlockedError
		if errors.As(err, &blocked) {
			WriteOpenAIFastPolicyBlockedResponse(c, blocked)
		}
		return nil, err
	}
	if serviceTier == nil || s.usesCodexTierBilling(account) {
		serviceTier = extractOpenAIServiceTierFromBody(chatBody)
	}

	logger.L().Debug("openai responses: forwarding via raw chat completions",
		zap.Int64("account_id", account.ID),
		zap.String("original_model", originalModel),
		zap.String("billing_model", billingModel),
		zap.String("upstream_model", upstreamModel),
		zap.Bool("stream", clientStream),
	)

	// Build and send upstream request via the shared CC pipeline
	apiKey, targetURL, err := s.resolveCCFallbackTarget(account)
	if err != nil {
		return nil, err
	}
	var resp *http.Response
	for attempt := 0; ; attempt++ {
		resp, err = s.sendCCUpstreamRequest(ctx, c, account, targetURL, chatBody, clientStream, apiKey, account.GetOpenAIUserAgent(), "")
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < http.StatusBadRequest {
			break
		}

		respBody, upstreamMsg, complete := s.readOpenAIUpstreamErrorWithCompleteness(resp)
		// DeepSeek compact requests go through Chat. Keep the converted
		// summary prompt and retry at most once on this same account.
		if deepSeekCompact && complete && attempt == 0 {
			if retryBody, fallback, retry := s.prepareOpenAICompactFallbackRetry(
				ctx, c, account, originalModel, chatBody, resp.StatusCode, upstreamMsg, respBody, false,
			); retry {
				chatBody, upstreamModel = retryBody, fallback
				serviceTier = extractOpenAIServiceTierFromBody(chatBody)
				continue
			}
		}
		if foErr := s.failoverOpenAIUpstreamHTTPError(ctx, c, account, resp, respBody, upstreamMsg, upstreamModel); foErr != nil {
			return nil, foErr
		}
		return s.HandleErrorResponse(ctx, resp, c, account, chatBody, billingModel)
	}
	defer func() { _ = resp.Body.Close() }()

	// Only serialized Chat fields survive Responses conversion and fallback.
	reasoningEffort := extractOpenAIReasoningEffortFromBody(chatBody, upstreamModel, billingModel, originalModel)
	reasoningEffort = gatewayprotocol.ApplyThinkingEnabledFallback(reasoningEffort, body, billingModel)

	if compactRequest {
		return s.bufferCompatCompactAsResponses(c, resp, originalModel, compactClientStream, billingModel, upstreamModel, reasoningEffort, serviceTier, startTime, deepSeekCompact)
	}
	if clientStream {
		return s.streamChatCompletionsAsResponses(c, resp, account, originalModel, customTools, toolSearch, namespaceTools, billingModel, upstreamModel, reasoningEffort, serviceTier, startTime, account.IsCodexThinkingTagNormalizationEnabled())
	}
	return s.bufferChatCompletionsAsResponses(c, resp, originalModel, customTools, toolSearch, namespaceTools, billingModel, upstreamModel, reasoningEffort, serviceTier, startTime, account.IsCodexThinkingTagNormalizationEnabled())
}

func (s *OpenAIGatewayService) bufferCompatCompactAsResponses(
	c *gin.Context,
	resp *http.Response,
	originalModel string,
	clientWantsStream bool,
	billingModel string,
	upstreamModel string,
	reasoningEffort *string,
	serviceTier *string,
	startTime time.Time,
	deepSeekCompact bool,
) (*domain.OpenAIForwardResult, error) {
	requestID := resp.Header.Get("x-request-id")
	ccResp, usage, err := s.readCCUpstreamJSONResponse(c, resp, writeOpenAIResponsesFallbackError)
	if err != nil {
		return nil, err
	}
	if requestID == "" {
		requestID = ccResp.ID
	}

	var compactResp *apicompat.ResponsesResponse
	if deepSeekCompact {
		converted := apicompat.ChatCompletionsResponseToResponsesWithOptions(ccResp, originalModel, nil, false, nil, apicompat.ChatCompletionsResponsesBridgeOptions{})
		summary := compactSummaryTextFromResponses(converted.Output)
		if summary == "" && len(ccResp.Choices) > 0 {
			summary = strings.TrimSpace(chatMessagePlainText(ccResp.Choices[0].Message.Content))
		}
		if summary == "" {
			writeOpenAIResponsesFallbackError(c, http.StatusBadGateway, "upstream_error", "compact response carries no summary text")
			return nil, fmt.Errorf("build deepseek compact response: summary is empty")
		}
		compactResp = buildDeepSeekCompactResponse(converted, summary)
		compactResp.Model = originalModel
	} else {
		compactResp, err = buildCompatCompactResponse(ccResp, originalModel)
		if err != nil {
			writeOpenAIResponsesFallbackError(c, http.StatusBadGateway, "upstream_error", err.Error())
			return nil, fmt.Errorf("build compact response: %w", err)
		}
	}
	encoded, err := jsonx.Marshal(compactResp)
	if err != nil {
		return nil, fmt.Errorf("encode compact response: %w", err)
	}

	if s.responseHeaderFilter != nil {
		responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	}
	if clientWantsStream {
		payload, ok := buildOpenAICompactSSEPayload(encoded)
		if !ok {
			writeOpenAIResponsesFallbackError(c, http.StatusBadGateway, "upstream_error", "Failed to build compact stream payload")
			return nil, fmt.Errorf("build compact SSE payload")
		}
		header := c.Writer.Header()
		header.Set("Content-Type", "text/event-stream")
		header.Set("Cache-Control", "no-cache")
		header.Set("Connection", "keep-alive")
		header.Set("X-Accel-Buffering", "no")
		c.Writer.WriteHeader(http.StatusOK)
		_, _ = c.Writer.Write(payload)
		c.Writer.Flush()
	} else {
		c.Data(http.StatusOK, "application/json", encoded)
	}

	return &domain.OpenAIForwardResult{
		UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),

		RequestID:       requestID,
		Usage:           usage,
		Model:           originalModel,
		BillingModel:    billingModel,
		UpstreamModel:   upstreamModel,
		ReasoningEffort: reasoningEffort,
		ServiceTier:     serviceTier,
		Stream:          clientWantsStream,
		Duration:        time.Since(startTime),
	}, nil
}

func (s *OpenAIGatewayService) bufferChatCompletionsAsResponses(
	c *gin.Context,
	resp *http.Response,
	originalModel string,
	customTools map[string]bool,
	toolSearch bool,
	namespaceTools map[string]apicompat.NamespacedToolName,
	billingModel string,
	upstreamModel string,
	reasoningEffort *string,
	serviceTier *string,
	startTime time.Time,
	normalizeLiteralThinking bool,
) (*domain.OpenAIForwardResult, error) {
	requestID := resp.Header.Get("x-request-id")
	ccResp, usage, err := s.readCCUpstreamJSONResponse(c, resp, writeOpenAIResponsesFallbackError)
	if err != nil {
		return nil, err
	}
	responsesResp := apicompat.ChatCompletionsResponseToResponsesWithOptions(ccResp, originalModel, customTools, toolSearch, namespaceTools, apicompat.ChatCompletionsResponsesBridgeOptions{NormalizeLiteralThinking: normalizeLiteralThinking})

	if s.responseHeaderFilter != nil {
		responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	}
	c.JSON(http.StatusOK, responsesResp)

	return &domain.OpenAIForwardResult{
		UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),

		RequestID:       requestID,
		Usage:           usage,
		Model:           originalModel,
		BillingModel:    billingModel,
		UpstreamModel:   upstreamModel,
		ReasoningEffort: reasoningEffort,
		ServiceTier:     serviceTier,
		Stream:          false,
		Duration:        time.Since(startTime),
	}, nil
}

func (s *OpenAIGatewayService) streamChatCompletionsAsResponses(
	c *gin.Context,
	resp *http.Response,
	account *domain.Account,
	originalModel string,
	customTools map[string]bool,
	toolSearch bool,
	namespaceTools map[string]apicompat.NamespacedToolName,
	billingModel string,
	upstreamModel string,
	reasoningEffort *string,
	serviceTier *string,
	startTime time.Time,
	normalizeLiteralThinking bool,
) (*domain.OpenAIForwardResult, error) {
	requestID := resp.Header.Get("x-request-id")
	writeStreamHeaders := s.newStreamHeaderWriter(c, resp.Header)

	state := apicompat.NewChatCompletionsToResponsesStreamStateWithOptions(originalModel, apicompat.ChatCompletionsResponsesBridgeOptions{NormalizeLiteralThinking: normalizeLiteralThinking})
	state.CustomTools = customTools
	state.ToolSearchDeclared = toolSearch
	state.NamespaceTools = namespaceTools
	clientDisconnected := false

	writeEvents := func(events []apicompat.ResponsesStreamEvent) {
		if clientDisconnected || len(events) == 0 {
			return
		}
		writeStreamHeaders()
		for _, event := range events {
			sse, err := apicompat.ResponsesEventToSSE(event)
			if err != nil {
				logger.L().Warn("openai responses chat fallback: failed to marshal stream event",
					zap.Error(err),
					zap.String("request_id", requestID),
				)
				continue
			}
			if _, err := fmt.Fprint(c.Writer, sse); err != nil {
				clientDisconnected = true
				logger.L().Debug("openai responses chat fallback: client disconnected, continuing to drain upstream for billing",
					zap.Error(err),
					zap.String("request_id", requestID),
				)
				return
			}
		}
		c.Writer.Flush()
	}

	scan := s.scanCCStream(c.Request.Context(), resp, "openai responses chat fallback", requestID, startTime, account, upstreamModel, func(chunk *apicompat.ChatCompletionsChunk) {
		for _, choice := range chunk.Choices {
			if choice.FinishReason != nil && *choice.FinishReason == "content_filter" {
				gatewayprotocol.MarkOpsOpenAISafety(c, gatewayprotocol.OpenAISafetyMark{UpstreamStatus: 200, Code: "content_filter", Category: "openai_safety:content_filter", UpstreamRequestID: requestID, Message: "Response filtered by upstream content_filter"})
				break
			}
		}
		writeEvents(apicompat.ChatCompletionsChunkToResponsesEvents(chunk, state))
	})

	if scan.PolicyPayload != nil {
		markOpenAICyberPolicyEvent(c, scan.PolicyPayload, http.StatusOK, &scan.Usage)
		policyErr, _ := writeOpenAIUpstreamPolicyErrorForEndpoint(c, http.StatusOK, scan.PolicyPayload)
		return &domain.OpenAIForwardResult{
			UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
			UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),

			RequestID: requestID, Usage: scan.Usage, Model: originalModel,
			BillingModel: billingModel, UpstreamModel: upstreamModel, Stream: true,
			Duration: time.Since(startTime), FirstTokenMs: scan.FirstTokenMs,
		}, policyErr
	}

	if scan.Err != nil {
		return &domain.OpenAIForwardResult{
			UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
			UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),

			RequestID:       requestID,
			Usage:           scan.Usage,
			Model:           originalModel,
			BillingModel:    billingModel,
			UpstreamModel:   upstreamModel,
			ReasoningEffort: reasoningEffort,
			ServiceTier:     serviceTier,
			Stream:          true,
			Duration:        time.Since(startTime),
			FirstTokenMs:    scan.FirstTokenMs,
		}, fmt.Errorf("stream usage incomplete: %w", scan.Err)
	}
	if err := state.ValidateToolCallArguments(); err != nil {
		return &domain.OpenAIForwardResult{
			UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
			UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),

			RequestID:       requestID,
			Usage:           scan.Usage,
			Model:           originalModel,
			BillingModel:    billingModel,
			UpstreamModel:   upstreamModel,
			ReasoningEffort: reasoningEffort,
			ServiceTier:     serviceTier,
			Stream:          true,
			Duration:        time.Since(startTime),
			FirstTokenMs:    scan.FirstTokenMs,
		}, fmt.Errorf("invalid tool call arguments from upstream: %w", err)
	}

	writeEvents(apicompat.FinalizeChatCompletionsResponsesStream(state))
	if !clientDisconnected {
		writeStreamHeaders()
		if _, err := fmt.Fprint(c.Writer, "data: [DONE]\n\n"); err != nil {
			clientDisconnected = true
		}
		if !clientDisconnected {
			c.Writer.Flush()
		}
	}
	if !scan.SawDone {
		logCCStreamMissingDoneSentinel("openai responses chat fallback", requestID)
	}

	return &domain.OpenAIForwardResult{
		UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),

		RequestID:       requestID,
		Usage:           scan.Usage,
		Model:           originalModel,
		BillingModel:    billingModel,
		UpstreamModel:   upstreamModel,
		ReasoningEffort: reasoningEffort,
		ServiceTier:     serviceTier,
		Stream:          true,
		Duration:        time.Since(startTime),
		FirstTokenMs:    scan.FirstTokenMs,
	}, nil
}

func chatChunkStartsResponsesOutput(chunk *apicompat.ChatCompletionsChunk) bool {
	if chunk == nil {
		return false
	}
	for _, choice := range chunk.Choices {
		if choice.Delta.Content != nil || choice.Delta.ReasoningContent != nil || len(choice.Delta.ToolCalls) > 0 {
			return true
		}
	}
	return false
}

func hasResponsesVideoInput(tools []apicompat.ResponsesTool, input []byte) bool {
	for _, tool := range tools {
		if tool.Type == "video_read" {
			return true
		}
	}
	return openaivideo.HasVideoInput(input)
}
