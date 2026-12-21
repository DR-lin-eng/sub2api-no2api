//go:build unit

package gateway

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func newNonStreamingFailoverContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	return c, rec
}

func newNonStreamingFailoverService() *OpenAIGatewayService {
	return &OpenAIGatewayService{cfg: &config.Config{}}
}

func newNonStreamingFailoverAccount() *domain.Account {
	return &domain.Account{
		ID:       1,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Name:     "pool-account",
		Credentials: map[string]any{
			"pool_mode": true,
		},
	}
}

func newNonStreamingSSEResponse() *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type": []string{"text/event-stream"},
			"X-Request-Id": []string{"rid-nonstreaming-failed"},
		},
	}
}

func sseTerminalBody(eventType, data string) []byte {
	return []byte(strings.Join([]string{
		"event: " + eventType,
		"data: " + data,
		"",
		"data: [DONE]",
	}, "\n"))
}

func TestNonStreamingSSEToJSON_NonRetryableFailedEventWritesDeterministicClientError(t *testing.T) {
	cases := []struct {
		name      string
		eventType string
		data      string
		wantCode  string
		wantParam string
		wantMsg   string
	}{
		{
			name:      "json_object_missing_word_bare_error",
			eventType: "error",
			data:      `{"type":"error","error":{"type":"invalid_request_error","message":"Response input messages must contain the word 'json' in some form to use 'text.format' of type 'json_object'."}}`,
			wantMsg:   "Response input messages must contain the word 'json' in some form to use 'text.format' of type 'json_object'.",
		},
		{
			name:      "json_object_missing_word_response_failed",
			eventType: "response.failed",
			data:      `{"type":"response.failed","response":{"id":"resp_failed","status":"failed","output":[],"error":{"type":"invalid_request_error","code":"invalid_prompt","param":"input","message":"Response input messages must contain the word 'json' in some form to use 'text.format' of type 'json_object'."}}}`,
			wantCode:  "invalid_prompt",
			wantParam: "input",
			wantMsg:   "Response input messages must contain the word 'json' in some form to use 'text.format' of type 'json_object'.",
		},
		{
			name:      "invalid_request",
			eventType: "response.failed",
			data:      `{"type":"response.failed","error":{"type":"invalid_request_error","code":"invalid_request","message":"unknown parameter foo"}}`,
			wantCode:  "invalid_request",
			wantMsg:   "unknown parameter foo",
		},
		{
			name:      "context_window",
			eventType: "response.failed",
			data:      `{"type":"response.failed","response":{"id":"resp_failed","status":"failed","output":[],"error":{"code":"upstream_error","message":"input exceeds the context window"}}}`,
			wantCode:  "context_length_exceeded",
			wantMsg:   "input exceeds the context window",
		},
		{
			name:      "content_policy",
			eventType: "response.failed",
			data:      `{"type":"response.failed","error":{"type":"content_policy_violation","message":"blocked by our content policy"}}`,
			wantCode:  "content_policy_violation",
			wantMsg:   "blocked by our content policy",
		},
		{
			name:      "flat_bare_error_with_code_and_param",
			eventType: "error",
			data:      `{"type":"error","code":"invalid_json_schema","param":"text.format","message":"Invalid schema for response_format"}`,
			wantCode:  "invalid_json_schema",
			wantParam: "text.format",
			wantMsg:   "Invalid schema for response_format",
		},
		{
			name:      "explicit_400_status_without_type_or_code",
			eventType: "error",
			data:      `{"type":"error","status":400,"error":{"message":"missing required field input"}}`,
			wantMsg:   "missing required field input",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, mode := range []string{"managed", "passthrough"} {
				t.Run(mode, func(t *testing.T) {
					c, rec := newNonStreamingFailoverContext(t)
					svc := newNonStreamingFailoverService()
					body := sseTerminalBody(tc.eventType, tc.data)

					var err error
					if mode == "managed" {
						var res *openaiNonStreamingResult
						res, err = svc.handleSSEToJSONWithAccount(newNonStreamingSSEResponse(), c,
							body, "model", "model", newNonStreamingFailoverAccount(), false)
						require.Nil(t, res)
					} else {
						var res *openaiNonStreamingResultPassthrough
						res, err = svc.handlePassthroughSSEToJSONWithAccount(newNonStreamingSSEResponse(), c,
							body, "model", "model", newNonStreamingFailoverAccount())
						require.Nil(t, res)
					}

					require.Error(t, err)
					require.ErrorContains(t, err, tc.wantMsg)
					var failoverErr *domain.UpstreamFailoverError
					require.False(t, errors.As(err, &failoverErr), "不可重试的客户端错误不得换号")
					require.Equal(t, http.StatusBadRequest, rec.Code)
					require.True(t, ops.IsClientRequestError(c))
					require.True(t, ops.IsResponseCommitted(c))
					require.Contains(t, rec.Header().Get("Content-Type"), "application/json")

					respBody := rec.Body.String()
					require.Equal(t, "invalid_request_error", gjson.Get(respBody, "error.type").String())
					require.Equal(t, tc.wantMsg, gjson.Get(respBody, "error.message").String())
					if tc.wantCode != "" {
						require.Equal(t, tc.wantCode, gjson.Get(respBody, "error.code").String())
					} else {
						require.False(t, gjson.Get(respBody, "error.code").Exists())
					}
					if tc.wantParam != "" {
						require.Equal(t, tc.wantParam, gjson.Get(respBody, "error.param").String())
					} else {
						require.False(t, gjson.Get(respBody, "error.param").Exists())
					}
				})
			}
		})
	}
}

