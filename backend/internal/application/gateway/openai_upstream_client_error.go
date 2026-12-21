package gateway

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// IsOpenAIGenericUpstreamFailureBody reports whether body is the generic
// upstream failure envelope used by OpenAI-compatible providers and by the
// gateway's internal transport failover sentinel. It intentionally accepts
// both the top-level OpenAI shape and a Responses response.error shape.
// Specific provider/client errors must retain their existing semantics.
func IsOpenAIGenericUpstreamFailureBody(body []byte) bool {
	if len(bytes.TrimSpace(body)) == 0 || !gjson.ValidBytes(body) {
		return false
	}
	for _, prefix := range []string{"error", "response.error"} {
		message := strings.TrimSpace(gjson.GetBytes(body, prefix+".message").String())
		if !strings.EqualFold(message, gatewayprotocol.OpenAIGenericUpstreamFailureMessage) {
			continue
		}
		errType := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, prefix+".type").String()))
		switch errType {
		case "", "upstream_error", "server_error", "api_error":
			return true
		}
	}
	// Native Responses error events carry code/message at the event root.
	// The root type is the event name, not the error category.
	if gjson.GetBytes(body, "type").String() == "error" &&
		strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, "message").String()), gatewayprotocol.OpenAIGenericUpstreamFailureMessage) {
		switch strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "code").String())) {
		case "", "upstream_error", "server_error", "api_error", "internal_error":
			return true
		}
	}
	return false
}

// isOpenAIGenericUpstreamFailure is the service-local form used while the
// response body and already-extracted message are both available. An empty
// body is accepted only when the caller has already classified the message as
// the fixed sentinel (for example a transport-level error).
func isOpenAIGenericUpstreamFailure(upstreamMsg string, body []byte) bool {
	if !strings.EqualFold(strings.TrimSpace(upstreamMsg), gatewayprotocol.OpenAIGenericUpstreamFailureMessage) {
		return false
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return true
	}
	return IsOpenAIGenericUpstreamFailureBody(body)
}

func isOpenAIDeterministicClientError(statusCode int) bool {
	return statusCode == http.StatusBadRequest
}

func writeOpenAIUpstreamClientError(c *gin.Context, statusCode int, body []byte, upstreamMsg string) {
	if statusCode == 400 {
		ops.MarkClientRequestError(c)
	}
	errorPayload := gin.H{"type": gatewayprotocol.OpenAIUpstreamClientErrorFallbackType}
	if errType := strings.TrimSpace(gjson.GetBytes(body, "error.type").String()); errType != "" {
		errorPayload["type"] = errType
	} else if errType := strings.TrimSpace(gjson.GetBytes(body, "response.error.type").String()); errType != "" {
		errorPayload["type"] = errType
	}
	if code := strings.TrimSpace(gatewayprotocol.ExtractUpstreamErrorCode(body)); code != "" {
		errorPayload["code"] = code
	}
	if param := strings.TrimSpace(gjson.GetBytes(body, "error.param").String()); param != "" {
		errorPayload["param"] = param
	} else if param := strings.TrimSpace(gjson.GetBytes(body, "response.error.param").String()); param != "" {
		errorPayload["param"] = param
	}
	message := strings.TrimSpace(upstreamMsg)
	if message == "" {
		message = gatewayprotocol.OpenAIUpstreamClientErrorFallbackMessage
	}
	errorPayload["message"] = message
	code, _ := errorPayload["code"].(string)
	if code == "" {
		code, _ = errorPayload["type"].(string)
	}
	if writeOpenAIResponsesErrorAfterKeepalive(c, statusCode, code, message) {
		return
	}

	c.JSON(statusCode, gin.H{"error": errorPayload})
}
