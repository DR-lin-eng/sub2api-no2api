package gateway

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type openaiNonStreamingResult struct {
	*domain.OpenAIUsage
	usage            *domain.OpenAIUsage
	responseID       string
	imageCount       int
	imageOutputSizes []string
	// searchCount is the number of xAI server-side search calls (Grok only).
	searchCount int
}

func (s *OpenAIGatewayService) handleNonStreamingResponse(ctx context.Context, resp *http.Response, c *gin.Context, account *domain.Account, originalModel, mappedModel string) (*openaiNonStreamingResult, error) {
	beginOpenAITimingObservation(c)
	compact := account != nil && account.IsGrok() && (gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) || (ctx != nil && ctx.Value(grokCompactKey{}) == true))
	body, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, gatewayprotocol.OpenAITooLargeError)
	if err != nil {
		return nil, err
	}
	markOpenAIVerificationRecommendationFromBody(c, body, resp.StatusCode)
	bodyLooksLikeSSE := bodyHasSSEFraming(body)
	markBufferedSafety(c, body, resp.Header.Get("x-request-id"), bodyLooksLikeSSE)
	observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	}
	observeOpenAITimingBody(c, body)
	if bodyLooksLikeSSE {
		ObserveOpenAISSEBody(observer, string(body))
	} else {
		observer.ObserveOpenAI(body, strings.TrimSpace(gjson.GetBytes(body, "type").String()))
	}

	// Prefer a complete JSON body over a mislabeled SSE content type. A line
	// framing check prevents ordinary JSON strings containing "data:" from being
	// mistaken for SSE, while real SSE retains the existing account-aware bridge.
	if isEventStreamResponse(resp.Header) {
		if _, jsonOK := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(body); bodyLooksLikeSSE || !jsonOK {
			return s.handleSSEToJSONWithCompact(resp, c, body, originalModel, mappedModel, account, false, compact)
		}
	}

	// For OAuth accounts, also fall back to a body-content heuristic because
	// the upstream may omit the Content-Type header while still sending SSE.
	// This heuristic is NOT applied to API-key accounts to avoid false
	// positives on JSON responses that coincidentally contain "data:" or
	// "event:" in their text content.
	if account != nil && account.Type == domain.AccountTypeOAuth && bodyLooksLikeSSE {
		return s.handleSSEToJSONWithCompact(resp, c, body, originalModel, mappedModel, account, false, compact)
	}
	if compact && !bodyLooksLikeSSE {
		body, err = convertGrokResponseToOpenAICompact(body)
		if err != nil {
			return nil, fmt.Errorf("convert Grok compact response: %w", err)
		}
	}

	usageValue, usageOK := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(body)
	if !usageOK {
		if bodyLooksLikeSSE {
			return s.handleSSEToJSONWithCompact(resp, c, body, originalModel, mappedModel, account, false, compact)
		}
		if failurePayload, failure := extractOpenAIJSONFailureEnvelope(body); failure {
			return nil, s.handleOpenAINonStreamingFailureEnvelope(resp, c, account, failurePayload, body, false, mappedModel)
		}
		return nil, fmt.Errorf("parse response: invalid json response")
	}
	if failurePayload, failure := extractOpenAIJSONFailureEnvelope(body); failure {
		return nil, s.handleOpenAINonStreamingFailureEnvelope(resp, c, account, failurePayload, body, false, mappedModel)
	}
	usage := &usageValue

	// Replace model in response if needed
	if originalModel != mappedModel {
		body = s.replaceModelInResponseBody(body, mappedModel, originalModel)
	}
	body, err = restoreGrokResponsesClientToolPayload(c, body)
	if err != nil {
		return nil, fmt.Errorf("restore Grok Responses client tool response: %w", err)
	}
	body, err = restoreOpenAIResponsesNamespacePayload(c, body)
	if err != nil {
		return nil, fmt.Errorf("restore OpenAI namespace response: %w", err)
	}
	body = restoreOpenAIResponsesInstructionsEchoInResponse(c, body)
	body = ensureOpenAIResponseObjectCreatedAt(body)
	responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	s.relayOpenAICodexTurnState(c, account, resp.Header)

	contentType := "application/json"
	if s.cfg != nil && !s.cfg.Security.ResponseHeaders.Enabled {
		if upstreamType := resp.Header.Get("Content-Type"); upstreamType != "" {
			contentType = upstreamType
		}
	}
	// The body was accepted as JSON above, so a text/event-stream declaration
	// on the upstream response would make clients parse the JSON as SSE.
	// Set the header explicitly: c.Data keeps an existing Content-Type that
	// WriteFilteredHeaders copied from the upstream.
	if isEventStreamResponse(resp.Header) {
		contentType = "application/json"
		c.Writer.Header().Set("Content-Type", contentType)
	}

	body = filterOpenAIWhitespaceMessagesJSON(body)
	if !writeOpenAICompactSSEBridge(c, resp.StatusCode, body) {
		c.Data(resp.StatusCode, contentType, body)
	}

	return &openaiNonStreamingResult{
		OpenAIUsage:      usage,
		usage:            usage,
		responseID:       extractOpenAIResponseIDFromJSONBytes(body),
		imageCount:       extractOpenAIImagesBillableCountFromJSONBytes(body),
		imageOutputSizes: gatewayprotocol.CollectOpenAIResponseImageOutputSizesFromJSONBytes(body),
		searchCount:      grokupstream.GrokSearchCountForAccount(account, grokupstream.CountGrokNativeSearchCallsFromJSONBytes, body),
	}, nil
}

