package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/model"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const openAIInvalidFunctionParametersBody = `{"error":{` +
	`"message":"Invalid schema for function 'automation_update': schema must be an object.",` +
	`"type":"invalid_request_error",` +
	`"param":"input[8].tools[1].tools[2].parameters",` +
	`"code":"invalid_function_parameters"}}`

func newOpenAIUpstreamErrorTestContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	return c, recorder
}

func newOpenAIUpstreamErrorResponse(statusCode int, body string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func newOpenAIUpstreamErrorTestAccount() *domain.Account {
	return &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Name: "acct"}
}

func TestHandleErrorResponseDeterministic400PreservesClientError(t *testing.T) {
	c, recorder := newOpenAIUpstreamErrorTestContext(t)
	svc := &OpenAIGatewayService{cfg: &config.Config{}}

	_, err := svc.HandleErrorResponse(
		context.Background(),
		newOpenAIUpstreamErrorResponse(http.StatusBadRequest, openAIInvalidFunctionParametersBody),
		c,
		newOpenAIUpstreamErrorTestAccount(),
		nil,
	)

	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	body := recorder.Body.String()
	require.Equal(t, "invalid_request_error", gjson.Get(body, "error.type").String())
	require.Equal(t, "invalid_function_parameters", gjson.Get(body, "error.code").String())
	require.Equal(t, "input[8].tools[1].tools[2].parameters", gjson.Get(body, "error.param").String())
	require.Contains(t, gjson.Get(body, "error.message").String(), "automation_update")
	require.NotContains(t, body, "Upstream request failed")

	var failoverErr *domain.UpstreamFailoverError
	require.False(t, errors.As(err, &failoverErr))
}

func TestHandleErrorResponseDeterministic400Fallbacks(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{
			name:        "message only",
			body:        `{"error":{"message":"Invalid 'input': expected an array."}}`,
			wantMessage: "Invalid 'input': expected an array.",
		},
		{
			name:        "non JSON",
			body:        `<html><body>400 Bad Request</body></html>`,
			wantMessage: gatewayprotocol.OpenAIUpstreamClientErrorFallbackMessage,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, recorder := newOpenAIUpstreamErrorTestContext(t)
			svc := &OpenAIGatewayService{cfg: &config.Config{}}

			_, err := svc.HandleErrorResponse(
				context.Background(),
				newOpenAIUpstreamErrorResponse(http.StatusBadRequest, tt.body),
				c,
				newOpenAIUpstreamErrorTestAccount(),
				nil,
			)

			require.Error(t, err)
			require.Equal(t, http.StatusBadRequest, recorder.Code)
			responseBody := recorder.Body.String()
			require.Equal(t, "invalid_request_error", gjson.Get(responseBody, "error.type").String())
			require.Equal(t, tt.wantMessage, gjson.Get(responseBody, "error.message").String())
			require.False(t, gjson.Get(responseBody, "error.code").Exists())
			require.False(t, gjson.Get(responseBody, "error.param").Exists())
		})
	}
}

func TestHandleErrorResponseDeterministic400PreservesResponsesErrorEnvelope(t *testing.T) {
	c, recorder := newOpenAIUpstreamErrorTestContext(t)
	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	body := `{"response":{"error":{"type":"invalid_request_error","code":"invalid_encrypted_content","param":"input","message":"encrypted content is invalid"}}}`

	_, err := svc.HandleErrorResponse(
		context.Background(),
		newOpenAIUpstreamErrorResponse(http.StatusBadRequest, body),
		c,
		newOpenAIUpstreamErrorTestAccount(),
		nil,
	)

	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	responseBody := recorder.Body.String()
	require.Equal(t, "invalid_request_error", gjson.Get(responseBody, "error.type").String())
	require.Equal(t, "invalid_encrypted_content", gjson.Get(responseBody, "error.code").String())
	require.Equal(t, "input", gjson.Get(responseBody, "error.param").String())
	require.Equal(t, "encrypted content is invalid", gjson.Get(responseBody, "error.message").String())
}

