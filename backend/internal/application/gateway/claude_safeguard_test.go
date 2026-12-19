package gateway

import (
	"context"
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
)

func TestGatewayServiceHandleErrorResponse_MarksClaudeSafeguard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	svc := &GatewayService{}
	account := &domain.Account{ID: 1, Name: "claude-oauth-1", Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth}
	resp := &http.Response{
		StatusCode: http.StatusBadRequest,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body: io.NopCloser(strings.NewReader(
			`{"type":"error","error":{"type":"invalid_request_error","message":"Claude Code is unable to respond to this request, which appears to violate our Usage Policy (https://www.anthropic.com/legal/aup). This request triggered cyber-related safeguards."}}`,
		)),
	}

	_, err := svc.HandleErrorResponse(context.Background(), resp, c, account, "claude-opus-4-6")
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	mark := GetOpsCyberPolicy(c)
	require.NotNil(t, mark)
	require.Equal(t, domain.ContentModerationActionClaudeSafeguard, mark.EffectiveAction())
	require.Equal(t, "claude_safeguard:cyber", mark.EffectiveCategory())
	require.Equal(t, domain.PlatformAnthropic, mark.EffectiveProvider(""))
}

func TestOpenAIGatewayErrorHandlers_IsolateOrdinaryOpenAISafetyFromClaudeSafeguard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &OpenAIGatewayService{}
	openAIAccount := &domain.Account{ID: 10, Name: "oai-key", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}

	cases := []struct {
		name         string
		payload      string
		wantCategory string
	}{
		{
			name:         "content_policy_violation_code_with_violates_usage_policy",
			payload:      `{"error":{"type":"invalid_request_error","code":"content_policy_violation","message":"Your request violates our usage policy."}}`,
			wantCategory: "openai_safety:content_policy",
		},
		{
			name:         "azure_content_filter_code",
			payload:      `{"error":{"type":"invalid_request_error","code":"content_filter","message":"The response was filtered due to the prompt triggering Azure OpenAI's content management policy."}}`,
			wantCategory: "openai_safety:content_filter",
		},
		{
			name:         "usage_policy_message_without_code",
			payload:      `{"error":{"type":"invalid_request_error","message":"Your request was rejected by the safety system because it violates our usage policy."}}`,
			wantCategory: "openai_safety",
		},
	}

	for _, tc := range cases {
		t.Run("responses_"+tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			resp := &http.Response{
				StatusCode: http.StatusBadRequest,
				Header:     http.Header{"Content-Type": []string{"application/json"}, "X-Request-Id": []string{"req_oai_400"}},
				Body:       io.NopCloser(strings.NewReader(tc.payload)),
			}
			_, err := svc.HandleErrorResponse(context.Background(), resp, c, openAIAccount, nil, "gpt-5.4")
			require.Error(t, err)
			require.Nil(t, GetOpsCyberPolicy(c), "ordinary OpenAI safety error must not trigger cyber/claude_safeguard penalties")
			safetyMark := gatewayprotocol.GetOpsOpenAISafety(c)
			require.NotNil(t, safetyMark)
			require.Equal(t, tc.wantCategory, safetyMark.Category)
		})

		t.Run("compat_"+tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			resp := &http.Response{
				StatusCode: http.StatusBadRequest,
				Header:     http.Header{"Content-Type": []string{"application/json"}, "X-Request-Id": []string{"req_oai_cc_400"}},
				Body:       io.NopCloser(strings.NewReader(tc.payload)),
			}
			_, err := svc.handleCompatErrorResponse(resp, c, openAIAccount, writeChatCompletionsError, "gpt-5.4")
			require.Error(t, err)
			require.Nil(t, GetOpsCyberPolicy(c), "ordinary OpenAI compat safety error must not trigger cyber/claude_safeguard penalties")
			safetyMark := gatewayprotocol.GetOpsOpenAISafety(c)
			require.NotNil(t, safetyMark)
			require.Equal(t, tc.wantCategory, safetyMark.Category)
		})
	}

	t.Run("claude_model_on_compat_relay_still_marks_claude_safeguard", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		relayAccount := &domain.Account{ID: 11, Name: "cmd-relay", Platform: domain.PlatformCommandCode, Type: domain.AccountTypeAPIKey}
		resp := &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(
				`{"error":{"type":"invalid_request_error","message":"This request triggered cyber-related safeguards (https://www.anthropic.com/legal/aup)."}}`,
			)),
		}
		_, err := svc.handleCompatErrorResponse(resp, c, relayAccount, writeChatCompletionsError, "claude-opus-4-6")
		require.Error(t, err)
		mark := GetOpsCyberPolicy(c)
		require.NotNil(t, mark)
		require.Equal(t, domain.ContentModerationActionClaudeSafeguard, mark.EffectiveAction())
		require.Equal(t, domain.PlatformCommandCode, mark.EffectiveProvider(relayAccount.Platform))
		require.Nil(t, gatewayprotocol.GetOpsOpenAISafety(c))
	})
}

