package gateway

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unsafe"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func resolveOpenAIVideoStreamIdleTimeout(cfg *config.Config) time.Duration {
	if cfg == nil {
		return openaivideo.DefaultIdleReadTimeout
	}
	if cfg.Gateway.StreamDataIntervalTimeout <= 0 {
		return 0
	}
	return time.Duration(cfg.Gateway.StreamDataIntervalTimeout) * time.Second
}

func resolveOpenAIVideoDrainTimeout(cfg *config.Config) time.Duration {
	idle := resolveOpenAIVideoStreamIdleTimeout(cfg)
	if idle > 0 && idle < 180*time.Second {
		return idle
	}
	return 180 * time.Second
}

func resolveOpenAIVideoTurnResponseReadLimit(cfg *config.Config) int64 {
	limit := gatewayprotocol.ResolveUpstreamResponseReadLimit(cfg)
	if limit <= 0 || limit > maxOpenAIVideoTurnResponseBytes {
		return maxOpenAIVideoTurnResponseBytes
	}
	return limit
}

func isOpenAIVideoTerminalSSEEvent(eventType string) bool {
	switch eventType {
	case "response.completed", "response.done", "response.failed", "response.incomplete", "response.cancelled", "response.canceled", "error":
		return true
	default:
		return false
	}
}

func readOpenAIVideoTurnResponseBody(reader io.Reader, isSSEHeader bool, maxBytes int64, lease *openaivideo.WorkingLease) ([]byte, error) {
	if reader == nil {
		return nil, errors.New("response body is nil")
	}
	if maxBytes <= 0 || maxBytes > maxOpenAIVideoTurnResponseBytes {
		maxBytes = maxOpenAIVideoTurnResponseBytes
	}

	initialCap := int(min(int64(videoTurnInitialBufferBytes), maxBytes))
	if lease != nil {
		if err := lease.SetInferResponseBytes(int64(initialCap)); err != nil {
			return nil, err
		}
	}

	var (
		raw              = make([]byte, 0, initialCap)
		chunk            = make([]byte, 16*1024)
		scanOffset       int
		searchOffset     int
		currentEvent     string
		currentDataSpans [][2]int
		sawSSE           = isSSEHeader
		sawTerminal      bool
	)

	inspectTerminalPayload := func(payload []byte, evType string) {
		trimmed := bytes.TrimSpace(payload)
		if bytes.Equal(trimmed, []byte("[DONE]")) {
			sawTerminal = true
			return
		}
		if evType == "" && len(trimmed) > 0 {
			evType = strings.TrimSpace(gjson.GetBytes(trimmed, "type").String())
		}
		if isOpenAIVideoTerminalSSEEvent(evType) {
			sawTerminal = true
		}
	}

	processLine := func(lineStart, lineEnd int) error {
		for lineEnd > lineStart && raw[lineEnd-1] == '\r' {
			lineEnd--
		}
		line := raw[lineStart:lineEnd]
		if len(line) == 0 {
			if !sawSSE || (currentEvent == "" && len(currentDataSpans) == 0) {
				currentEvent = ""
				currentDataSpans = currentDataSpans[:0]
				return nil
			}
			evType := currentEvent
			spans := currentDataSpans
			currentEvent = ""
			currentDataSpans = currentDataSpans[:0]
			switch len(spans) {
			case 0:
				if isOpenAIVideoTerminalSSEEvent(evType) {
					sawTerminal = true
				}
			case 1:
				inspectTerminalPayload(raw[spans[0][0]:spans[0][1]], evType)
			default:
				joinLen := len(spans) - 1
				for _, sp := range spans {
					joinLen += sp[1] - sp[0]
				}
				if lease != nil && joinLen > 0 {
					if err := lease.SetInferResponseBytes(int64(cap(raw) + joinLen)); err != nil {
						return err
					}
				}
				joined := make([]byte, 0, joinLen)
				for i, sp := range spans {
					if i > 0 {
						joined = append(joined, '\n')
					}
					joined = append(joined, raw[sp[0]:sp[1]]...)
				}
				inspectTerminalPayload(joined, evType)
				if lease != nil && joinLen > 0 {
					_ = lease.SetInferResponseBytes(int64(cap(raw)))
				}
			}
			return nil
		}
		if line[0] == ':' {
			return nil
		}
		if after, ok := bytes.CutPrefix(line, []byte("event:")); ok {
			sawSSE = true
			currentEvent = strings.TrimSpace(string(after))
			return nil
		}
		if _, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			sawSSE = true
			dataStart := lineStart + len("data:")
			if dataStart < lineEnd && raw[dataStart] == ' ' {
				dataStart++
			}
			currentDataSpans = append(currentDataSpans, [2]int{dataStart, lineEnd})
		}
		return nil
	}

	for {
		n, readErr := reader.Read(chunk)
		if n > 0 {
			prevLen := len(raw)
			need := prevLen + n
			if int64(need) > maxBytes {
				return raw, fmt.Errorf("%w: limit=%d", gatewayprotocol.ErrUpstreamResponseBodyTooLarge, maxBytes)
			}
			if need > cap(raw) {
				nextCap := max(cap(raw)*2, videoTurnInitialBufferBytes)
				if nextCap < need {
					nextCap = need
				}
				if int64(nextCap) > maxBytes {
					nextCap = int(maxBytes)
				}
				if lease != nil {
					// domain.Account for both the old slice and the new slice briefly overlapping during copy.
					if err := lease.SetInferResponseBytes(int64(cap(raw) + nextCap)); err != nil {
						return raw, err
					}
				}
				grown := make([]byte, len(raw), nextCap)
				copy(grown, raw)
				raw = grown
				if lease != nil {
					_ = lease.SetInferResponseBytes(int64(nextCap))
				}
			}
			raw = append(raw, chunk[:n]...)
			if searchOffset < scanOffset {
				searchOffset = scanOffset
			}
			if searchOffset < prevLen {
				searchOffset = prevLen
			}
			for {
				nl := bytes.IndexByte(raw[searchOffset:], '\n')
				if nl < 0 {
					searchOffset = len(raw)
					break
				}
				lineEnd := searchOffset + nl
				lineStart := scanOffset
				scanOffset = lineEnd + 1
				searchOffset = scanOffset
				if err := processLine(lineStart, lineEnd); err != nil {
					return raw, err
				}
			}
			if sawTerminal {
				return raw, nil
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return raw, nil
			}
			return raw, readErr
		}
	}
}

