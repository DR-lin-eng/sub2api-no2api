package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func (s *OpenAIGatewayService) handleNonStreamingResponsePassthrough(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *domain.Account,
	originalModel string,
	mappedModel string,
) (*openaiNonStreamingResultPassthrough, error) {
	beginOpenAITimingObservation(c)
	if openAIStreamResponseMetadataTrailersActive(c) {
		declareOpenAIStreamResponseMetadataTrailers(c)
	}
	body, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, gatewayprotocol.OpenAITooLargeError)
	if err != nil {
		if errors.Is(err, gatewayprotocol.ErrUpstreamResponseBodyTooLarge) {
			return nil, err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		failoverErr := s.handleOpenAIUpstreamTransportError(ctx, c, account, err, true)
		if typed, ok := failoverErr.(*domain.UpstreamFailoverError); ok && !gatewayprotocol.ClassifyOpenAITransportError(err).Persistent() {
			markOpenAIPassthroughTransportRetry(typed)
		}
		return nil, failoverErr
	}
	looksSSE := bodyHasSSEFraming(body)
	markBufferedSafety(c, body, resp.Header.Get("x-request-id"), looksSSE)
	observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	}
	observeOpenAITimingBody(c, body)
	if looksSSE {
		ObserveOpenAISSEBody(observer, string(body))
	} else {
		observer.ObserveOpenAI(body, strings.TrimSpace(gjson.GetBytes(body, "type").String()))
	}

	// Detect SSE responses from upstream and convert to JSON.
	// Some upstreams (e.g. other sub2api instances) may return SSE even when
	// stream=false was requested. Without this conversion the client would
	// receive raw SSE text or a terminal event with empty output.
	if isEventStreamResponse(resp.Header) || looksSSE {
		return s.handlePassthroughSSEToJSONWithAccount(resp, c, body, originalModel, mappedModel, account)
	}
	if failurePayload, failure := extractOpenAIJSONFailureEnvelope(body); failure {
		return nil, s.handleOpenAINonStreamingFailureEnvelope(resp, c, account, failurePayload, body, true, mappedModel)
	}

	usage := &domain.OpenAIUsage{}
	usageParsed := false
	if len(body) > 0 {
		if parsedUsage, ok := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(body); ok {
			*usage = parsedUsage
			usageParsed = true
		}
	}
	if !usageParsed {
		// 兜底：尝试从 SSE 文本中解析 usage
		usage = s.parseSSEUsageFromBody(string(body))
	}

	stagedHeaders := stageOpenAIPassthroughResponseHeaders(resp.Header, s.responseHeaderFilter)
	if c.Writer.Written() {
		setOpenAIStreamResponseMetadataTrailers(c, stagedHeaders)
		s.noteStagedOpenAICodexTurnStateCommitted(c, account, stagedHeaders)
	} else {
		applyOpenAIPassthroughResponseHeaders(c, stagedHeaders)
		s.relayOpenAICodexTurnState(c, account, resp.Header)
		if requestID := strings.TrimSpace(resp.Header.Get("x-request-id")); requestID != "" {
			c.Header("x-request-id", requestID)
		}
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	// The body was accepted as JSON above, so a text/event-stream declaration
	// on the upstream response would make clients parse the JSON as SSE.
	// Set the header explicitly: c.Data keeps an existing Content-Type that
	// writeOpenAIPassthroughResponseHeaders copied from the upstream.
	if isEventStreamResponse(resp.Header) {
		contentType = "application/json"
		c.Writer.Header().Set("Content-Type", contentType)
	}
	if originalModel != "" && mappedModel != "" && originalModel != mappedModel {
		body = s.replaceModelInResponseBody(body, mappedModel, originalModel)
	}
	body, err = restoreOpenAIResponsesNamespacePayload(c, body)
	if err != nil {
		return nil, fmt.Errorf("restore OpenAI passthrough namespace response: %w", err)
	}
	body = restoreOpenAIResponsesInstructionsEchoInResponse(c, body)
	body = filterOpenAIWhitespaceMessagesJSON(body)
	if !writeOpenAICompactSSEBridge(c, resp.StatusCode, body) {
		c.Data(resp.StatusCode, contentType, body)
	}
	return &openaiNonStreamingResultPassthrough{
		OpenAIUsage:      usage,
		usage:            usage,
		responseID:       extractOpenAIResponseIDFromJSONBytes(body),
		imageCount:       extractOpenAIImagesBillableCountFromJSONBytes(body),
		imageOutputSizes: gatewayprotocol.CollectOpenAIResponseImageOutputSizesFromJSONBytes(body),
	}, nil
}

