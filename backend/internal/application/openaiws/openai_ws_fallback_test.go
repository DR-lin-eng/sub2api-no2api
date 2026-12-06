package openaiws

import (
	"context"
	"errors"
	"net/http"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	coderws "github.com/coder/websocket"
	"github.com/stretchr/testify/require"
)

func TestClassifyOpenAIWSAcquireError(t *testing.T) {
	t.Run("dial_426_upgrade_required", func(t *testing.T) {
		err := &OpenAIWSDialError{StatusCode: 426, Err: errors.New("upgrade required")}
		require.Equal(t, "upgrade_required", ClassifyOpenAIWSAcquireError(err))
	})

	t.Run("queue_full", func(t *testing.T) {
		require.Equal(t, "conn_queue_full", ClassifyOpenAIWSAcquireError(ErrOpenAIWSConnQueueFull))
	})

	t.Run("preferred_conn_unavailable", func(t *testing.T) {
		require.Equal(t, "preferred_conn_unavailable", ClassifyOpenAIWSAcquireError(ErrOpenAIWSPreferredConnUnavailable))
	})

	t.Run("acquire_timeout", func(t *testing.T) {
		require.Equal(t, "acquire_timeout", ClassifyOpenAIWSAcquireError(context.DeadlineExceeded))
	})

	t.Run("auth_failed_401", func(t *testing.T) {
		err := &OpenAIWSDialError{StatusCode: 401, Err: errors.New("unauthorized")}
		require.Equal(t, "auth_failed", ClassifyOpenAIWSAcquireError(err))
	})

	t.Run("upstream_rate_limited", func(t *testing.T) {
		err := &OpenAIWSDialError{StatusCode: 429, Err: errors.New("rate limited")}
		require.Equal(t, "upstream_rate_limited", ClassifyOpenAIWSAcquireError(err))
	})

	t.Run("upstream_5xx", func(t *testing.T) {
		err := &OpenAIWSDialError{StatusCode: 502, Err: errors.New("bad gateway")}
		require.Equal(t, "upstream_5xx", ClassifyOpenAIWSAcquireError(err))
	})

	t.Run("dial_failed_other_status", func(t *testing.T) {
		err := &OpenAIWSDialError{StatusCode: 418, Err: errors.New("teapot")}
		require.Equal(t, "dial_failed", ClassifyOpenAIWSAcquireError(err))
	})

	t.Run("other", func(t *testing.T) {
		require.Equal(t, "acquire_conn", ClassifyOpenAIWSAcquireError(errors.New("x")))
	})

	t.Run("nil", func(t *testing.T) {
		require.Equal(t, "acquire_conn", ClassifyOpenAIWSAcquireError(nil))
	})
}

func TestClassifyOpenAIWSDialError(t *testing.T) {
	t.Run("handshake_not_finished", func(t *testing.T) {
		err := &OpenAIWSDialError{
			StatusCode: http.StatusBadGateway,
			Err:        errors.New("WebSocket protocol error: Handshake not finished"),
		}
		require.Equal(t, "handshake_not_finished", classifyOpenAIWSDialError(err))
	})

	t.Run("context_deadline", func(t *testing.T) {
		err := &OpenAIWSDialError{
			StatusCode: 0,
			Err:        context.DeadlineExceeded,
		}
		require.Equal(t, "ctx_deadline_exceeded", classifyOpenAIWSDialError(err))
	})
}

func TestSummarizeOpenAIWSDialError(t *testing.T) {
	err := &OpenAIWSDialError{
		StatusCode: http.StatusBadGateway,
		ResponseHeaders: http.Header{
			"Server":       []string{"cloudflare"},
			"Via":          []string{"1.1 example"},
			"Cf-Ray":       []string{"abcd1234"},
			"X-Request-Id": []string{"req_123"},
		},
		Err: errors.New("WebSocket protocol error: Handshake not finished"),
	}

	status, class, closeStatus, closeReason, server, via, cfRay, reqID := SummarizeOpenAIWSDialError(err)
	require.Equal(t, http.StatusBadGateway, status)
	require.Equal(t, "handshake_not_finished", class)
	require.Equal(t, "-", closeStatus)
	require.Equal(t, "-", closeReason)
	require.Equal(t, "cloudflare", server)
	require.Equal(t, "1.1 example", via)
	require.Equal(t, "abcd1234", cfRay)
	require.Equal(t, "req_123", reqID)
}