func isEventStreamResponse(header http.Header) bool {
	contentType := strings.ToLower(header.Get("Content-Type"))
	return strings.Contains(contentType, "text/event-stream")
}

// bodyHasSSEFraming reports whether body contains genuine SSE framing by
// scanning for physical lines that begin with the "data:" or "event:"
// field names, per the SSE spec. Unlike a raw substring scan, this does not
// match when those strings only appear embedded inside JSON string values
// (e.g. "data: foo" quoted as part of an assistant text field), since such
// occurrences never start a physical line in a valid JSON encoding.
func bodyHasSSEFraming(body []byte) bool {
	for line := range bytes.Lines(body) {
		if bytes.HasPrefix(line, []byte("data:")) || bytes.HasPrefix(line, []byte("event:")) {
			return true
		}
	}
	return false
}

func (s *OpenAIGatewayService) handleSSEToJSON(resp *http.Response, c *gin.Context, body []byte, originalModel, mappedModel string) (*openaiNonStreamingResult, error) {
	return s.handleSSEToJSONWithAccount(resp, c, body, originalModel, mappedModel, nil, false)
}

func (s *OpenAIGatewayService) handleSSEToJSONWithAccount(
	resp *http.Response,
	c *gin.Context,
	body []byte,
	originalModel string,
	mappedModel string,
	account *domain.Account,
	passthrough bool,
) (*openaiNonStreamingResult, error) {
	return s.handleSSEToJSONWithCompact(resp, c, body, originalModel, mappedModel, account, passthrough, account != nil && account.IsGrok() && gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c))
}