func (s *OpenAIGatewayService) extractPartialOpenAIVideoTurnUsage(c *gin.Context, rawBody []byte, observeWhenUnbilled bool) (domain.OpenAIUsage, string, bool) {
	if len(rawBody) == 0 {
		return domain.OpenAIUsage{}, "", false
	}
	var observedTier string
	if bodyHasSSEFraming(rawBody) {
		bodyText := unsafe.String(unsafe.SliceData(rawBody), len(rawBody))

		_, usage, ok, observedTier, _, _ := s.extractAuthoritativeOpenAIVideoSSEUsage(bodyText)
		billable := ok && openAIUsageHasBillableTokens(usage)
		if billable || observeWhenUnbilled {
			if observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c); observer != nil {
				ObserveOpenAISSEBody(observer, bodyText)
			}
		}
		if billable {
			return usage, observedTier, true
		}
		return domain.OpenAIUsage{}, observedTier, false
	}
	if usage, ok := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(rawBody); ok && openAIUsageHasBillableTokens(usage) {
		evType := strings.TrimSpace(gjson.GetBytes(rawBody, "type").String())
		observedTier = gjson.GetBytes(rawBody, "service_tier").String()
		if observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c); observer != nil {
			observer.ObserveOpenAI(rawBody, evType)
		}
		return usage, observedTier, true
	}
	if observeWhenUnbilled && gjson.ValidBytes(rawBody) {
		evType := strings.TrimSpace(gjson.GetBytes(rawBody, "type").String())
		if observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c); observer != nil {
			observer.ObserveOpenAI(rawBody, evType)
		}
	}
	return domain.OpenAIUsage{}, "", false
}

