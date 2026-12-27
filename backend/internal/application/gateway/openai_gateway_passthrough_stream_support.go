package gateway

import (
	"context"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

type openaiStreamingResultPassthrough struct {
	usage            *domain.OpenAIUsage
	firstTokenMs     *int
	responseID       string
	imageCount       int
	imageOutputSizes []string
}

type openaiNonStreamingResultPassthrough struct {
	*domain.OpenAIUsage
	usage            *domain.OpenAIUsage
	responseID       string
	imageCount       int
	imageOutputSizes []string
}

const openAIStreamKeepaliveBytesKey = "openai_stream_keepalive_bytes"

const openAIStreamLastWriteKey = "openai_stream_last_write"

const openAIStreamControlOutputBytesKey = "openai_stream_control_output_bytes"

const openAIStreamSemanticOutputBytesKey = "openai_stream_semantic_output_bytes"

func addOpenAIStreamOutputBytes(c *gin.Context, key string, written int) {
	if c == nil || written <= 0 {
		return
	}
	current := 0
	if value, ok := c.Get(key); ok {
		current, _ = value.(int)
	}
	c.Set(key, current+written)
}

func recordOpenAIStreamControlOutput(c *gin.Context, written int) {
	addOpenAIStreamOutputBytes(c, openAIStreamControlOutputBytesKey, written)
}

func recordOpenAIStreamSemanticOutput(c *gin.Context, written int) {
	addOpenAIStreamOutputBytes(c, openAIStreamSemanticOutputBytesKey, written)
}

func openAIStreamControlOnlyOutputCommitted(c *gin.Context) bool {
	if c == nil {
		return false
	}
	controlBytes, _ := c.Get(openAIStreamControlOutputBytesKey)
	semanticBytes, _ := c.Get(openAIStreamSemanticOutputBytesKey)
	control, _ := controlBytes.(int)
	semantic, _ := semanticBytes.(int)
	return control > 0 && semantic == 0 && OpenAICompactKeepaliveAdjustedWrittenSize(c) < 0
}

func recordOpenAIStreamKeepaliveBytes(c *gin.Context, written int) {
	RecordOpenAIStreamKeepaliveBytes(c, written)
}

func RecordOpenAIStreamKeepaliveBytes(c *gin.Context, written int) {
	if c == nil || written <= 0 {
		return
	}
	current := 0
	if value, ok := c.Get(openAIStreamKeepaliveBytesKey); ok {
		current, _ = value.(int)
	}
	c.Set(openAIStreamKeepaliveBytesKey, current+written)
	c.Set(openAIStreamLastWriteKey, time.Now())
}

func openAIStreamKeepaliveDelay(c *gin.Context, interval time.Duration) time.Duration {
	delay := time.Until(openAIStreamLastWriteAt(c).Add(interval))
	if delay <= 0 {
		return time.Nanosecond
	}
	return delay
}

func openAIStreamLastWriteAt(c *gin.Context) time.Time {
	if c == nil {
		return time.Now()
	}
	if value, ok := c.Get(openAIStreamLastWriteKey); ok {
		if lastWrite, valid := value.(time.Time); valid {
			if acc := getOpenAICompactSSEKeepaliveAccounting(c); acc != nil {
				if beat := acc.lastBeat.Load(); beat > lastWrite.UnixNano() {
					return time.Unix(0, beat)
				}
			}
			return lastWrite
		}
	}
	now := time.Now()
	c.Set(openAIStreamLastWriteKey, now)
	return now
}

func openAIStreamClientOutputStarted(c *gin.Context, localStarted bool) bool {
	if localStarted {
		return true
	}
	if openAIStreamControlOnlyOutputCommitted(c) {
		// The first Codex rate-limit frame is deliberately flushed for
		// perceived latency, but it remains replay-safe and is not semantic
		// output for failover decisions.
		return false
	}
	if c == nil || c.Writer == nil {
		return false
	}
	// Compact keepalives commit HTTP 200 but are not semantic model output.
	return OpenAICompactKeepaliveAdjustedWrittenSize(c) >= 0
}

func openAIStreamEventIsPreambleTrimmed(eventType string) bool {
	switch eventType {
	case "response.created", "response.queued", "response.in_progress", "response.metadata", "codex.rate_limits", "codex.response.metadata", openAIStreamKeepaliveEventType:
		// Transport metadata is not model output, even when carried in data frames.
		return true
	default:
		return false
	}
}

func openAIStreamEventIsReplaySafeStructureTrimmed(eventType string) bool {
	switch eventType {
	case "response.output_item.added",
		"response.output_item.done",
		"response.content_part.added",
		"response.content_part.done",
		"response.reasoning_summary_part.added",
		"response.reasoning_summary_part.done":
		return true
	default:
		return false
	}
}

var (
	openAIStreamDeltaSemanticFields = []string{
		"delta", "text", "arguments", "summary", "content", "audio",
	}
	openAIStreamToolDoneSemanticFields  = []string{"arguments", "delta", "input"}
	openAIStreamStructureSemanticFields = []string{
		"delta", "text", "arguments", "summary", "content", "audio", "encrypted_content", "result",
		"item.arguments", "item.text", "item.content", "item.summary", "item.encrypted_content", "item.result",
	}
)

func openAIStreamJSONValueHasSemanticValue(value gjson.Result) bool {
	if !value.Exists() {
		return false
	}
	switch value.Type {
	case gjson.String:
		return strings.TrimSpace(value.String()) != ""
	case gjson.Number, gjson.True:
		return true
	case gjson.JSON:
		raw := strings.TrimSpace(value.Raw)
		return raw != "" && raw != "null" && raw != "[]" && raw != "{}"
	default:
		return false
	}
}

func openAIStreamDataHasSemanticField(data string, path string) bool {
	return openAIStreamJSONValueHasSemanticValue(gjson.Get(data, path))
}

func openAIStreamDataHasAnySemanticField(data string, paths []string) bool {
	if len(paths) == 0 {
		return false
	}
	if len(paths) == 1 {
		return openAIStreamDataHasSemanticField(data, paths[0])
	}
	for _, path := range paths {
		value := gjson.Get(data, path)
		if openAIStreamJSONValueHasSemanticValue(value) {
			return true
		}
	}
	return false
}

func openAIStreamStructureDataHasSemanticOutput(data, eventType string) bool {
	switch eventType {
	case "response.output_item.added", "response.output_item.done":
		// The common empty message preamble is structurally replay-safe. Keep a
		// compact-wire fast path; non-compact or richer items use the validated
		// structural inspection below.
		if strings.Contains(data, `"item":{"type":"message","content":[]}`) {
			return false
		}
		item := gjson.Get(data, "item")
		if !item.Exists() {
			return openAIStreamDataHasAnySemanticField(data, openAIStreamStructureSemanticFields)
		}
		itemType := strings.ToLower(strings.TrimSpace(item.Get("type").String()))
		if openAIStreamItemTypeIsReplayUnsafe(itemType) {
			return true
		}
		switch itemType {
		case "message":
			if strings.TrimSpace(item.Get("role").String()) == "assistant" &&
				((eventType == "response.output_item.added" && openAIWhitespaceAssistantMessage(item, false)) ||
					(eventType == "response.output_item.done" && openAIWhitespaceAssistantMessage(item, true))) {
				return false
			}
			return true
		case "reasoning":
			return openAIStreamJSONValueHasSemanticValue(item.Get("summary")) ||
				openAIStreamJSONValueHasSemanticValue(item.Get("encrypted_content")) ||
				openAIStreamJSONValueHasSemanticValue(item.Get("content"))
		}
		return openAIStreamJSONValueHasSemanticValue(item.Get("arguments")) ||
			openAIStreamJSONValueHasSemanticValue(item.Get("result")) ||
			openAIStreamJSONValueHasSemanticValue(item.Get("content"))
	case "response.content_part.added", "response.content_part.done":
		part := gjson.Get(data, "part")
		if part.Exists() {
			return openAIStreamJSONValueHasSemanticValue(part.Get("text")) ||
				openAIStreamJSONValueHasSemanticValue(part.Get("content")) ||
				openAIStreamJSONValueHasSemanticValue(part.Get("audio")) ||
				openAIStreamJSONValueHasSemanticValue(part.Get("transcript"))
		}
		return openAIStreamDataHasAnySemanticField(data, openAIStreamStructureSemanticFields)
	case "response.reasoning_summary_part.added", "response.reasoning_summary_part.done":
		part := gjson.Get(data, "part")
		if part.Exists() {
			return openAIStreamJSONValueHasSemanticValue(part.Get("text")) ||
				openAIStreamJSONValueHasSemanticValue(part.Get("summary")) ||
				openAIStreamJSONValueHasSemanticValue(part.Get("content"))
		}
		return openAIStreamDataHasAnySemanticField(data, openAIStreamStructureSemanticFields)
	default:
		return openAIStreamDataHasAnySemanticField(data, openAIStreamStructureSemanticFields)
	}
}

func openAIStreamItemTypeIsReplayUnsafe(itemType string) bool {
	return strings.Contains(itemType, "function_call") ||
		strings.Contains(itemType, "tool_call") ||
		strings.Contains(itemType, "computer_call") ||
		strings.Contains(itemType, "custom_tool")
}

func openAIStreamItemIsReplayUnsafe(data string) bool {
	itemType := strings.ToLower(strings.TrimSpace(gjson.Get(data, "item.type").String()))
	return openAIStreamItemTypeIsReplayUnsafe(itemType)
}

func openAIStreamItemHasVisibleOutput(item gjson.Result) bool {
	if openAIStreamJSONValueHasSemanticValue(item.Get("arguments")) ||
		openAIStreamJSONValueHasSemanticValue(item.Get("input")) ||
		openAIStreamJSONValueHasSemanticValue(item.Get("result")) {
		return true
	}
	for _, path := range []string{"content", "summary"} {
		for _, part := range item.Get(path).Array() {
			if openAIStreamJSONValueHasSemanticValue(part.Get("text")) ||
				openAIStreamJSONValueHasSemanticValue(part.Get("transcript")) {
				return true
			}
		}
	}
	return false
}

// Output progress and replay safety remain separate from TTFT. This predicate
// records latency only when a client-usable value is present.
func openAIStreamDataStartsVisibleOutput(data, eventType string) bool {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" || trimmed == "[DONE]" {
		return false
	}
	eventType = strings.TrimSpace(eventType)
	if eventType == "" {
		eventType = strings.TrimSpace(gjson.Get(trimmed, "type").String())
	}
	if strings.HasSuffix(eventType, ".delta") {
		return openAIStreamJSONValueHasSemanticValue(gjson.Get(trimmed, "delta"))
	}
	switch eventType {
	case "response.output_text.done",
		"response.reasoning_summary_text.done",
		"response.reasoning_text.done",
		"response.audio_transcript.done":
		return openAIStreamJSONValueHasSemanticValue(gjson.Get(trimmed, "text"))
	case "response.function_call_arguments.done":
		return openAIStreamJSONValueHasSemanticValue(gjson.Get(trimmed, "arguments"))
	case "response.custom_tool_call_input.done":
		return openAIStreamJSONValueHasSemanticValue(gjson.Get(trimmed, "input"))
	case "response.image_generation_call.partial_image":
		return openAIStreamJSONValueHasSemanticValue(gjson.Get(trimmed, "partial_image_b64"))
	case "response.content_part.added", "response.content_part.done",
		"response.reasoning_summary_part.added", "response.reasoning_summary_part.done":
		part := gjson.Get(trimmed, "part")
		return openAIStreamJSONValueHasSemanticValue(part.Get("text")) ||
			openAIStreamJSONValueHasSemanticValue(part.Get("transcript"))
	case "response.output_item.added", "response.output_item.done":
		return openAIStreamItemHasVisibleOutput(gjson.Get(trimmed, "item"))
	case "response.completed", "response.done":
		for _, item := range gjson.Get(trimmed, "response.output").Array() {
			if openAIStreamItemHasVisibleOutput(item) {
				return true
			}
		}
	}
	return false
}