func TestClassifyOpenAIWSErrorEvent(t *testing.T) {
	reason, recoverable := classifyOpenAIWSErrorEvent([]byte(`{"type":"error","error":{"code":"upgrade_required","message":"Upgrade required"}}`))
	require.Equal(t, "upgrade_required", reason)
	require.True(t, recoverable)

	reason, recoverable = classifyOpenAIWSErrorEvent([]byte(`{"type":"error","error":{"code":"previous_response_not_found","message":"not found"}}`))
	require.Equal(t, "previous_response_not_found", reason)
	require.True(t, recoverable)
}

func TestClassifyOpenAIWSGenericUpstreamFailureAsRecoverable(t *testing.T) {
	reason, recoverable := ClassifyOpenAIWSErrorEventFromRaw(
		"",
		"upstream_error",
		"Upstream request failed",
	)
	require.Equal(t, "upstream_error_event", reason)
	require.True(t, recoverable)
}

func TestClassifyOpenAIWSOverloadEventsAsPreOutputRecoverable(t *testing.T) {
	tests := []struct {
		name    string
		code    string
		errType string
		message string
	}{
		{name: "coded", code: "server_is_overloaded", errType: "service_unavailable_error", message: "overloaded"},
		{name: "slow_down", code: "slow_down", errType: "service_unavailable_error", message: "slow down"},
		{name: "message_only", errType: "service_unavailable_error", message: "Our servers are currently overloaded. Please try again later."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reason, recoverable := ClassifyOpenAIWSErrorEventFromRaw(tt.code, tt.errType, tt.message)
			require.Equal(t, "upstream_overloaded", reason)
			require.True(t, recoverable)
		})
	}
}

func TestNewOpenAIWSOverloadFailoverPreservesUpstreamEnvelope(t *testing.T) {
	body := []byte(`{"type":"response.failed","response":{"error":{"code":"server_is_overloaded","message":"Our servers are currently overloaded. Please try again later."}}}`)
	headers := http.Header{"X-Request-Id": []string{"rid-overload"}, "Retry-After": []string{"2"}}
	err := NewOpenAIWSOverloadFailoverError(headers, body, "Our servers are currently overloaded. Please try again later.")

	require.Equal(t, http.StatusServiceUnavailable, err.StatusCode)
	require.Equal(t, domain.GatewayFailureScopeRequest, err.Scope)
	require.True(t, err.RetryableOnSameAccount)
	require.Equal(t, body, err.ResponseBody)
	require.Equal(t, "rid-overload", err.ResponseHeaders.Get("X-Request-Id"))
	require.Equal(t, "2", err.ResponseHeaders.Get("Retry-After"))
}

func TestIsOpenAIWSOverloadPayloadSupportsBothEnvelopeShapes(t *testing.T) {
	require.True(t, IsOpenAIWSOverloadPayload([]byte(`{"type":"error","error":{"message":"Our servers are currently overloaded. Please try again later."}}`)))
	require.True(t, IsOpenAIWSOverloadPayload([]byte(`{"type":"response.failed","response":{"error":{"code":"slow_down"}}}`)))
	require.True(t, IsOpenAIWSOverloadPayload([]byte(`{"type":"response.failed","response":{"error":{"status_code":503}}}`)))
	require.False(t, IsOpenAIWSOverloadPayload([]byte(`{"type":"response.failed","response":{"error":{"code":"invalid_request"}}}`)))
}

func TestOpenAIWSErrorHTTPStatus(t *testing.T) {
	require.Equal(t, http.StatusBadRequest, openAIWSErrorHTTPStatus([]byte(`{"type":"error","error":{"type":"invalid_request_error","code":"invalid_request","message":"invalid input"}}`)))
	require.Equal(t, http.StatusUnauthorized, openAIWSErrorHTTPStatus([]byte(`{"type":"error","error":{"type":"authentication_error","code":"invalid_api_key","message":"auth failed"}}`)))
	require.Equal(t, http.StatusForbidden, openAIWSErrorHTTPStatus([]byte(`{"type":"error","error":{"type":"permission_error","code":"forbidden","message":"forbidden"}}`)))
	require.Equal(t, http.StatusTooManyRequests, openAIWSErrorHTTPStatus([]byte(`{"type":"error","error":{"type":"rate_limit_error","code":"rate_limit_exceeded","message":"rate limited"}}`)))
	require.Equal(t, http.StatusServiceUnavailable, openAIWSErrorHTTPStatus([]byte(`{"type":"error","error":{"message":"Our servers are currently overloaded. Please try again later."}}`)))
	require.Equal(t, http.StatusBadGateway, openAIWSErrorHTTPStatus([]byte(`{"type":"error","error":{"type":"server_error","code":"server_error","message":"server"}}`)))
}

