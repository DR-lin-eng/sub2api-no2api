package gateway

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

// Limit message matching to error envelopes. In particular a normal delta
// quoting an overload message must not cause a replay.
func openAIResponsesCapacityFailure(payload []byte) bool {
	_, failed := extractOpenAIJSONFailureEnvelope(payload)
	return failed && gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload)
}

// Responses clients need response.failed, including when a relay sends a
// generic or capacity error without a JSON type or uses a flat type:error.
// Keep unrelated event families and specific provider/client errors intact.
func normalizeOpenAIResponsesErrorEvent(payload []byte) ([]byte, bool) {
	eventType := strings.TrimSpace(gjson.GetBytes(payload, "type").String())
	if eventType != "" && eventType != "error" {
		return payload, false
	}
	if normalized, changed := normalizeOpenAIPolicyErrorEvent(payload); changed {
		return normalized, true
	}
	if !IsOpenAIGenericUpstreamFailureBody(payload) && !openAIResponsesCapacityFailure(payload) {
		return payload, false
	}
	errorValue := gjson.GetBytes(payload, "error")
	if !errorValue.IsObject() {
		errorValue = gjson.GetBytes(payload, "response.error")
	}
	var errorBody json.RawMessage
	if errorValue.IsObject() {
		errorBody = json.RawMessage(errorValue.Raw)
	} else {
		code := strings.TrimSpace(gjson.GetBytes(payload, "code").String())
		if code == "" {
			code = "upstream_error"
		}
		detail := map[string]any{
			"type": "upstream_error", "code": code,
			"message": gjson.GetBytes(payload, "message").String(),
		}
		// Retain only backoff hints while moving a flat error into response.error.
		// The client projection removes them after the retry decision.
		if headers := gjson.GetBytes(payload, "headers"); headers.IsObject() && gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload) {
			hints := make(map[string]string)
			for _, key := range []string{"retry-after", "retry-after-ms"} {
				if hint := headers.Get(key).String(); hint != "" {
					hints[key] = hint
				}
			}
			if len(hints) > 0 {
				detail["headers"] = hints
			}
		}
		errorBody, _ = json.Marshal(detail)
	}
	response := map[string]any{
		"id":     "resp_" + strings.ReplaceAll(uuid.NewString(), "-", ""),
		"object": "response", "created_at": time.Now().Unix(),
		"status": "failed", "output": []any{}, "error": errorBody,
	}
	usage := gjson.GetBytes(payload, "usage")
	if !usage.IsObject() {
		usage = gjson.GetBytes(payload, "response.usage")
	}
	if usage.IsObject() {
		response["usage"] = json.RawMessage(usage.Raw)
	}
	normalized, err := json.Marshal(map[string]any{
		"type": "response.failed", "sequence_number": gjson.GetBytes(payload, "sequence_number").Int(),
		"response": response,
	})
	if err != nil {
		return payload, false
	}
	return normalized, true
}

// After semantic output a network failure cannot be replayed. End Responses
// with a classified failure instead of leaving EOF to the SDK or emitting a
// generic type:error frame that the SDK treats as an unfinished stream.
func writeOpenAIResponsesStreamReadFailure(c *gin.Context, cause error) {
	if c == nil || c.Writer == nil || c.Request == nil || c.Request.Context().Err() != nil || ops.IsResponseCommitted(c) {
		return
	}
	code, message := classifyOpenAIUpstreamStreamReadError(cause)
	StopOpenAICompactSSEKeepaliveCommitted(c)
	ops.MarkOpsStreamFailure(c, "upstream_error", code, message, http.StatusBadGateway)
	ops.MarkResponseCommitted(c)
	// EOF can dispatch a final data line without a blank delimiter. Complete
	// that event before appending the terminal event, preserving its payload.
	if _, err := c.Writer.Write([]byte("\n")); err != nil {
		_ = c.Error(err)
		return
	}
	writeOpenAICompactSSEFailureMessage(c, http.StatusBadGateway, code, message)
}
