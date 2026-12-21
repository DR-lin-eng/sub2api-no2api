package gemini

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Never retain the terminal frame. An 8K snapshot can contain several base64 layers.
type interactionState struct {
	counters                             gatewayprotocol.GeminiUsageCounters
	usage                                domain.ClaudeUsage
	tracker                              interactionStreamImageTracker
	id                                   string
	sawData, finished, failed, hasOutput bool
	failure                              geminiResponseSignal
}

func (st *interactionState) observe(c *gin.Context, data []byte) {
	if !gjson.ValidBytes(data) {
		return
	}
	root := gjson.Parse(gatewayprotocol.RequestJSONReadOnlyString(data))
	if !root.IsObject() {
		return
	}
	nonempty := false
	root.ForEach(func(_, _ gjson.Result) bool { nonempty = true; return false })
	if !nonempty {
		return
	}
	st.sawData = true
	obj := root.Get("interaction")
	if !obj.IsObject() {
		obj = root
	}
	if u := st.counters.ObserveResponse(obj); u != nil {
		st.usage = *u
	} else if root.Get("interaction").IsObject() {
		if u := st.counters.ObserveResponse(root); u != nil {
			st.usage = *u
		}
	}
	if model := strings.TrimSpace(obj.Get("model").Str); model != "" {
		gatewayprotocol.UpstreamResponseModelObserverFromContext(c).Observe(strings.Clone(model), false)
	}
	if obj.Get("id").Type == gjson.String && (root.Get("interaction").IsObject() || !root.Get("event_type").Exists() || root.Get("object").Str == "interaction") {
		if id := strings.TrimSpace(obj.Get("id").Str); id != "" && len(id) <= 4096 {
			st.id = strings.Clone(id)
		}
	}
	if sig, ok := detectGeminiInteractionFailureSignal(root, obj, data); ok {
		st.failed, st.finished = true, true
		if sig.Kind > st.failure.Kind {
			st.failure = sig
			st.failure.Message = strings.Clone(sig.Message)
			st.failure.Reason = strings.Clone(sig.Reason)
		}
	}
	if strings.EqualFold(obj.Get("status").Str, "completed") || strings.EqualFold(root.Get("event_type").Str, "interaction.completed") || strings.EqualFold(root.Get("event_type").Str, "interaction.complete") {
		st.finished = true
	}
	if st.tracker.Observe(root) > 0 {
		recordObservedGeminiImageCount(c, st.tracker.count())
	}
	if obj.Get("outputs.0").Exists() || root.Get("delta.type").Str == "text" {
		st.hasOutput = true
	}
	if steps := obj.Get("steps"); steps.IsArray() {
		steps.ForEach(func(_, step gjson.Result) bool {
			if !strings.EqualFold(step.Get("type").Str, "thought") && (step.Get("outputs.0").Exists() || step.Get("content.0").Exists()) {
				st.hasOutput = true
			}
			return !st.hasOutput
		})
	}
}

func (s *GeminiMessagesCompatService) readInteraction(c *gin.Context, resp *http.Response, account *domain.Account, requestID, model, mapped string, stream bool, body []byte, start time.Time, id *string) (*domain.ForwardResult, error) {
	var st interactionState
	var first *int
	disconnected := false
	if s.responseHeaderFilter != nil {
		responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	}
	sse := stream && strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream")
	if !sse {
		data, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, gatewayprotocol.OpenAITooLargeError)
		if err != nil {
			return nil, err
		}
		st.observe(c, data)

		c.Data(resp.StatusCode, "application/json", data)
	} else {
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Header("Cache-Control", "no-cache")
		c.Header("X-Accel-Buffering", "no")
		c.Status(resp.StatusCode)
		reader := newBoundedSSELineReader(resp.Body, s.cfg)
		for {
			line, err := reader.ReadLineString()
			if err != nil && !errors.Is(err, io.EOF) {
				disconnected = geminiStreamClientGone(c)
				st.failed = true
				if !disconnected {
					st.failure = geminiResponseSignal{Kind: geminiSignalError, Status: 502, Reason: "STREAM_READ_ERROR", Message: "Gemini stream read error"}
				}
				if !st.sawData && !c.Writer.Written() {
					return nil, s.writeGoogleError(c, http.StatusBadGateway, "Failed to read upstream stream")
				}
				break
			}
			if line != "" {
				if payload, ok := strings.CutPrefix(line, "data:"); ok {
					payload = strings.TrimSpace(payload)
					if payload != "" && payload != "[DONE]" {
						st.observe(c, []byte(payload))
						if first == nil {
							ms := int(time.Since(start).Milliseconds())
							first = &ms
						}
					}
				}
				if _, err := io.WriteString(c.Writer, line); err != nil {
					disconnected = true
					break
				}
				if line == "\n" || line == "\r\n" {
					c.Writer.Flush()
				}
			}
			if err != nil {
				break
			}
		}
	}
	if !disconnected {
		if st.failure.Kind != geminiSignalNone {
			s.markGeminiResponseSignal(c, account, st.failure, sse, requestID)
		} else if !st.sawData {
			st.failed = true
			s.markGeminiEmptyResponse(c, account, sse, requestID)
		}
	}
	count := observedGeminiImageOutputs(c)
	if !st.failed && !disconnected && (!sse || st.finished) {
		*id = st.id
		if count == 0 && (!st.hasOutput || st.usage.ImageOutputTokens > 0) {
			count = resolveGeminiImageCount(c, model, mapped)
		}
	}
	size := gatewayprotocol.ExtractGeminiImageInputSize(body)
	return &domain.ForwardResult{
		RequestID: requestID, ResponseHeaders: resp.Header, Usage: st.usage, Model: model, UpstreamModel: mapped,
		UpstreamResponseModel: gatewayprotocol.ObservedUpstreamResponseModel(c), UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),
		Stream: stream, ReasoningEffort: extractGeminiReasoningEffortFromBody(body), Duration: time.Since(start), FirstTokenMs: first, ClientDisconnect: disconnected,
		ImageEndpoint: count > 0, ImageCount: count, ImageSize: domain.NormalizeImageBillingTierOrDefault(size), ImageInputSize: size,
		GeminiImageOutputObserved: observedGeminiImageOutputs(c) > 0, UpstreamPriceMultiplier: gatewayprotocol.VertexUpstreamPriceMultiplier(s.cfg, account, mapped, ""),
	}, nil
}
func recordObservedGeminiImageCount(c *gin.Context, count int) {
	counter := geminiImageOutputCounterFromContext(c)
	if counter == nil {
		return
	}
	if count > counter.count {
		counter.count = count
	}
}