func (s *OpenAIGatewayService) extractAuthoritativeOpenAIVideoSSEUsage(bodyText string) ([]byte, domain.OpenAIUsage, bool, string, string, []byte) {
	var tier, terminal string
	var payload []byte
	var usage domain.OpenAIUsage
	var mergedRaw []byte
	forEachOpenAISSEFrame(bodyText, func(eventType string, data []byte) {

		if isOpenAIVideoTerminalSSEEvent(eventType) && terminal == "" {
			terminal, payload = eventType, data
		}
		if v := gjson.GetBytes(data, "response.service_tier").Str; v != "" {
			tier = v
		} else if v := gjson.GetBytes(data, "service_tier").Str; v != "" {
			tier = v
		}
		rawObj, hasObj := extractRawOpenAIUsageJSONObject(data)
		if !hasObj {
			return
		}
		if openAIStreamEventTypeIsTerminal(effectiveOpenAISSEEventType(data, eventType)) {
			if parsed, ok := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(data); ok && openAIUsageHasBillableTokens(parsed) {
				mergedRaw = append(mergedRaw[:0], rawObj...)
				return
			}
			if len(mergedRaw) == 0 {
				mergedRaw = append(mergedRaw[:0], rawObj...)
			}
			return
		}
		mergedRaw = mergeRawOpenAIUsageJSONNonZero(mergedRaw, rawObj, 0)
	})
	usage, _ = gatewayprotocol.OpenAIUsageFromGJSON(gjson.ParseBytes(mergedRaw))
	if !openAIUsageHasBillableTokens(usage) {
		return nil, domain.OpenAIUsage{}, false, tier, terminal, payload
	}
	return mergedRaw, usage, true, tier, terminal, payload
}

func extractRawOpenAIUsageJSONObject(data []byte) ([]byte, bool) {
	if len(data) == 0 || !bytes.Contains(data, []byte(`"usage"`)) || !gjson.ValidBytes(data) {
		return nil, false
	}
	for _, path := range []string{"usage", "response.usage", "data.usage", "data.response.usage"} {
		res := gjson.GetBytes(data, path)
		if res.IsObject() {
			return []byte(res.Raw), true
		}
	}
	return nil, false
}

func mergeRawOpenAIUsageJSONNonZero(dst []byte, srcObj []byte, depth int) []byte {
	if len(dst) == 0 {
		return append([]byte(nil), srcObj...)
	}
	if depth >= 8 {
		return dst
	}
	parsed := gjson.ParseBytes(srcObj)
	if !parsed.IsObject() {
		return dst
	}
	out := dst
	parsed.ForEach(func(key, val gjson.Result) bool {
		name := strings.TrimSpace(key.String())
		if name == "" || strings.ContainsAny(name, ".\\") {
			return true
		}
		switch {
		case val.Type == gjson.Number && val.Float() > 0:
			if patched, err := sjson.SetRawBytes(out, name, []byte(val.Raw)); err == nil {
				out = patched
			}
		case val.IsObject():
			existing := gjson.GetBytes(out, name)
			var sub []byte
			if existing.IsObject() {
				sub = mergeRawOpenAIUsageJSONNonZero([]byte(existing.Raw), []byte(val.Raw), depth+1)
			} else {
				sub = []byte(val.Raw)
			}
			if patched, err := sjson.SetRawBytes(out, name, sub); err == nil {
				out = patched
			}
		}
		return true
	})
	return out
}