func openAIStreamDataStartsClientOutput(data, eventType string) bool {
	return openAIStreamDataStartsClientOutputTrimmed(strings.TrimSpace(data), strings.TrimSpace(eventType))
}

func openAIStreamDataStartsClientOutputTrimmed(trimmed, eventType string) bool {
	if trimmed == "" {
		return false
	}
	if trimmed == "[DONE]" {
		return false
	}
	if eventType == "response.failed" || eventType == "error" || openAIStreamEventTypeIsTerminal(eventType) {
		return false
	}
	if openAIStreamEventIsPreambleTrimmed(eventType) {
		return false
	}
	if strings.Contains(eventType, "metadata") {
		return false
	}
	if openAIStreamEventIsReplaySafeStructureTrimmed(eventType) {
		return openAIStreamStructureDataHasSemanticOutput(trimmed, eventType)
	}

	if strings.Contains(eventType, ".delta") {
		// These are the overwhelmingly common Responses events. A non-empty
		// delta is enough to classify semantic output; event-boundary flushing
		// performs the separate malformed-payload check when the value is empty.
		switch eventType {
		case "response.output_text.delta", "response.function_call_arguments.delta",
			"response.reasoning_summary_text.delta", "response.reasoning_content.delta",
			"response.audio.delta":
			return openAIStreamDataHasSemanticField(trimmed, "delta")
		default:
			return openAIStreamDataHasAnySemanticField(trimmed, openAIStreamDeltaSemanticFields)
		}
	}

	if strings.HasSuffix(eventType, ".done") {
		// output_item.done may carry a complete tool call with an empty
		// arguments string. Its item identity is already irreversible output.
		if openAIStreamItemIsReplayUnsafe(trimmed) {
			return true
		}
		if strings.Contains(eventType, "function_call") || strings.Contains(eventType, "tool_call") || strings.Contains(eventType, "computer_call") {
			return openAIStreamDataHasAnySemanticField(trimmed, openAIStreamToolDoneSemanticFields) ||
				strings.TrimSpace(gjson.Get(trimmed, "name").String()) != "" ||
				strings.TrimSpace(gjson.Get(trimmed, "call_id").String()) != ""
		}
		return openAIStreamDataHasAnySemanticField(trimmed, openAIStreamStructureSemanticFields)
	}

	// Unknown event families are conservatively treated as semantic output.
	// This keeps newly introduced upstream event types fail-closed without a
	// validation scan on the hot path.
	return true
}