func TestNonStreamingSSEToJSON_DeterministicClientErrorSanitizesNonScalarAndHost(t *testing.T) {
	c, rec := newNonStreamingFailoverContext(t)
	svc := newNonStreamingFailoverService()
	account := &domain.Account{
		ID:       7,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"base_url": "https://secret-relay.internal/v1",
			"api_key":  "sk-secret-value-12345",
		},
	}
	data := `{"type":"error","error":{"type":"invalid_request_error","code":{"leak":"obj"},"param":["arr"],"message":"bad request at secret-relay.internal with sk-secret-value-12345"}}`

	res, err := svc.handleSSEToJSONWithAccount(newNonStreamingSSEResponse(), c, sseTerminalBody("error", data), "model", "model", account, false)
	require.Nil(t, res)
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	respBody := rec.Body.String()
	require.Equal(t, "invalid_request_error", gjson.Get(respBody, "error.type").String())
	require.False(t, gjson.Get(respBody, "error.code").Exists())
	require.False(t, gjson.Get(respBody, "error.param").Exists())
	require.NotContains(t, respBody, "secret-relay.internal")
	require.NotContains(t, respBody, "sk-secret-value-12345")
}

func TestNonStreamingSSEToJSON_DeterministicClientErrorRedactsAgentIdentitySecrets(t *testing.T) {
	c, rec := newNonStreamingFailoverContext(t)
	svc := newNonStreamingFailoverService()
	account := &domain.Account{
		ID:       8,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"auth_mode":          domain.OpenAIAuthModeAgentIdentity,
			"agent_runtime_id":   "runtime-secret-id-777",
			"task_id":            "task-secret-id-888",
			"chatgpt_account_id": "acc-agent",
		},
	}
	data := `{"type":"error","error":{"type":"invalid_request_error","code":"invalid_prompt","message":"bad request for task-secret-id-888 AgentAssertion eyJhbGciOiJFUzI1NiJ9.SECRET.SIG"}}`

	res, err := svc.handleSSEToJSONWithAccount(newNonStreamingSSEResponse(), c, sseTerminalBody("error", data), "model", "model", account, false)
	require.Nil(t, res)
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	respBody := rec.Body.String()
	require.NotContains(t, respBody, "task-secret-id-888")
	require.NotContains(t, respBody, "eyJhbGciOiJFUzI1NiJ9.SECRET.SIG")
	require.NotContains(t, err.Error(), "task-secret-id-888")
	require.NotContains(t, err.Error(), "eyJhbGciOiJFUzI1NiJ9.SECRET.SIG")
}

func TestNonStreamingSSEToJSON_DeterministicClientErrorAfterCompactKeepaliveCommitted(t *testing.T) {
	c, rec := newNonStreamingFailoverContext(t)
	MarkOpenAICompactClientStream(c)
	stop := StartOpenAICompactSSEKeepalive(c, keepaliveTestInterval)
	defer stop()
	waitForKeepaliveBeats()

	svc := newNonStreamingFailoverService()
	data := `{"type":"error","error":{"type":"invalid_request_error","code":"invalid_prompt","message":"Response input messages must contain the word 'json' in some form to use 'text.format' of type 'json_object'."}}`

	res, err := svc.handleSSEToJSONWithAccount(newNonStreamingSSEResponse(), c, sseTerminalBody("error", data), "model", "model", newNonStreamingFailoverAccount(), false)
	require.Nil(t, res)
	require.Error(t, err)
	require.True(t, ops.IsClientRequestError(c))

	streamErr, ok := ops.GetOpsStreamError(c)
	require.True(t, ok)
	require.True(t, streamErr.RequestScoped)
	require.Equal(t, http.StatusBadRequest, streamErr.IntendedStatus)
	require.Equal(t, "invalid_request_error", streamErr.ErrType)
	require.Equal(t, "invalid_prompt", streamErr.Code)

	body := rec.Body.String()
	require.Contains(t, body, "event: response.failed")
	require.Contains(t, body, `"code":"invalid_prompt"`)
	require.Contains(t, body, "json_object")
}