func TestHandleErrorResponseNonDeterministicStatusesRemainGeneric(t *testing.T) {
	tests := []struct {
		status      int
		wantStatus  int
		wantType    string
		wantMessage string
	}{
		{status: http.StatusNotFound, wantStatus: http.StatusBadGateway, wantType: "upstream_error", wantMessage: "Upstream request failed"},
		{status: http.StatusUnprocessableEntity, wantStatus: http.StatusBadGateway, wantType: "upstream_error", wantMessage: "Upstream request failed"},
		{status: http.StatusUnauthorized, wantStatus: http.StatusBadGateway, wantType: "upstream_error", wantMessage: "Upstream authentication failed, please contact administrator"},
		{status: http.StatusTooManyRequests, wantStatus: http.StatusTooManyRequests, wantType: "rate_limit_error", wantMessage: "Upstream rate limit exceeded, please retry later"},
	}

	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			c, recorder := newOpenAIUpstreamErrorTestContext(t)
			svc := &OpenAIGatewayService{cfg: &config.Config{}}

			_, err := svc.HandleErrorResponse(
				context.Background(),
				newOpenAIUpstreamErrorResponse(tt.status, `{"error":{"message":"upstream detail"}}`),
				c,
				newOpenAIUpstreamErrorTestAccount(),
				nil,
			)

			require.Error(t, err)
			require.Equal(t, tt.wantStatus, recorder.Code)
			require.Equal(t, tt.wantType, gjson.Get(recorder.Body.String(), "error.type").String())
			require.Equal(t, tt.wantMessage, gjson.Get(recorder.Body.String(), "error.message").String())
		})
	}
}

func TestHandleErrorResponsePassthroughRulePrecedesDeterministic400(t *testing.T) {
	c, recorder := newOpenAIUpstreamErrorTestContext(t)
	ruleSvc := &errorpolicy.ErrorPassthroughService{}
	ruleSvc.SetLocalCache([]*model.ErrorPassthroughRule{
		testutil.NewNonFailoverPassthroughRule(http.StatusBadRequest, "automation_update", http.StatusTeapot, "custom message"),
	})
	errorpolicy.BindErrorPassthroughService(c, ruleSvc)
	svc := &OpenAIGatewayService{cfg: &config.Config{}}

	_, err := svc.HandleErrorResponse(
		context.Background(),
		newOpenAIUpstreamErrorResponse(http.StatusBadRequest, openAIInvalidFunctionParametersBody),
		c,
		newOpenAIUpstreamErrorTestAccount(),
		nil,
	)

	require.Error(t, err)
	require.Equal(t, http.StatusTeapot, recorder.Code)
	require.Equal(t, "custom message", gjson.Get(recorder.Body.String(), "error.message").String())
}

func TestWriteOpenAIUpstreamClientErrorUsesSanitizedMessage(t *testing.T) {
	c, recorder := newOpenAIUpstreamErrorTestContext(t)

	writeOpenAIUpstreamClientError(
		c,
		http.StatusBadRequest,
		[]byte(`{"error":{"message":"failed for key=secret123"}}`),
		"failed for key=***",
	)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Equal(t, "failed for key=***", gjson.Get(recorder.Body.String(), "error.message").String())
	require.NotContains(t, recorder.Body.String(), "secret123")
}