func (s *OpenAIGatewayService) extractOpenAIVideoTurnResponseJSON(
	c *gin.Context,
	resp *http.Response,
	account *domain.Account,
	rawBody []byte,
	mappedModel string,
	priorUsage *domain.OpenAIUsage,
	observeWhenUnbilled bool,
) ([]byte, domain.OpenAIUsage, bool, string, error) {
	var observedTier string
	looksSSE := bodyHasSSEFraming(rawBody)
	if isEventStreamResponse(resp.Header) || looksSSE {
		if !looksSSE {
			if usage, usageOK := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(rawBody); usageOK {
				evType := strings.TrimSpace(gjson.GetBytes(rawBody, "type").String())
				observedTier = gjson.GetBytes(rawBody, "service_tier").String()
				corrected := s.correctToolCallsInResponseBody(rawBody)
				if openAIUsageHasBillableTokens(usage) || openAIVideoTurnPayloadIsUsable(corrected) || observeWhenUnbilled {
					if observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c); observer != nil {
						observer.ObserveOpenAI(rawBody, evType)
					}
				}
				return corrected, usage, true, observedTier, nil
			}
		}
		bodyText := unsafe.String(unsafe.SliceData(rawBody), len(rawBody))

		rawSSEUsageJSON, sseUsage, hasSSEUsage, observedTier, terminalType, terminalPayload := s.extractAuthoritativeOpenAIVideoSSEUsage(bodyText)
		commitSSEObservation := func(hasBillable bool) {
			if hasBillable || observeWhenUnbilled {
				if observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c); observer != nil {
					ObserveOpenAISSEBody(observer, bodyText)
				}
			}
		}
		terminalOK := terminalType != ""
		if terminalOK && (terminalType == "response.failed" || terminalType == "error") {
			failedUsage, hasFailedUsage := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(terminalPayload)
			if (!hasFailedUsage || !openAIUsageHasBillableTokens(failedUsage)) && hasSSEUsage {
				failedUsage = sseUsage
				hasFailedUsage = true
			}
			commitSSEObservation(hasFailedUsage && openAIUsageHasBillableTokens(failedUsage))
			if hit, code, cyberMsg := detectOpenAICyberPolicy(terminalPayload); hit {
				inTok := failedUsage.InputTokens
				outTok := failedUsage.OutputTokens
				if priorUsage != nil {
					inTok += priorUsage.InputTokens
					outTok += priorUsage.OutputTokens
				}
				MarkOpsCyberPolicy(c, CyberPolicyMark{
					Code:           code,
					Message:        cyberMsg,
					Body:           ops.TruncateString(string(terminalPayload), 4096),
					UpstreamStatus: resp.StatusCode,
					UpstreamInTok:  inTok,
					UpstreamOutTok: outTok,
				})
				ops.SetOpsUpstreamError(c, http.StatusBadRequest, cyberMsg, ops.TruncateString(string(terminalPayload), 2048))
				if c != nil && (c.Request == nil || c.Request.Context().Err() == nil) && c.Writer != nil && !c.Writer.Written() {
					responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
					c.Writer.Header().Set("Content-Type", "application/json")
					msg := cyberMsg
					if msg == "" {
						msg = "Request blocked by content policy"
					}
					ops.MarkResponseCommitted(c)
					c.JSON(http.StatusBadRequest, gin.H{
						"error": gin.H{
							"type":    "invalid_request_error",
							"code":    code,
							"message": msg,
						},
					})
				}
				return nil, failedUsage, hasFailedUsage, observedTier, openaivideo.NewPostUploadStatusError(http.StatusBadRequest)
			}
			s.applyCompatStreamTerminalAccountError(c, account, terminalPayload, mappedModel)
			s.applyOpenAICapacityModelCooldownForRequest(c, account, terminalPayload, mappedModel)
			return nil, failedUsage, hasFailedUsage, observedTier, openaivideo.NewPostUploadStatusError(http.StatusBadGateway)
		}
		finalResponse, ok := ExtractOpenAINonStreamingFinalResponse(bodyText)
		if !ok && terminalOK {
			if raw := gjson.GetBytes(terminalPayload, "response"); raw.IsObject() {
				finalResponse, ok = []byte(raw.Raw), true
			}
		}
		if !ok {
			commitSSEObservation(hasSSEUsage && openAIUsageHasBillableTokens(sseUsage))
			return nil, sseUsage, hasSSEUsage, observedTier, openaivideo.NewPostUploadStatusError(http.StatusBadGateway)
		}
		termUsage, hasTermUsage := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(finalResponse)
		if (!hasTermUsage || !openAIUsageHasBillableTokens(termUsage)) && hasSSEUsage {
			if len(rawSSEUsageJSON) > 0 {
				if patched, err := sjson.SetRawBytes(finalResponse, "usage", rawSSEUsageJSON); err == nil {
					finalResponse = patched
				}
			}
		}
		if len(gjson.GetBytes(finalResponse, "output").Array()) == 0 {
			if outputJSON, reconstructed := reconstructResponseOutputFromSSE(bodyText); reconstructed {
				if patched, err := sjson.SetRawBytes(finalResponse, "output", outputJSON); err == nil {
					finalResponse = patched
				}
			}
		}
		corrected := s.correctToolCallsInResponseBody(finalResponse)
		turnUsage, hasTurnUsage := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(corrected)
		if (!hasTurnUsage || !openAIUsageHasBillableTokens(turnUsage)) && hasSSEUsage {
			turnUsage = sseUsage
			hasTurnUsage = true
		}
		commitSSEObservation((hasTurnUsage && openAIUsageHasBillableTokens(turnUsage)) || openAIVideoTurnPayloadIsUsable(corrected))
		return corrected, turnUsage, hasTurnUsage, observedTier, nil
	}

	if !gjson.ValidBytes(rawBody) {
		return nil, domain.OpenAIUsage{}, false, "", openaivideo.NewPostUploadStatusError(http.StatusBadGateway)
	}
	evType := strings.TrimSpace(gjson.GetBytes(rawBody, "type").String())
	observedTier = gjson.GetBytes(rawBody, "service_tier").String()
	corrected := s.correctToolCallsInResponseBody(rawBody)
	turnUsage, hasTurnUsage := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(corrected)
	if (hasTurnUsage && openAIUsageHasBillableTokens(turnUsage)) || openAIVideoTurnPayloadIsUsable(corrected) || observeWhenUnbilled {
		if observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c); observer != nil {
			observer.ObserveOpenAI(rawBody, evType)
		}
	}
	return corrected, turnUsage, hasTurnUsage, observedTier, nil
}