func TestIsOpenAIStreamDeterministicClientError_GuardsProviderAndTransientErrors(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		msg     string
		want    bool
	}{
		{
			name:    "capacity_shed_with_invalid_request_type_stays_non_client",
			payload: `{"type":"response.failed","error":{"type":"invalid_request_error","message":"Selected model is at capacity. Please try a different model."}}`,
			msg:     "Selected model is at capacity. Please try a different model.",
			want:    false,
		},
		{
			name:    "server_is_overloaded_with_status_400_stays_non_client",
			payload: `{"type":"error","status":400,"error":{"code":"server_is_overloaded","message":"Our servers are currently overloaded"}}`,
			msg:     "Our servers are currently overloaded",
			want:    false,
		},
		{
			name:    "rate_limit_with_invalid_request_type_stays_non_client",
			payload: `{"type":"response.failed","error":{"type":"invalid_request_error","code":"rate_limit_exceeded","message":"Rate limit reached"}}`,
			msg:     "Rate limit reached",
			want:    false,
		},
		{
			name:    "credential_auth_failure_stays_non_client",
			payload: `{"type":"error","status":401,"error":{"code":"invalid_api_key","message":"Incorrect API key"}}`,
			msg:     "Incorrect API key",
			want:    false,
		},
		{
			name:    "deactivated_workspace_stays_non_client",
			payload: `{"type":"error","error":{"type":"invalid_request_error","code":"deactivated_workspace","message":"Workspace deactivated"}}`,
			msg:     "Workspace deactivated",
			want:    false,
		},
		{
			name:    "unclassified_bare_error_stays_non_client",
			payload: `{"type":"error","error":{"message":"upstream rejected request"}}`,
			msg:     "upstream rejected request",
			want:    false,
		},
		{
			name:    "insufficient_quota_with_invalid_request_type_stays_non_client",
			payload: `{"type":"error","error":{"type":"invalid_request_error","code":"insufficient_quota","message":"You exceeded your current quota"}}`,
			msg:     "You exceeded your current quota",
			want:    false,
		},
		{
			name:    "billing_hard_limit_with_status_400_stays_non_client",
			payload: `{"type":"error","status":400,"error":{"code":"billing_hard_limit_reached","message":"Billing hard limit has been reached"}}`,
			msg:     "Billing hard limit has been reached",
			want:    false,
		},
		{
			name:    "usage_limit_reached_with_invalid_request_type_stays_non_client",
			payload: `{"type":"response.failed","error":{"type":"invalid_request_error","code":"usage_limit_reached","message":"Usage limit reached"}}`,
			msg:     "Usage limit reached",
			want:    false,
		},
		{
			name:    "model_not_found_with_invalid_request_type_stays_non_client",
			payload: `{"type":"error","error":{"type":"invalid_request_error","code":"model_not_found","message":"The model does not exist"}}`,
			msg:     "The model does not exist",
			want:    false,
		},
		{
			name:    "explicit_500_status_with_invalid_request_type_stays_non_client",
			payload: `{"type":"error","status":500,"error":{"type":"invalid_request_error","message":"internal error"}}`,
			msg:     "internal error",
			want:    false,
		},
		{
			name:    "explicit_402_status_with_invalid_request_type_stays_non_client",
			payload: `{"type":"error","status":402,"error":{"type":"invalid_request_error","message":"payment required"}}`,
			msg:     "payment required",
			want:    false,
		},
		{
			name:    "explicit_404_status_with_invalid_request_type_stays_non_client",
			payload: `{"type":"error","status":404,"error":{"type":"invalid_request_error","message":"not found"}}`,
			msg:     "not found",
			want:    false,
		},
		{
			name:    "unauthorized_message_under_invalid_request_type_stays_non_client",
			payload: `{"type":"error","error":{"type":"invalid_request_error","message":"Unauthorized: token expired"}}`,
			msg:     "Unauthorized: token expired",
			want:    false,
		},
		{
			name:    "retryable_temporary_error_with_status_400_stays_non_client",
			payload: `{"type":"error","status":400,"error":{"message":"Temporary upstream error, please try again"}}`,
			msg:     "Temporary upstream error, please try again",
			want:    false,
		},
		{
			name:    "server_error_code_with_status_400_stays_non_client",
			payload: `{"type":"error","status":400,"error":{"code":"server_error","message":"something went wrong"}}`,
			msg:     "something went wrong",
			want:    false,
		},
		{
			name:    "json_object_validation_is_client_error",
			payload: `{"type":"error","error":{"type":"invalid_request_error","message":"Response input messages must contain the word 'json' in some form to use 'text.format' of type 'json_object'."}}`,
			msg:     "Response input messages must contain the word 'json' in some form to use 'text.format' of type 'json_object'.",
			want:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, isOpenAIStreamDeterministicClientError([]byte(tc.payload), tc.msg))
		})
	}

	// Retryable bare error with status=400 must keep failing over.
	retryable400 := []byte(`{"type":"error","status":400,"error":{"message":"Temporary upstream error, please try again"}}`)
	require.True(t, openAIStreamErrorEventShouldFailover(retryable400, "Temporary upstream error, please try again"))
}