func TestHandleAnthropicErrorResponse_PublicBadRequestCode(t *testing.T) {
	const message = "[code=upstream_error] The request could not be completed."
	for _, tc := range []struct {
		name  string
		field string
		want  string
	}{
		{"upstream failure", `"code":"upstream_error",`, "upstream_error"},
		{"parameter error", `"code":"unsupported_parameter",`, "unsupported_parameter"},
		{"invalid tool schema", `"code":"invalid_function_parameters",`, "invalid_function_parameters"},
		{"message prefix only", "", ""},
		{"empty", `"code":"",`, ""},
		{"blank", `"code":"   ",`, ""},
		{"null", `"code":null,`, ""},
		{"number", `"code":123,`, ""},
		{"object", `"code":{"value":"upstream_error"},`, ""},
		{"internal identifier", `"code":"internal_request_123",`, ""},
		{"free text", `"code":"upstream_error: more details",`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := newOpenAIUpstreamErrorTestContext(t)
			c.Request.URL.Path = "/v1/messages"
			svc := &OpenAIGatewayService{cfg: &config.Config{}}
			account := newOpenAIUpstreamErrorTestAccount()
			resp := newOpenAIUpstreamErrorResponse(http.StatusBadRequest,
				`{"error":{`+tc.field+`"message":"`+message+`","param":"private.field"},"detail":"internal"}`)
			body, msg := svc.readOpenAIUpstreamError(resp)
			require.Nil(t, svc.failoverOpenAIUpstreamHTTPError(c.Request.Context(), c, account, resp, body, msg, "test-model"))

			_, err := svc.handleAnthropicErrorResponse(resp, c, account, "test-model")
			require.Error(t, err)
			require.Equal(t, http.StatusBadRequest, rec.Code)
			want := gin.H{"type": "invalid_request_error", "message": message}
			if tc.want != "" {
				want["code"] = tc.want
			}
			var result gin.H
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
			require.Equal(t, gin.H{"type": "error", "error": map[string]any(want)}, result)
		})
	}
}

func TestHandleAnthropicErrorResponse_BadRequestRuleStillWins(t *testing.T) {
	c, rec := newOpenAIUpstreamErrorTestContext(t)
	c.Request.URL.Path = "/v1/messages"
	rules := &errorpolicy.ErrorPassthroughService{}
	rules.SetLocalCache([]*model.ErrorPassthroughRule{
		testutil.NewNonFailoverPassthroughRule(http.StatusBadRequest, "rejected", http.StatusUnprocessableEntity, "Try a different input"),
	})
	errorpolicy.BindErrorPassthroughService(c, rules)
	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	resp := newOpenAIUpstreamErrorResponse(http.StatusBadRequest, `{"error":{"message":"rejected","code":"upstream_error"}}`)

	_, err := svc.handleAnthropicErrorResponse(resp, c, newOpenAIUpstreamErrorTestAccount())
	require.Error(t, err)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	require.JSONEq(t, `{"type":"error","error":{"type":"upstream_error","message":"Try a different input"}}`, rec.Body.String())
}

func TestHandleAnthropicErrorResponse_CodeScope(t *testing.T) {
	const body = `{"error":{"message":"rejected","code":"upstream_error"}}`
	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	t.Run("other status", func(t *testing.T) {
		c, rec := newOpenAIUpstreamErrorTestContext(t)
		c.Request.URL.Path = "/v1/messages"
		_, err := svc.handleAnthropicErrorResponse(newOpenAIUpstreamErrorResponse(http.StatusUnprocessableEntity, body), c, newOpenAIUpstreamErrorTestAccount())
		require.Error(t, err)
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		require.JSONEq(t, `{"type":"error","error":{"type":"api_error","message":"rejected"}}`, rec.Body.String())
	})
	t.Run("committed stream", func(t *testing.T) {
		c, rec := newOpenAIUpstreamErrorTestContext(t)
		c.Request.URL.Path = "/v1/messages"
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		c.Writer.WriteHeaderNow()
		_, err := svc.handleAnthropicErrorResponse(newOpenAIUpstreamErrorResponse(http.StatusBadRequest, body), c, newOpenAIUpstreamErrorTestAccount())
		require.Error(t, err)
		require.Equal(t, http.StatusOK, rec.Code)
		require.True(t, strings.HasPrefix(rec.Body.String(), "event:error\ndata:"))
		require.JSONEq(t, `{"type":"error","error":{"type":"invalid_request_error","message":"rejected"}}`, strings.TrimPrefix(rec.Body.String(), "event:error\ndata:"))
	})
	t.Run("chat completions", func(t *testing.T) {
		c, rec := newOpenAIUpstreamErrorTestContext(t)
		c.Request.URL.Path = "/v1/chat/completions"
		_, err := svc.handleChatCompletionsErrorResponse(newOpenAIUpstreamErrorResponse(http.StatusBadRequest, body), c, newOpenAIUpstreamErrorTestAccount())
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.JSONEq(t, `{"error":{"type":"invalid_request_error","message":"rejected"}}`, rec.Body.String())
	})
}