// openAIStreamDataSignalsOutputProgressTrimmed preserves the historical distinction
// between a pure response.created/in_progress preamble and a stream that has
// entered an output phase. Progress alone is still replay-safe for an explicit
// response.failed capacity signal, but an ambiguous transport EOF must retain
// the existing incomplete-stream behavior.
func openAIStreamDataSignalsOutputProgressTrimmed(trimmed, eventType string) bool {
	if trimmed == "" || trimmed == "[DONE]" {
		return false
	}
	if eventType == "response.failed" || eventType == "error" || openAIStreamEventTypeIsTerminal(eventType) {
		return false
	}
	return !openAIStreamEventIsPreambleTrimmed(eventType)
}

func openAIStreamEventNeedsFlushKnownValidity(trimmed, eventType string, semanticOutput, forceFailureBoundary, payloadValid bool) bool {
	if semanticOutput || forceFailureBoundary {
		return true
	}
	if trimmed == "" {
		return false
	}
	if trimmed == "[DONE]" || openAIStreamEventTypeIsTerminal(eventType) {
		return true
	}
	if eventType == "error" {
		return true
	}
	// A complete but malformed/unknown SSE data event cannot safely remain
	// hidden behind a later event's flush.
	return !payloadValid
}

func logOpenAICapacityFailoverSuppressed(
	ctx context.Context,
	account *domain.Account,
	path string,
	upstreamRequestID string,
	eventType string,
) {
	fields := []zap.Field{
		zap.String("path", path),
		zap.String("event_type", strings.TrimSpace(eventType)),
		zap.String("upstream_request_id", strings.TrimSpace(upstreamRequestID)),
	}
	if account != nil {
		fields = append(fields,
			zap.Int64("account_id", account.ID),
			zap.String("platform", account.Platform),
		)
	}
	logger.FromContext(ctx).Warn("gateway.failover_suppressed_after_semantic_output", fields...)
}

