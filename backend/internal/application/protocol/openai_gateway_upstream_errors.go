package protocol

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/tidwall/gjson"
)

func MarshalOpenAIUpstreamJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	out := buf.Bytes()
	if len(out) > 0 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
	}
	return out, nil
}

func IsOpenAITransientProcessingError(upstreamStatusCode int, upstreamMsg string, upstreamBody []byte) bool {
	if upstreamStatusCode < http.StatusBadRequest {
		return false
	}

	hasOpenAIServerOverloadedCode := func(payload []byte) bool {
		code := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "error.code").String()))
		if code == "" {
			code = strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "response.error.code").String()))
		}
		return code == "server_is_overloaded" || code == "slow_down"
	}

	if len(upstreamBody) > 0 && hasOpenAIServerOverloadedCode(upstreamBody) {
		return true
	}
	if IsOpenAICapacityShedMessage(upstreamMsg) ||
		IsOpenAICapacityShedMessage(gjson.GetBytes(upstreamBody, "error.message").String()) ||
		IsOpenAICapacityShedMessage(gjson.GetBytes(upstreamBody, "response.error.message").String()) ||
		IsOpenAICapacityShedMessage(string(upstreamBody)) {
		return true
	}
	if upstreamStatusCode != http.StatusBadRequest {
		return false
	}

	match := func(text string) bool {
		lower := strings.ToLower(strings.TrimSpace(text))
		if lower == "" {
			return false
		}
		if strings.Contains(lower, "an error occurred while processing your request") ||
			strings.Contains(lower, OpenAIModelAtCapacityPrefix) {
			return true
		}
		return strings.Contains(lower, "you can retry your request") &&
			strings.Contains(lower, "help.openai.com") &&
			strings.Contains(lower, "request id")
	}

	if match(upstreamMsg) {
		return true
	}
	if len(upstreamBody) == 0 {
		return false
	}
	if match(gjson.GetBytes(upstreamBody, "error.message").String()) {
		return true
	}
	return match(string(upstreamBody))
}

const OpenAIModelAtCapacityPrefix = "selected model is at capacity"

func IsOpenAICapacityShedMessage(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	return strings.HasPrefix(lower, OpenAIModelAtCapacityPrefix) ||
		strings.Contains(lower, "server is overloaded") ||
		strings.Contains(lower, "servers are overloaded") ||
		strings.Contains(lower, "servers are currently overloaded")
}

func IsOpenAIRequestScopedCapacityShed(upstreamMsg string, upstreamBody []byte) bool {
	return IsOpenAIUpstreamCapacityShedEvent(upstreamBody) ||
		IsOpenAICapacityShedMessage(upstreamMsg) ||
		IsOpenAICapacityShedMessage(string(upstreamBody))
}

func IsOpenAIContextWindowError(upstreamMsg string, upstreamBody []byte) bool {
	match := func(text string) bool {
		lower := strings.ToLower(strings.TrimSpace(text))
		if lower == "" {
			return false
		}
		if strings.Contains(lower, "context_too_large") || strings.Contains(lower, "context_length_exceeded") {
			return true
		}
		if strings.Contains(lower, "maximum context length") || strings.Contains(lower, "max context length") {
			return true
		}
		hasExceeded := strings.Contains(lower, "exceed") || strings.Contains(lower, "too large") || strings.Contains(lower, "too long")
		if strings.Contains(lower, "context window") && hasExceeded {
			return true
		}
		if strings.Contains(lower, "context length") && hasExceeded {
			return true
		}
		return strings.Contains(lower, "token limit") &&
			strings.Contains(lower, "context") &&
			hasExceeded
	}

	if match(upstreamMsg) {
		return true
	}
	if len(upstreamBody) == 0 {
		return false
	}
	for _, path := range []string{
		"error.message",
		"response.error.message",
		"message",
		"error.code",
		"response.error.code",
		"code",
	} {
		if match(gjson.GetBytes(upstreamBody, path).String()) {
			return true
		}
	}
	return match(string(upstreamBody))
}