func (s *OpenAIGatewayService) handlePassthroughSSEToJSONWithAccount(
	resp *http.Response,
	c *gin.Context,
	body []byte,
	originalModel string,
	mappedModel string,
	account *domain.Account,
) (*openaiNonStreamingResultPassthrough, error) {
	if openAIStreamResponseMetadataTrailersActive(c) {
		declareOpenAIStreamResponseMetadataTrailers(c)
	}
	bodyText := string(body)
	captureOpenAICodexTurnStateFromSSE(resp.Header, bodyText)
	if failurePayload, failure := extractOpenAISSEFailureEvent(bodyText); failure {
		if denied := openAIEventWorkspaceIPFailure(account, failurePayload, resp.Header); denied != nil {
			return nil, denied
		}
		if !markOpenAICyberPolicyEvent(c, failurePayload, http.StatusOK, s.parseSSEUsageFromBody(bodyText)) {
			markClaudeStreamFailure(c, account, "response.failed", failurePayload, originalModel, mappedModel)
		}
		if policyErr, handled := writeOpenAIUpstreamPolicyError(c, resp.StatusCode, failurePayload); handled {
			return nil, policyErr
		}
		failedMessage := extractOpenAISSEErrorMessage(failurePayload)
		if failedMessage == "" {
			failedMessage = "Upstream response failed"
		}
		if !openAIResponseFailureHasSemanticOutput(bodyText, failurePayload) {
			if handledErr, handled := s.handleOpenAIResponseFailedBeforeOutput(
				c, account, true, strings.TrimSpace(resp.Header.Get("x-request-id")),
				failurePayload, failedMessage, resp.Header, mappedModel, nil,
			); handled {
				return nil, handledErr
			}
		} else {
			s.applyCompatStreamTerminalAccountError(c, account, failurePayload, mappedModel)
			s.applyOpenAICapacityModelCooldownForRequest(c, account, failurePayload, mappedModel)
			s.recordOpenAIStreamUpstreamError(c, account, true, strings.TrimSpace(resp.Header.Get("x-request-id")), "http_error", failurePayload, failedMessage)
			logger.LegacyPrintf("service.openai_gateway", "OpenAI passthrough non-streaming response.failed after semantic output; failover skipped: response already produced output")
			if openAIStreamFailureIsExplicitlyRetryable(failurePayload, failedMessage) {
				failedMessage = openAIReplayUnsafeTransientFailureMessage
			}
		}
		return nil, s.writeOpenAINonStreamingProtocolError(resp, c, account, failurePayload, failedMessage)
	}
	finalResponse, ok := ExtractOpenAINonStreamingFinalResponse(bodyText)

	usage := &domain.OpenAIUsage{}
	if ok {
		if parsedUsage, parsed := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(finalResponse); parsed {
			*usage = parsedUsage
		}
		// When the terminal event has an empty output array, reconstruct
		// output from accumulated delta events so the client gets full content.
		if len(gjson.GetBytes(finalResponse, "output").Array()) == 0 {
			if outputJSON, reconstructed := reconstructResponseOutputFromSSE(bodyText); reconstructed {
				if patched, err := sjson.SetRawBytes(finalResponse, "output", outputJSON); err == nil {
					finalResponse = patched
				}
			}
		}
		finalResponse = supplementCompactionItemFromSSE(c, finalResponse, bodyText)
		gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, http.StatusOK, finalResponse, resp.Header.Get("x-request-id"))
		body = finalResponse
		if originalModel != "" && mappedModel != "" && originalModel != mappedModel {
			body = s.replaceModelInResponseBody(body, mappedModel, originalModel)
		}
		// Correct tool calls in final response
		body = s.correctToolCallsInResponseBody(body)
		restoredBody, restoreErr := restoreOpenAIResponsesNamespacePayload(c, body)
		if restoreErr != nil {
			return nil, fmt.Errorf("restore OpenAI passthrough namespace response: %w", restoreErr)
		}
		body = restoreOpenAIResponsesInstructionsEchoInResponse(c, restoredBody)
	} else {
		usage = s.parseSSEUsageFromBody(bodyText)
		if originalModel != "" && mappedModel != "" && originalModel != mappedModel {
			bodyText = s.replaceModelInSSEBody(bodyText, mappedModel, originalModel)
		}
		bodyText = restoreOpenAIResponsesInstructionsEchoInSSEBody(c, bodyText)
		body = []byte(bodyText)
	}

	stagedHeaders := stageOpenAIPassthroughResponseHeaders(resp.Header, s.responseHeaderFilter)
	if c.Writer.Written() {
		setOpenAIStreamResponseMetadataTrailers(c, stagedHeaders)
		s.noteStagedOpenAICodexTurnStateCommitted(c, account, stagedHeaders)
	} else {
		applyOpenAIPassthroughResponseHeaders(c, stagedHeaders)
		s.relayOpenAICodexTurnState(c, account, resp.Header)
		if requestID := strings.TrimSpace(resp.Header.Get("x-request-id")); requestID != "" {
			c.Header("x-request-id", requestID)
		}
	}

	contentType := "application/json; charset=utf-8"
	if !ok {
		contentType = resp.Header.Get("Content-Type")
		if contentType == "" {
			contentType = "text/event-stream"
		}
	}
	body = filterOpenAIWhitespaceMessagesJSON(body)
	if !writeOpenAICompactSSEBridge(c, resp.StatusCode, body) {
		if ok {
			c.Writer.Header().Set("Content-Type", contentType)
		}
		c.Data(resp.StatusCode, contentType, body)
	}

	return &openaiNonStreamingResultPassthrough{
		OpenAIUsage:      usage,
		usage:            usage,
		responseID:       extractOpenAIResponseIDFromJSONBytes(body),
		imageCount:       extractOpenAIImagesBillableCountFromSSEBody(bodyText),
		imageOutputSizes: CollectOpenAIImageOutputSizesFromSSEBody(bodyText),
	}, nil
}