func TestOpenAICompatNonStreaming_DeterministicClientFailedResponseReturns400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	payloadCases := []struct {
		name       string
		ssePayload string
	}{
		{
			name: "response_failed_with_code",
			ssePayload: strings.Join([]string{
				`event: response.failed`,
				`data: {"type":"response.failed","response":{"id":"resp_json_err","object":"response","model":"gpt-5.4","status":"failed","output":[],"error":{"code":"invalid_prompt","message":"Response input messages must contain the word 'json' in some form to use 'text.format' of type 'json_object'."}}}`,
				"",
				`data: [DONE]`,
				"",
			}, "\n"),
		},
		{
			name: "bare_error_with_nested_invalid_request_type",
			ssePayload: strings.Join([]string{
				`event: error`,
				`data: {"type":"error","error":{"type":"invalid_request_error","message":"Response input messages must contain the word 'json' in some form to use 'text.format' of type 'json_object'."}}`,
				"",
				`data: [DONE]`,
				"",
			}, "\n"),
		},
	}

	oauthAccount := func() *domain.Account {
		return &domain.Account{
			ID:          21,
			Name:        "openai-oauth-test",
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeOAuth,
			Status:      domain.StatusActive,
			Schedulable: true,
			Credentials: map[string]any{"access_token": "tok-test"},
		}
	}

	for _, pc := range payloadCases {
		for _, stream := range []bool{false, true} {
			mode := "non_streaming"
			if stream {
				mode = "streaming"
			}
			t.Run("chat_completions/"+pc.name+"/"+mode, func(t *testing.T) {
				streamFlag := "false"
				if stream {
					streamFlag = "true"
				}
				body := []byte(`{"model":"gpt-5.4","messages":[{"role":"user","content":"hello"}],"response_format":{"type":"json_object"},"stream":` + streamFlag + `}`)
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(string(body)))
				c.Request.Header.Set("Content-Type", "application/json")

				svc := &OpenAIGatewayService{
					cfg: &config.Config{},
					httpUpstream: &testutil.HttpUpstreamRecorder{Resp: &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
						Body:       io.NopCloser(strings.NewReader(pc.ssePayload)),
					}},
				}
				_, err := svc.ForwardAsChatCompletions(c.Request.Context(), c, oauthAccount(), body, "", "")
				require.Error(t, err)
				var failoverErr *domain.UpstreamFailoverError
				require.False(t, errors.As(err, &failoverErr))
				require.Equal(t, http.StatusBadRequest, rec.Code)
				require.True(t, ops.IsClientRequestError(c))
				require.Equal(t, "invalid_request_error", gjson.Get(rec.Body.String(), "error.type").String())
				require.Contains(t, gjson.Get(rec.Body.String(), "error.message").String(), "json_object")
			})

			t.Run("anthropic_messages/"+pc.name+"/"+mode, func(t *testing.T) {
				streamFlag := "false"
				if stream {
					streamFlag = "true"
				}
				body := []byte(`{"model":"gpt-5.4","max_tokens":32,"messages":[{"role":"user","content":"hello"}],"stream":` + streamFlag + `}`)
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(body)))
				c.Request.Header.Set("Content-Type", "application/json")

				svc := &OpenAIGatewayService{
					cfg: &config.Config{},
					httpUpstream: &testutil.HttpUpstreamRecorder{Resp: &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
						Body:       io.NopCloser(strings.NewReader(pc.ssePayload)),
					}},
				}
				_, err := svc.ForwardAsAnthropic(c.Request.Context(), c, oauthAccount(), body, "", "")
				require.Error(t, err)
				var failoverErr *domain.UpstreamFailoverError
				require.False(t, errors.As(err, &failoverErr))
				require.Equal(t, http.StatusBadRequest, rec.Code)
				require.True(t, ops.IsClientRequestError(c))
				require.Equal(t, "invalid_request_error", gjson.Get(rec.Body.String(), "error.type").String())
				require.Contains(t, gjson.Get(rec.Body.String(), "error.message").String(), "json_object")
			})
		}
	}
}