func TestResolveOpenAIWSFallbackErrorResponse(t *testing.T) {
	t.Run("generic_upstream_error_event_is_sanitized", func(t *testing.T) {
		statusCode, errType, clientMessage, upstreamMessage, ok := ResolveOpenAIWSFallbackErrorResponse(
			WrapOpenAIWSFallback("upstream_error_event", errors.New("Upstream request failed")),
		)
		require.True(t, ok)
		require.Equal(t, http.StatusBadGateway, statusCode)
		require.Equal(t, "upstream_error", errType)
		require.Equal(t, gatewayprotocol.OpenAIGenericUpstreamFailureClientMessage, clientMessage)
		require.Equal(t, "Upstream request failed", upstreamMessage)
	})

	t.Run("previous_response_not_found", func(t *testing.T) {
		statusCode, errType, clientMessage, upstreamMessage, ok := ResolveOpenAIWSFallbackErrorResponse(
			WrapOpenAIWSFallback("previous_response_not_found", errors.New("previous response not found")),
		)
		require.True(t, ok)
		require.Equal(t, http.StatusBadRequest, statusCode)
		require.Equal(t, "invalid_request_error", errType)
		require.Equal(t, "previous response not found", clientMessage)
		require.Equal(t, "previous response not found", upstreamMessage)
	})

	t.Run("auth_failed_uses_dial_status", func(t *testing.T) {
		statusCode, errType, clientMessage, upstreamMessage, ok := ResolveOpenAIWSFallbackErrorResponse(
			WrapOpenAIWSFallback("auth_failed", &OpenAIWSDialError{
				StatusCode: http.StatusForbidden,
				Err:        errors.New("forbidden"),
			}),
		)
		require.True(t, ok)
		require.Equal(t, http.StatusForbidden, statusCode)
		require.Equal(t, "upstream_error", errType)
		require.Equal(t, OpenAIWSAuthenticationFailureClientMessage, clientMessage)
		require.Equal(t, "forbidden", upstreamMessage)
	})

	t.Run("non_fallback_error_not_resolved", func(t *testing.T) {
		_, _, _, _, ok := ResolveOpenAIWSFallbackErrorResponse(errors.New("plain error"))
		require.False(t, ok)
	})
}

func TestClassifyOpenAIWSReadFallbackReason(t *testing.T) {
	require.Equal(t, "policy_violation", ClassifyOpenAIWSReadFallbackReason(coderws.CloseError{Code: coderws.StatusPolicyViolation}))
	require.Equal(t, "message_too_big", ClassifyOpenAIWSReadFallbackReason(coderws.CloseError{Code: coderws.StatusMessageTooBig}))
	require.Equal(t, "read_event", ClassifyOpenAIWSReadFallbackReason(errors.New("io")))
}

func TestShouldForceNewConnOnStoreDisabled(t *testing.T) {
	require.True(t, ShouldForceNewConnOnStoreDisabled(OpenAIWSStoreDisabledConnModeStrict, ""))
	require.False(t, ShouldForceNewConnOnStoreDisabled(OpenAIWSStoreDisabledConnModeOff, "policy_violation"))

	require.True(t, ShouldForceNewConnOnStoreDisabled(OpenAIWSStoreDisabledConnModeAdaptive, "policy_violation"))
	require.True(t, ShouldForceNewConnOnStoreDisabled(OpenAIWSStoreDisabledConnModeAdaptive, "prewarm_message_too_big"))
	require.False(t, ShouldForceNewConnOnStoreDisabled(OpenAIWSStoreDisabledConnModeAdaptive, "read_event"))
}