func (s *OpenAIGatewayService) handleSSEToJSONWithCompact(
	resp *http.Response,
	c *gin.Context,
	body []byte,
	originalModel string,
	mappedModel string,
	account *domain.Account,
	passthrough, compact bool,
) (*openaiNonStreamingResult, error) {
	bodyText := string(body)
	markOpenAIVerificationRecommendationFromBody(c, body, resp.StatusCode)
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
		if compact && isOpenAIStreamDeterministicClientError(failurePayload, failedMessage) {
			return nil, s.writeTerminalClientError(resp, c, account, failurePayload, failedMessage)
		}
		if !openAIResponseFailureHasSemanticOutput(bodyText, failurePayload) {
			if handledErr, handled := s.handleOpenAIResponseFailedBeforeOutput(
				c, account, passthrough, strings.TrimSpace(resp.Header.Get("x-request-id")),
				failurePayload, failedMessage, resp.Header, mappedModel, nil,
			); handled {
				return nil, handledErr
			}
		} else {
			s.applyCompatStreamTerminalAccountError(c, account, failurePayload, mappedModel)
			s.applyOpenAICapacityModelCooldownForRequest(c, account, failurePayload, mappedModel)
			// The body is buffered for stream=false, but an earlier semantic delta
			// still means the request cannot be replayed safely.  Keep the normal
			// protocol error and record why failover was intentionally skipped.
			s.recordOpenAIStreamUpstreamError(c, account, passthrough, strings.TrimSpace(resp.Header.Get("x-request-id")), "http_error", failurePayload, failedMessage)
			logger.LegacyPrintf("service.openai_gateway", "OpenAI non-streaming response.failed after semantic output; failover skipped: response already produced output")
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
		// gjson Array() returns empty slice for null, missing, or empty arrays.
		if len(gjson.GetBytes(finalResponse, "output").Array()) == 0 {
			if outputJSON, reconstructed := reconstructResponseOutputFromSSE(bodyText); reconstructed {
				if patched, err := sjson.SetRawBytes(finalResponse, "output", outputJSON); err == nil {
					finalResponse = patched
				}
			}
		}
		if compact {
			if status := gjson.GetBytes(finalResponse, "status").Str; status != "" && status != "completed" {
				return nil, fmt.Errorf("convert Grok compact response: response.%s", status)
			}
			converted, err := convertGrokResponseToOpenAICompact(finalResponse)
			if err != nil {
				return nil, fmt.Errorf("convert Grok compact response: %w", err)
			}
			finalResponse = converted
		} else {
			finalResponse = supplementCompactionItemFromSSE(c, finalResponse, bodyText)
		}
		gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, http.StatusOK, finalResponse, resp.Header.Get("x-request-id"))
		body = finalResponse
		if originalModel != mappedModel {
			body = s.replaceModelInResponseBody(body, mappedModel, originalModel)
		}
		// Correct tool calls in final response
		body = s.correctToolCallsInResponseBody(body)
		restoredBody, restoreErr := restoreGrokResponsesClientToolPayload(c, body)
		if restoreErr != nil {
			return nil, fmt.Errorf("restore Grok Responses client tool response: %w", restoreErr)
		}
		restoredBody, restoreErr = restoreOpenAIResponsesNamespacePayload(c, restoredBody)
		if restoreErr != nil {
			return nil, fmt.Errorf("restore OpenAI namespace response: %w", restoreErr)
		}
		restoredBody = restoreOpenAIResponsesInstructionsEchoInResponse(c, restoredBody)
		body = ensureOpenAIResponseObjectCreatedAt(restoredBody)
	} else {
		if compact {
			if strings.Contains(bodyText, "response.incomplete") {
				return nil, fmt.Errorf("convert Grok compact response: response.incomplete")
			}
			return nil, fmt.Errorf("convert Grok compact response: missing completed response")
		}
		usage = s.parseSSEUsageFromBody(bodyText)
		if originalModel != mappedModel {
			bodyText = s.replaceModelInSSEBody(bodyText, mappedModel, originalModel)
		}
		bodyText = restoreOpenAIResponsesInstructionsEchoInSSEBody(c, bodyText)
		body = []byte(bodyText)
	}

	responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	s.relayOpenAICodexTurnState(c, account, resp.Header)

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

	return &openaiNonStreamingResult{
		OpenAIUsage:      usage,
		usage:            usage,
		responseID:       extractOpenAIResponseIDFromJSONBytes(body),
		imageCount:       extractOpenAIImagesBillableCountFromSSEBody(bodyText),
		imageOutputSizes: CollectOpenAIImageOutputSizesFromSSEBody(bodyText),
		searchCount:      grokupstream.GrokSearchCountForAccount(account, grokupstream.CountGrokNativeSearchCallsFromSSEBody, bodyText),
	}, nil
}

func extractOpenAISSEFailureEvent(body string) ([]byte, bool) {
	var failurePayload []byte
	gatewayprotocol.ForEachOpenAISSEDataPayload(body, func(data []byte) {
		if failurePayload != nil {
			return
		}
		if payload, failed := extractOpenAIJSONFailureEnvelope(data); failed {
			failurePayload = append([]byte(nil), payload...)
		}
	})
	return failurePayload, failurePayload != nil
}

func extractOpenAIJSONFailureEnvelope(body []byte) ([]byte, bool) {
	body = bytes.TrimSpace(body)
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return nil, false
	}
	eventType := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "type").String()))
	if eventType == "response.failed" || eventType == "error" {
		return body, true
	}

	hasErrorObject := func(path string) bool {
		value := gjson.GetBytes(body, path)
		if !value.Exists() {
			return false
		}
		raw := strings.TrimSpace(value.Raw)
		return raw != "" && raw != "null" && raw != "{}"
	}
	rootStatus := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "status").String()))
	responseStatus := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "response.status").String()))
	if (rootStatus == "failed" && hasErrorObject("error")) ||
		(responseStatus == "failed" && hasErrorObject("response.error")) {
		return body, true
	}
	if hasErrorObject("response.error") {
		return body, true
	}
	// A bare HTTP-200 {"error": {...}} envelope is also a semantic failure.
	// Successful Responses objects may carry error:null, which is excluded by
	// hasErrorObject above.
	if hasErrorObject("error") &&
		strings.TrimSpace(gjson.GetBytes(body, "object").String()) == "" &&
		rootStatus == "" {
		return body, true
	}
	return nil, false
}