// OpenAIRequestBodyTooLargeClientMessage is the fixed downstream message used
// after all account-specific request body limit failovers are exhausted.
const OpenAIRequestBodyTooLargeClientMessage = "Request payload is too large"

const OpenAIInvalidPromptPolicyClientMessage = "Invalid prompt: your prompt was flagged as potentially violating our usage policy. Please try again with a different prompt: https://platform.openai.com/docs/guides/reasoning#advice-on-prompting"

func IsOpenAIInvalidPromptPolicyError(upstreamMsg string, upstreamBody []byte) bool {
	const marker = "invalid prompt: your prompt was flagged as potentially violating our usage policy"
	match := func(value string) bool {
		return strings.Contains(strings.ToLower(strings.TrimSpace(value)), marker)
	}
	if match(upstreamMsg) {
		return true
	}
	if len(upstreamBody) == 0 {
		return false
	}
	for _, path := range []string{"error.message", "response.error.message", "message"} {
		if match(gjson.GetBytes(upstreamBody, path).String()) {
			return true
		}
	}
	return false
}

func IsOpenAIRequestBodyTooLargeError(statusCode int, upstreamMsg string, upstreamBody []byte) bool {
	return statusCode == http.StatusRequestEntityTooLarge && !IsOpenAIContextWindowError(upstreamMsg, upstreamBody)
}

func NewOpenAIUpstreamFailoverError(
	statusCode int,
	responseHeaders http.Header,
	responseBody []byte,
	upstreamMsg string,
	retryableOnSameAccount bool,
) *domain.UpstreamFailoverError {
	requestScopedCapacity := IsOpenAIRequestScopedCapacityShed(upstreamMsg, responseBody)
	var retryAfter time.Duration
	if requestScopedCapacity {
		retryAfter = OpenAIUpstreamRetryAfterDelay(responseHeaders, responseBody)
	}
	failoverErr := &domain.UpstreamFailoverError{
		StatusCode:             statusCode,
		ResponseBody:           responseBody,
		ResponseHeaders:        responseHeaders.Clone(),
		RetryableOnSameAccount: retryableOnSameAccount || (requestScopedCapacity && OpenAICapacityShedAllowsSameAccountRetry(retryAfter)),
		UpstreamRetryAfter:     retryAfter,
	}
	if requestScopedCapacity {
		failoverErr.Scope = domain.GatewayFailureScopeRequest
		failoverErr.Reason = domain.OpenAICapacityShedReason
		failoverErr.SameAccountRetryDelay = OpenAIRequestScopedRetryDelay(responseHeaders, responseBody)
	}
	if IsOpenAIInvalidPromptPolicyError(upstreamMsg, responseBody) {
		failoverErr.RetryableOnSameAccount = false
		failoverErr.Scope = domain.GatewayFailureScopeRequest
		failoverErr.Reason = domain.OpenAIInvalidPromptPolicyReason
		failoverErr.NextAccountAction = domain.NextAccountStop
		failoverErr.ClientStatusCode = http.StatusBadRequest
		failoverErr.ClientMessage = OpenAIInvalidPromptPolicyClientMessage
		return failoverErr
	}
	if IsOpenAIRequestBodyTooLargeError(statusCode, upstreamMsg, responseBody) {
		failoverErr.RetryableOnSameAccount = false
		failoverErr.Scope = domain.GatewayFailureScopeAccount
		failoverErr.Reason = domain.OpenAIRequestBodyTooLargeReason
		failoverErr.NextAccountAction = domain.NextAccountRetry
		failoverErr.ClientStatusCode = http.StatusRequestEntityTooLarge
		failoverErr.ClientMessage = OpenAIRequestBodyTooLargeClientMessage
	}
	return failoverErr
}