func detectGeminiInteractionFailureSignal(root, interaction gjson.Result, payload []byte) (geminiResponseSignal, bool) {
	eventType := strings.ToLower(strings.TrimSpace(root.Get("event_type").Str))
	status := strings.ToLower(strings.TrimSpace(interaction.Get("status").String()))

	errObj := root.Get("error")
	if !errObj.IsObject() {
		errObj = interaction.Get("error")
	}

	isFailureEvent := errObj.IsObject() ||
		eventType == "error" ||
		eventType == "interaction.failed" ||
		status == "failed" ||
		status == "cancelled" ||
		status == "canceled"
	if !isFailureEvent {
		if root.Get("candidates").Exists() || root.Get("promptFeedback").Exists() {
			return detectGeminiResponseSignal(payload)
		}
		return geminiResponseSignal{}, false
	}

	rawCode := ""
	httpStatus := 0
	message := ""
	if errObj.IsObject() {
		if codeField := errObj.Get("code"); codeField.Type == gjson.Number {
			if n := int(codeField.Int()); n >= 400 && n <= 599 {
				httpStatus = n
			}
		} else if codeField.Type == gjson.String {
			rawCode = strings.TrimSpace(codeField.String())
		}
		if rawStatus := strings.TrimSpace(errObj.Get("status").String()); rawStatus != "" {
			if rawCode == "" {
				rawCode = rawStatus
			}
			if httpStatus == 0 {
				httpStatus = geminiGoogleStatusToHTTPStatus(strings.ToUpper(rawStatus))
			}
		}
		message = strings.TrimSpace(errObj.Get("message").String())
	}
	if message == "" {
		for _, path := range []string{"status_details.message", "failure_reason", "message"} {
			if m := strings.TrimSpace(interaction.Get(path).String()); m != "" {
				message = m
				break
			}
		}
	}
	if message == "" {
		if status == "cancelled" || status == "canceled" {
			message = "Gemini interaction was cancelled"
		} else {
			message = "Gemini interaction failed"
		}
	}
	upperCode := strings.ToUpper(strings.TrimSpace(rawCode))
	switch upperCode {
	case "INVALID_REQUEST", "INVALID_REQUEST_ERROR", "INVALID_ARGUMENT", "FAILED_PRECONDITION", "OUT_OF_RANGE",
		"SAFETY", "IMAGE_SAFETY", "PROHIBITED_CONTENT", "IMAGE_PROHIBITED_CONTENT", "CONTENT_FILTER", "BLOCKLIST", "RECITATION":
		reason := upperCode
		return geminiResponseSignal{
			Kind:    geminiSignalContentFilter,
			Reason:  reason,
			Message: message,
			Status:  http.StatusBadRequest,
		}, true
	}
	if status == "cancelled" || status == "canceled" {
		return geminiResponseSignal{
			Kind:    geminiSignalContentFilter,
			Reason:  "CANCELLED",
			Message: message,
			Status:  http.StatusBadRequest,
		}, true
	}
	if httpStatus == 0 {
		switch upperCode {
		case "RESOURCE_EXHAUSTED", "RATE_LIMIT_EXCEEDED", "RATE_LIMIT":
			httpStatus = http.StatusTooManyRequests
		case "UNAUTHENTICATED":
			httpStatus = http.StatusUnauthorized
		case "PERMISSION_DENIED":
			httpStatus = http.StatusForbidden
		case "NOT_FOUND":
			httpStatus = http.StatusNotFound
		case "UNAVAILABLE", "OVERLOADED":
			httpStatus = http.StatusServiceUnavailable
		case "DEADLINE_EXCEEDED":
			httpStatus = http.StatusGatewayTimeout
		default:
			httpStatus = http.StatusBadGateway
		}
	}
	reason := upperCode
	if reason == "" {
		reason = "INTERACTION_FAILED"
	}
	return geminiResponseSignal{
		Kind:    geminiSignalError,
		Reason:  reason,
		Message: message,
		Status:  httpStatus,
		Detail:  ops.TruncateString(message, 2048),
	}, true
}