func openAIVideoTurnPayloadIsUsable(payload []byte) bool {
	if len(payload) == 0 || gjson.GetBytes(payload, "error").IsObject() {
		return false
	}
	status := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "status").String()))
	switch status {
	case "failed", "cancelled", "canceled":
		return false
	case "incomplete":
		return len(gjson.GetBytes(payload, "output").Array()) > 0 || gjson.GetBytes(payload, "incomplete_details").IsObject()
	default:
		return openAIResponsesOutputHasVisibleProduct(gjson.GetBytes(payload, "output"))
	}
}

func (s *OpenAIGatewayService) writeOpenAIVideoLocalError(
	c *gin.Context,
	status int,
	errType string,
	message string,
	cause error,
) error {
	if c != nil && c.Writer != nil && !c.Writer.Written() {
		ops.MarkResponseCommitted(c)
		c.JSON(status, gin.H{
			"error": gin.H{
				"type":    errType,
				"message": message,
			},
		})
	}
	if cause != nil {
		return cause
	}
	return errors.New(message)
}

func (s *OpenAIGatewayService) writeOpenAIVideoPostUploadFailure(c *gin.Context, err error) error {
	if errors.Is(err, openaivideo.ErrVideoToolUnsupported) {
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalModelConfiguration)
		ops.SetOpsUpstreamError(c, http.StatusUnprocessableEntity, OpenAIVideoReadToolUnsupportedMessage, "")
		return s.writeOpenAIVideoLocalError(c, http.StatusUnprocessableEntity, "invalid_request_error", OpenAIVideoReadToolUnsupportedMessage, err)
	}
	if modErr, ok := errors.AsType[openaivideo.ModerationError](err); ok {
		return s.writeOpenAIVideoLocalError(c, modErr.StatusCode(), "content_policy_violation", modErr.Error(), modErr)
	}
	if memErr, ok := errors.AsType[openaivideo.MemoryLimitError](err); ok {
		return s.writeOpenAIVideoLocalError(c, memErr.StatusCode(), "server_error", memErr.Error(), memErr)
	}
	if turnErr, ok := errors.AsType[openaivideo.TurnError](err); ok {
		return s.writeOpenAIVideoLocalError(c, turnErr.StatusCode(), "invalid_request_error", turnErr.Error(), turnErr)
	}
	if statusErr, ok := errors.AsType[openaivideo.UpstreamStatusError](err); ok {
		ops.SetOpsUpstreamError(c, statusErr.StatusCode(), statusErr.Error(), "")
		switch statusErr.StatusCode() {
		case http.StatusBadRequest:
			return s.writeOpenAIVideoLocalError(c, http.StatusBadRequest, "invalid_request_error", "Video upstream rejected the request", statusErr)
		case http.StatusTooManyRequests:
			return s.writeOpenAIVideoLocalError(c, http.StatusTooManyRequests, "rate_limit_error", "Upstream rate limit exceeded, please retry later", statusErr)
		case http.StatusUnprocessableEntity:
			return s.writeOpenAIVideoLocalError(c, http.StatusUnprocessableEntity, "invalid_request_error", statusErr.Error(), statusErr)
		default:
			return s.writeOpenAIVideoLocalError(c, http.StatusBadGateway, "upstream_error", "Video upstream request failed", statusErr)
		}
	}
	return s.writeOpenAIVideoLocalError(c, http.StatusBadGateway, "upstream_error", "Video upstream request failed", err)
}