const openAICapacityShedRetryableClientCode = "server_error"

// sanitizeOpenAICapacityShedErrorForClient only changes the copy sent to
// the client. Account health and failover classification continue to use the
// original upstream payload.
func sanitizeOpenAICapacityShedErrorForClient(payload []byte) ([]byte, bool) {
	if len(payload) == 0 || !gjson.ValidBytes(payload) || !gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload) {
		return payload, false
	}
	updated := payload
	changed := false
	prefixes := []string{"response.error.", "error."}
	if gjson.GetBytes(payload, "type").Str == "error" &&
		!gjson.GetBytes(payload, "error").IsObject() && !gjson.GetBytes(payload, "response.error").IsObject() {
		prefixes = []string{""}
	}
	for _, prefix := range prefixes {
		if prefix != "" && !gjson.GetBytes(payload, strings.TrimSuffix(prefix, ".")).IsObject() {
			continue
		}
		codePath := prefix + "code"
		code := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, codePath).String()))
		if code != "" && code != "server_is_overloaded" && code != "slow_down" && code != openAICapacityShedRetryableClientCode &&
			(code != "upstream_error" || !gatewayprotocol.IsOpenAICapacityShedMessage(gjson.GetBytes(payload, prefix+"message").Str)) {
			continue
		}
		next, err := sjson.SetBytes(updated, codePath, openAICapacityShedRetryableClientCode)
		if err != nil {
			return payload, false
		}
		updated = next
		changed = true

		headersPath := prefix + "headers"
		if headers := gjson.GetBytes(updated, headersPath); headers.IsObject() {
			keys := make([]string, 0, 2)
			headers.ForEach(func(key, _ gjson.Result) bool {
				switch strings.ToLower(strings.TrimSpace(key.String())) {
				case "retry-after", "retry-after-ms", "retry_after", "retry_after_ms":
					keys = append(keys, key.String())
				}
				return true
			})
			for _, key := range keys {
				next, err := sjson.DeleteBytes(updated, headersPath+"."+key)
				if err != nil {
					return payload, false
				}
				updated, changed = next, true
			}
			if len(keys) > 0 && len(gjson.GetBytes(updated, headersPath).Map()) == 0 {
				next, err := sjson.DeleteBytes(updated, headersPath)
				if err != nil {
					return payload, false
				}
				updated = next
			}
		}
		for _, key := range []string{"retry_after", "retry_after_ms", "resets_at", "resets_in_seconds"} {
			if gjson.GetBytes(updated, prefix+key).Exists() {
				next, err := sjson.DeleteBytes(updated, prefix+key)
				if err != nil {
					return payload, false
				}
				updated, changed = next, true
			}
		}
		messagePath := prefix + "message"
		if gatewayprotocol.IsOpenAICapacityShedMessage(gjson.GetBytes(payload, messagePath).Str) {
			updated, err = sjson.SetBytes(updated, messagePath, openAIReplayUnsafeTransientFailureMessage)
			if err != nil {
				return payload, false
			}
		}
	}
	return updated, changed
}

// openAIStreamFailedAfterOutputKind is the ops upstream-error kind for failures
// that arrive after semantic output was committed downstream. The stream cannot
// be replayed, so these events are diagnostics-only and stay distinguishable
// from pre-output failover attempts.