func openAIJSONValueHasSemanticOutput(value gjson.Result) bool {
	if !value.Exists() {
		return false
	}
	switch value.Type {
	case gjson.String:
		return strings.TrimSpace(value.String()) != ""
	case gjson.Number, gjson.True:
		return true
	case gjson.JSON:
		if value.IsArray() {
			for _, item := range value.Array() {
				if openAIJSONValueHasSemanticOutput(item) {
					return true
				}
			}
			return false
		}
		itemType := strings.ToLower(strings.TrimSpace(value.Get("type").String()))
		if strings.Contains(itemType, "function_call") ||
			strings.Contains(itemType, "tool_call") ||
			strings.Contains(itemType, "computer_call") ||
			strings.Contains(itemType, "custom_tool") {
			return true
		}
		for _, path := range []string{
			"text", "delta", "arguments", "result", "encrypted_content", "output_text", "transcript",
			"content", "summary", "output",
		} {
			if openAIJSONValueHasSemanticOutput(value.Get(path)) {
				return true
			}
		}
	}
	return false
}

func openAIJSONFailureHasSemanticOutput(payload []byte) bool {
	for _, path := range []string{
		"response.output", "output",
		"response.output_text", "output_text",
		"response.reasoning", "reasoning",
	} {
		if openAIJSONValueHasSemanticOutput(gjson.GetBytes(payload, path)) {
			return true
		}
	}
	return false
}

func openAIResponseFailureHasSemanticOutput(body string, failurePayload []byte) bool {
	semanticOutput := false
	failureSeen := false
	gatewayprotocol.ForEachOpenAISSEDataPayload(body, func(data []byte) {
		if semanticOutput || failureSeen {
			return
		}
		if _, failed := extractOpenAIJSONFailureEnvelope(data); failed {
			failureSeen = true
			return
		}
		eventType := strings.TrimSpace(gjson.GetBytes(data, "type").String())
		if openAIStreamDataStartsClientOutput(string(data), eventType) {
			semanticOutput = true
		}
	})
	return semanticOutput || openAIJSONFailureHasSemanticOutput(failurePayload)
}

func ExtractCodexFinalResponse(body string) ([]byte, bool) {
	var finalResponse []byte
	gatewayprotocol.ForEachOpenAISSEDataPayload(body, func(data []byte) {
		if finalResponse != nil {
			return
		}
		if normalized, changed := normalizeCompletedImageGenerationStatus(data); changed {
			data = normalized
		}
		eventType := gjson.GetBytes(data, "type").String()
		if eventType == "response.done" || eventType == "response.completed" {
			if response := gjson.GetBytes(data, "response"); response.Exists() && response.Type == gjson.JSON && response.Raw != "" {
				finalResponse = []byte(response.Raw)
			}
		}
	})
	if finalResponse != nil {
		return finalResponse, true
	}
	return nil, false
}

// extractOpenAINonStreamingFinalResponse handles all successful terminal
// statuses in one pass over the bounded SSE body. Keep extractCodexFinalResponse
// completion-only because compact/image callers depend on that contract.
func ExtractOpenAINonStreamingFinalResponse(body string) ([]byte, bool) {
	var completed, otherTerminal []byte
	gatewayprotocol.ForEachOpenAISSEDataPayload(body, func(data []byte) {
		if completed != nil {
			return
		}
		switch strings.TrimSpace(gjson.GetBytes(data, "type").String()) {
		case "response.completed", "response.done":
			if normalized, changed := normalizeCompletedImageGenerationStatus(data); changed {
				data = normalized
			}
			if response := gjson.GetBytes(data, "response"); response.IsObject() {
				completed = []byte(response.Raw)
			}
		case "response.incomplete", "response.cancelled", "response.canceled":
			if otherTerminal == nil {
				if response := gjson.GetBytes(data, "response"); response.IsObject() {
					otherTerminal = []byte(response.Raw)
				}
			}
		}
	})
	if completed != nil {
		return completed, true
	}
	return otherTerminal, otherTerminal != nil
}

func (s *OpenAIGatewayService) parseSSEUsageFromBody(body string) *domain.OpenAIUsage {
	usage := &domain.OpenAIUsage{}
	gatewayprotocol.ForEachOpenAISSEDataPayload(body, func(data []byte) {
		s.ParseSSEUsageBytes(data, usage)
	})
	return usage
}

func (s *OpenAIGatewayService) replaceModelInSSEBody(body, fromModel, toModel string) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if _, ok := gatewayprotocol.ExtractOpenAISSEDataLine(line); !ok {
			continue
		}
		lines[i] = s.replaceModelInSSELine(line, fromModel, toModel)
	}
	return strings.Join(lines, "\n")
}
