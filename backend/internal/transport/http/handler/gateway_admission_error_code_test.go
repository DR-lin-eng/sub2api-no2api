package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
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
	errObj, ok := body["error"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "rate_limit_error", errObj["type"])
	require.Equal(t, gatewayConcurrencyLimitCode, errObj["code"])
	require.Equal(t, "limited", errObj["message"])

	c, w = newGinContextForEndpoint(t, EndpointMessages)
	h.errorResponse(c, http.StatusTooManyRequests, "rate_limit_error", "limited")
	require.NotContains(t, w.Body.String(), `"code"`)
}

func TestImageConcurrencyLimiterReportsQueueFull(t *testing.T) {
	l := &imageConcurrencyLimiter{}
	release, ok := l.Acquire(context.Background(), true, 1, false, 0, 0)
	require.True(t, ok)
	defer release()

	waiterDone := make(chan struct{})
	go func() {
		defer close(waiterDone)
		_, _, _ = l.AcquireWithQueueState(context.Background(), true, 1, true, 200*time.Millisecond, 1)
	}()
	require.Eventually(t, func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.waiting == 1
	}, time.Second, 5*time.Millisecond)

	_, acquired, queueFull := l.AcquireWithQueueState(context.Background(), true, 1, true, time.Second, 1)
	require.False(t, acquired)
	require.True(t, queueFull)
	<-waiterDone

	_, acquired, queueFull = l.AcquireWithQueueState(context.Background(), true, 1, true, 10*time.Millisecond, 1)
	require.False(t, acquired)
	require.False(t, queueFull)
}

func TestOpenAIImagesProxyErrorSSEIncludesCode(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	require.True(t, writeOpenAIImagesProxyErrorSSE(c, "rate_limit_error", gatewayQueueFullCode, "busy"))
	require.Contains(t, w.Body.String(), `{"error":{"type":"rate_limit_error","code":"gateway_queue_full","message":"busy"}}`)

	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	require.True(t, writeOpenAIImagesProxyErrorSSE(c, "rate_limit_error", "", "busy"))
	require.Contains(t, w.Body.String(), `{"error":{"type":"rate_limit_error","message":"busy"}}`)
}