func TestGatewayCompatErrorWriters_EmitSSEFramesWhenStreamAlreadyCommitted(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("chat_completions_error_writer_after_keepalive", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		c.Writer.WriteHeader(http.StatusOK)
		_, _ = c.Writer.Write([]byte(": keepalive\n\n"))

		writeGatewayCCError(c, http.StatusBadRequest, "invalid_request_error", "Output blocked by content filtering policy")

		require.Equal(t, http.StatusOK, rec.Code)
		out := rec.Body.String()
		require.Contains(t, out, "data: {")
		require.Contains(t, out, `"invalid_request_error"`)
		require.Contains(t, out, "Output blocked by content filtering policy")
	})

	t.Run("responses_error_writer_after_keepalive", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		c.Writer.WriteHeader(http.StatusOK)
		_, _ = c.Writer.Write([]byte(": keepalive\n\n"))

		writeResponsesError(c, http.StatusBadRequest, "invalid_request_error", "Request blocked by safeguards")

		require.Equal(t, http.StatusOK, rec.Code)
		out := rec.Body.String()
		require.Contains(t, out, "event: response.failed\ndata: {")
		require.Contains(t, out, `"invalid_request_error"`)
		require.Contains(t, out, "Request blocked by safeguards")
	})
}

func TestOpenAIGatewayErrorOrdering_Passthrough403AndBedrock500(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &OpenAIGatewayService{cfg: &config.Config{}}

	t.Run("passthrough_rule_wins_response_but_still_marks_openai_safety", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

		ruleSvc := &errorpolicy.ErrorPassthroughService{}
		ruleSvc.SetLocalCache([]*model.ErrorPassthroughRule{
			testutil.NewNonFailoverPassthroughRule(http.StatusBadRequest, "violating our usage policy", http.StatusTeapot, "自定义拦截提示"),
		})
		errorpolicy.BindErrorPassthroughService(c, ruleSvc)

		openAIAccount := &domain.Account{ID: 10, Name: "oai-key", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
		resp := &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{"Content-Type": []string{"application/json"}, "X-Request-Id": []string{"req_pt_1"}},
			Body: io.NopCloser(strings.NewReader(
				`{"error":{"type":"invalid_request_error","code":"invalid_prompt","message":"Your prompt was flagged as potentially violating our usage policy."}}`,
			)),
		}
		_, err := svc.HandleErrorResponse(context.Background(), resp, c, openAIAccount, nil, "gpt-5.4")
		require.Error(t, err)
		require.Equal(t, http.StatusTeapot, rec.Code)
		require.Contains(t, rec.Body.String(), "自定义拦截提示")
		safety := gatewayprotocol.GetOpsOpenAISafety(c)
		require.NotNil(t, safety)
		require.Equal(t, "openai_safety:invalid_prompt", safety.Category)
	})

	t.Run("claude_safeguard_403_and_bedrock_500_bypass_failover_and_mark_safeguard", func(t *testing.T) {
		relayAccount := &domain.Account{ID: 12, Name: "claude-relay", Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey}
		payload403 := []byte(`{"type":"error","error":{"type":"permission_error","message":"This request triggered cyber-related safeguards (https://www.anthropic.com/legal/aup)."}}`)
		require.False(t, svc.shouldFailoverOpenAIUpstreamResponse(http.StatusForbidden, "triggered cyber-related safeguards", payload403))

		rec403 := httptest.NewRecorder()
		c403, _ := gin.CreateTestContext(rec403)
		c403.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		resp403 := &http.Response{
			StatusCode: http.StatusForbidden,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(string(payload403))),
		}
		require.Nil(t, svc.failoverOpenAIUpstreamHTTPError(context.Background(), c403, relayAccount, resp403, payload403, "triggered cyber-related safeguards", "claude-opus-4-6"))

		resp403.Body = io.NopCloser(strings.NewReader(string(payload403)))
		_, err := svc.handleCompatErrorResponse(resp403, c403, relayAccount, writeChatCompletionsError, "claude-opus-4-6")
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, rec403.Code)
		require.Contains(t, rec403.Body.String(), "invalid_request_error")
		mark403 := GetOpsCyberPolicy(c403)
		require.NotNil(t, mark403)
		require.Equal(t, "claude_safeguard:cyber", mark403.EffectiveCategory())

		bedrockPayload := []byte(`{"message":"Output blocked by content filtering policy"}`)
		require.False(t, svc.shouldFailoverOpenAIUpstreamResponse(http.StatusInternalServerError, "Output blocked by content filtering policy", bedrockPayload))
		rec500 := httptest.NewRecorder()
		c500, _ := gin.CreateTestContext(rec500)
		c500.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		resp500 := &http.Response{
			StatusCode: http.StatusInternalServerError,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(string(bedrockPayload))),
		}
		_, err = svc.handleCompatErrorResponse(resp500, c500, relayAccount, writeChatCompletionsError, "claude-opus-4-6")
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, rec500.Code)
		mark500 := GetOpsCyberPolicy(c500)
		require.NotNil(t, mark500)
		require.Equal(t, "claude_safeguard:content_filter", mark500.EffectiveCategory())
	})
}