func openAIUsageHasBillableTokens(u domain.OpenAIUsage) bool {
	return u.InputTokens > 0 ||
		u.OutputTokens > 0 ||
		u.CacheReadInputTokens > 0 ||
		u.CacheCreationInputTokens > 0 ||
		u.ImageInputTokens > 0 ||
		u.ImageOutputTokens > 0
}

func accumulateOpenAIUsage(dst *domain.OpenAIUsage, add domain.OpenAIUsage) {
	if dst == nil {
		return
	}
	if add.ReasoningTokens != nil {
		if dst.ReasoningTokens == nil {
			dst.ReasoningTokens = new(int)
		}
		*dst.ReasoningTokens += *add.ReasoningTokens
	}
	dst.InputTokens += add.InputTokens
	dst.ImageInputTokens += add.ImageInputTokens
	dst.ImageCacheReadTokens += add.ImageCacheReadTokens
	dst.OutputTokens += add.OutputTokens
	dst.CacheCreationInputTokens += add.CacheCreationInputTokens
	dst.CacheCreation5mTokens += add.CacheCreation5mTokens
	dst.CacheCreation1hTokens += add.CacheCreation1hTokens
	dst.CacheCreation30mInputTokens += add.CacheCreation30mInputTokens
	dst.CacheCreation12hInputTokens += add.CacheCreation12hInputTokens
	dst.CacheReadInputTokens += add.CacheReadInputTokens
	dst.ImageOutputTokens += add.ImageOutputTokens
	if add.CacheCreationInputTokensPresent {
		dst.CacheCreationInputTokensPresent = true
	}
}
func forEachOpenAISSEFrame(body string, fn func(string, []byte)) {
	if fn == nil || strings.TrimSpace(body) == "" {
		return
	}
	var parser openAICompatSSEFrameParser
	emit := func(frame openAICompatSSEFrame, ok bool) {
		if !ok {
			return
		}
		emitData := func(value string) {
			value = strings.TrimSpace(value)
			if value == "" || value == "[DONE]" {
				return
			}
			data := []byte(value)
			fn(effectiveOpenAISSEEventType(data, frame.EventType), data)
		}
		if gjson.Valid(frame.Data) {
			emitData(frame.Data)
			return
		}
		for _, value := range strings.Split(frame.Data, "\n") {
			emitData(value)
		}
	}
	for line := range strings.SplitSeq(body, "\n") {
		emit(parser.AddLine(strings.TrimRight(line, "\r")))
	}
	emit(parser.Finish())
}
func effectiveOpenAISSEEventType(payload []byte, eventType string) string {
	if payloadType := strings.TrimSpace(gjson.GetBytes(payload, "type").String()); payloadType != "" {
		return payloadType
	}
	return strings.TrimSpace(eventType)
}
