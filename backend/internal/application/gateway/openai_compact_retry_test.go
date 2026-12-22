//go:build unit

package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCompactFallbackForwardPlatformAndStatus(t *testing.T) {
	const request = `{"model":"deepseek-v4-flash","stream":false,"instructions":"compact-test","input":[{"type":"message","role":"user","content":"hello"},{"type":"compaction_trigger"}]}`
	const unsupported = `{"error":{"code":"model_not_supported","message":"The requested model is not supported"}}`
	for _, tc := range []struct {
		name            string
		status          int
		body            string
		declared, retry bool
	}{
		{"no implicit cross-platform retry", 400, unsupported, false, false},
		{"declared model", 400, unsupported, true, true},
		{"plain 404", 404, `{"error":{"message":"Model not found"}}`, true, true},
		{"unsupported feature", 400, `{"error":{"message":"Model output is not supported"}}`, true, false},
		{"permission", 403, `{"error":{"code":"model_not_found"}}`, true, false},
		{"rate limit", 429, `{"error":{"code":"model_not_available"}}`, true, false},
		{"unrelated failure", 500, `{"error":{"type":"invalid_model"}}`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(request))
			MarkOpenAINativeCompactionV2(c)
			account := &domain.Account{ID: 7, Platform: domain.PlatformDeepseek, Type: domain.AccountTypeAPIKey, Concurrency: 1, Status: domain.StatusActive, Schedulable: true,
				Credentials: map[string]any{"api_key": "fixture", "api_protocol": domain.APIProtocolResponses}}
			if tc.declared {
				account.Credentials["model_mapping"] = map[string]any{"deepseek-v4-flash": "deepseek-v4-flash", "gpt-5.4": "deepseek-v4-pro"}
			}
			response := func(status int, raw string) *http.Response {
				return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(raw))}
			}
			upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
				response(tc.status, tc.body), response(200, `{"id":"chatcmpl_compact","object":"chat.completion","model":"deepseek-v4-pro","choices":[{"message":{"role":"assistant","content":"summary"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`),
			}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			svc.cfg.Gateway.OpenAICompactModel = "gpt-5.4"
			result, err := svc.Forward(context.Background(), c, account, []byte(request))
			require.NotEmpty(t, upstream.Bodies)
			require.Equal(t, "deepseek-v4-flash", gjson.GetBytes(upstream.Bodies[0], "model").String())
			if !tc.retry {
				require.Len(t, upstream.Bodies, 1)
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, upstream.Bodies, 2)
			require.Equal(t, "deepseek-v4-pro", gjson.GetBytes(upstream.Bodies[1], "model").String())
			require.Contains(t, upstream.LastReq.URL.Path, "/chat/completions")
			require.JSONEq(t, gjson.GetBytes(upstream.Bodies[0], "messages").Raw, gjson.GetBytes(upstream.Bodies[1], "messages").Raw)
			require.Equal(t, "compaction", gjson.Get(rec.Body.String(), "output.0.type").String())
			require.Equal(t, "summary", gjson.Get(rec.Body.String(), "output.0.encrypted_content").String())
			require.Equal(t, 2, result.Usage.OutputTokens)
			require.Equal(t, "deepseek-v4-pro", result.UpstreamModel)
			require.Equal(t, "deepseek-v4-flash", result.BillingModel)
		})
	}
}

func TestCompactFallbackNeverInferredFromResponseInput(t *testing.T) {
	s := &OpenAIGatewayService{}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	require.NoError(t, s.newOpenAICompactFallbackSignal(c, []byte(`{"type":"response.failed","input":[{"type":"compaction_trigger"}],"response":{"error":{"code":"invalid_model"}}}`), ""))
}

func TestCompactFallbackNativeAndPassthrough(t *testing.T) {
	const request = `{"model":"gpt-5.3","stream":true,"input":[{"type":"message","role":"user","content":"hello"},{"type":"compaction_trigger"}]}`
	const modelError = `{"error":{"code":"model_not_found","message":"Model not found"}}`
	const failed = "data: " + `{"type":"response.failed","response":{"model":"gpt-5.3","status":"failed","error":{"code":"model_not_found","message":"Model not found"}}}` + "\n\n"
	const complete = "data: " + `{"type":"response.completed","response":{"id":"resp_compact","status":"completed","model":"gpt-5.4","output":[{"type":"compaction","encrypted_content":"summary"}],"usage":{"input_tokens":8,"output_tokens":2}}}` + "\n\n"
	for _, mode := range []string{"standard", "passthrough"} {
		for _, tc := range []struct {
			name   string
			status int
			raw    string
			retry  bool
		}{
			{"unsupported", 400, modelError, true},
			{"stream", 200, failed, true},
			{"permission", 403, modelError, false},
			{"rate limit", 429, modelError, false},
			{"server", 500, modelError, false},
			{"usage", 200, strings.Replace(failed, `"status":"failed"`, `"status":"failed","usage":{"input_tokens":23}`, 1), false},
			{"output", 200, "data: " + `{"type":"response.output_text.delta","delta":"already sent"}` + "\n\n" + failed, false},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(request))
				MarkOpenAINativeCompactionV2(c)
				account := &domain.Account{ID: 8, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Concurrency: 1, Credentials: map[string]any{"api_key": "fixture"}, Extra: map[string]any{"openai_passthrough": mode == "passthrough"}}
				content := "application/json"
				if tc.status == 200 {
					content = "text/event-stream"
				}
				upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
					{StatusCode: tc.status, Header: http.Header{"Content-Type": {content}}, Body: io.NopCloser(strings.NewReader(tc.raw))},
					{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(complete))},
				}}
				svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
				svc.cfg.Gateway.OpenAICompactModel = "gpt-5.4"
				result, err := svc.Forward(t.Context(), c, account, []byte(request))
				if !tc.retry {
					require.Len(t, upstream.Bodies, 1)
					require.Error(t, err)
					return
				}
				require.NoError(t, err)
				require.Len(t, upstream.Bodies, 2)
				require.Equal(t, "gpt-5.4", gjson.GetBytes(upstream.Bodies[1], "model").String())
				require.True(t, HasCompactionTriggerInInput(upstream.Bodies[1]))
				require.Equal(t, "gpt-5.4", result.UpstreamModel)
				if mode == "passthrough" {
					require.Equal(t, "gpt-5.4", result.UpstreamResponseModel)
					require.False(t, result.UpstreamResponseModelConflict)
					require.Equal(t, "gpt-5.4", c.GetString("ops_upstream_model"))
				}
				require.Equal(t, 2, result.Usage.OutputTokens)
				require.NotContains(t, rec.Body.String(), "model_not_found")
			})
		}
	}
}
