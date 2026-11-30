package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConcurrencyErrorResponseWithCodeDistinguishesAdmission(t *testing.T) {
	status, errType, code, _ := concurrencyErrorResponseWithCode(&WaitQueueFullError{SlotType: "user"}, "user")
	require.Equal(t, http.StatusTooManyRequests, status)
	require.Equal(t, "rate_limit_error", errType)
	require.Equal(t, gatewayQueueFullCode, code)

	_, _, code, message := concurrencyErrorResponseWithCode(&ConcurrencyError{SlotType: "account"}, "user")
	require.Equal(t, gatewayConcurrencyLimitCode, code)
	require.Equal(t, "Concurrency limit exceeded for account, please retry later", message)

	_, _, code, _ = concurrencyErrorResponseWithCode(context.Canceled, "user")
	require.Empty(t, code)
}

func TestOpenAIHandleStreamingAwareErrorWithCode_ResponsesStreamingUsesAdmissionCode(t *testing.T) {
	c, w := newGinContextForEndpoint(t, EndpointResponses)
	h := &OpenAIGatewayHandler{}
	h.handleStreamingAwareErrorWithCode(c, http.StatusTooManyRequests, "rate_limit_error", gatewayQueueFullCode,
		"Too many pending requests, please retry later", true, false)

	_, errObj := parseResponsesFailedSSE(t, w.Body.String())
	require.Equal(t, gatewayQueueFullCode, errObj["code"])
}

func TestGatewayErrorResponseWithCodeKeepsLegacyShape(t *testing.T) {
	c, w := newGinContextForEndpoint(t, EndpointMessages)
	h := &GatewayHandler{}
	h.errorResponseWithCode(c, http.StatusTooManyRequests, "rate_limit_error", gatewayConcurrencyLimitCode, "limited")

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	errObj := body["error"].(map[string]any)
	require.Equal(t, "rate_limit_error", errObj["type"])
	require.Equal(t, gatewayConcurrencyLimitCode, errObj["code"])
	require.Equal(t, "limited", errObj["message"])

	c, w = newGinContextForEndpoint(t, EndpointMessages)
	h.errorResponse(c, http.StatusTooManyRequests, "rate_limit_error", "limited")
	require.NotContains(t, w.Body.String(), `"code"`)
}
