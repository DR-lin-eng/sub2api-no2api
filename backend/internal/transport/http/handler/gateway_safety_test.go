package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/content"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestWriteCyberSessionBlockedResponse_EmitsSSEWhenStreamAlreadyCommitted(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("responses_committed_sse", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		c.Writer.WriteHeader(http.StatusOK)
		_, _ = c.Writer.Write([]byte(": ping\n\n"))

		writeCyberSessionBlockedResponse(c, cyberBlockFormatResponses)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Contains(t, rec.Body.String(), "event: response.failed\ndata: {")
		require.Contains(t, rec.Body.String(), "session_blocked_by_cyber_policy")
	})

	t.Run("anthropic_committed_sse", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		c.Writer.WriteHeader(http.StatusOK)
		_, _ = c.Writer.Write([]byte(": ping\n\n"))

		writeCyberSessionBlockedResponse(c, cyberBlockFormatAnthropic)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Contains(t, rec.Body.String(), "event:error")
		require.Contains(t, rec.Body.String(), "permission_error")
	})

	t.Run("chat_completions_committed_sse", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		c.Writer.WriteHeader(http.StatusOK)
		_, _ = c.Writer.Write([]byte(": ping\n\n"))

		writeCyberSessionBlockedResponse(c, cyberBlockFormatChat)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Contains(t, rec.Body.String(), "data: {")
		require.Contains(t, rec.Body.String(), "session_blocked_by_cyber_policy")
	})
}

func TestGatewaySafeguardAuditAndPartialUsage(t *testing.T) {
	repo := &testutil.ContentModerationTestRepo{}
	cm := content.NewContentModerationService(&testutil.ContentModerationTestSettingRepo{Values: map[string]string{domain.SettingKeyRiskControlEnabled: "true"}}, repo, nil, nil, nil, nil, nil)
	t.Cleanup(cm.Stop)
	h := &GatewayHandler{openAIHandler: &OpenAIGatewayHandler{contentModerationService: cm}}
	key := &domain.APIKey{ID: 8, UserID: 9, User: &domain.User{ID: 9}}
	account := &domain.Account{ID: 10, Platform: domain.PlatformAnthropic}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	c.Writer.Header().Set("X-Request-Id", "request-test")
	body := []byte(`{"messages":[{"role":"user","content":"check https://sample.example/info?token=sensitive123&lang=en"},{"role":"user","content":[{"type":"tool_result","content":"normal result"}]}]}`)
	msg := `{"type":"error","error":{"message":"This request triggered cyber-related safeguards. https://example.org/?token=upstreamSecret456"}}`
	require.True(t, gatewayprotocol.MarkClaudeSafeguardErrorForAccount(c, account, 200, []byte(msg), nil))
	partial := &domain.ForwardResult{Usage: domain.ClaudeUsage{InputTokens: 31, OutputTokens: 4, CacheReadInputTokens: 12}, Stream: true}
	record := func(result *domain.ForwardResult) *domain.ForwardResult {
		return h.recordGatewaySafety(c, key, account, nil, "claude-sonnet-4-6", body, appbilling.ChannelMappingResult{}, result, io.ErrUnexpectedEOF, true)
	}
	require.Same(t, partial, record(partial))
	require.Same(t, partial, record(partial))
	require.Equal(t, 31, partial.Usage.InputTokens)
	require.Equal(t, 12, partial.Usage.CacheReadInputTokens)
	logs := testutil.RequireContentModerationLogCount(t, repo, 1)
	require.Equal(t, domain.ContentModerationActionClaudeSafeguard, logs[0].Action)
	require.Contains(t, logs[0].InputExcerpt, "normal result")
	require.Contains(t, logs[0].InputExcerpt, "?token=[已脱敏]&lang=en")
	require.Contains(t, logs[0].Error, "upstream_usage=in:43,out:4")
	require.NotContains(t, logs[0].Error, "upstreamSecret456")
	entry := buildCyberPolicyOpsErrorEntry(cyberPolicyOpsErrorMeta{}, gatewayprotocol.GetOpsCyberPolicy(c))
	require.NotContains(t, entry.ErrorMessage+entry.ErrorBody, "upstreamSecret456")
	require.True(t, shouldSkipOpsErrorLogForCyber(c))

	clearCyberPolicyTurnState(c)
	require.False(t, shouldSkipOpsErrorLogForCyber(c))
	require.False(t, gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, 400, []byte(`{"error":{"code":"invalid_prompt"}}`), "req-test"))
	require.Nil(t, gatewayprotocol.GetOpsOpenAISafety(c))
	require.True(t, gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, 400, []byte(`{"error":{"code":"invalid_prompt","message":"Your prompt violates our usage policy."}}`), "req-test"))
	require.Nil(t, record(nil))
	require.Nil(t, record(nil))
	logs = testutil.RequireContentModerationLogCount(t, repo, 2)
	require.Equal(t, domain.ContentModerationModeRiskControlLogOnly, logs[1].Mode)
	require.Zero(t, logs[1].ViolationCount)
	require.Equal(t, "openai_safety:invalid_prompt", logs[1].HighestCategory)
	require.False(t, logs[1].AutoBanned)
	clearCyberPolicyTurnState(c)
	require.Nil(t, gatewayprotocol.GetOpsOpenAISafety(c))

	gatewayprotocol.MarkOpsCyberPolicy(c, gatewayprotocol.CyberPolicyMark{Code: "claude_safeguard", Action: domain.ContentModerationActionClaudeSafeguard, UpstreamStatus: 400})
	zero := record(nil)
	require.NotNil(t, zero)
	require.Equal(t, "request-test", zero.RequestID)
	require.False(t, zero.Usage.HasObservedTokens())
	clearCyberPolicyTurnState(c)
	c.Set(cyberSessionOpsRecordedKey, true)
	require.True(t, shouldSkipOpsErrorLogForCyber(c))
}

func TestOpenAISafetyPartialUsageIsSettledOnce(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	result := &domain.OpenAIForwardResult{Usage: domain.OpenAIUsage{InputTokens: 33, OutputTokens: 7}}
	require.False(t, settleMarkedOpenAIResult(c, result))
	gatewayprotocol.MarkOpsOpenAISafety(c, gatewayprotocol.OpenAISafetyMark{Code: "content_filter"})
	require.False(t, settleMarkedOpenAIResult(c, nil))
	require.True(t, settleMarkedOpenAIResult(c, result))
	require.False(t, settleMarkedOpenAIResult(c, &domain.OpenAIForwardResult{}))
	clearCyberPolicyTurnState(c)
	gatewayprotocol.MarkOpsCyberPolicy(c, gatewayprotocol.CyberPolicyMark{Action: domain.ContentModerationActionClaudeSafeguard})
	updateMarkedOpenAIUsage(c, result)
	require.Equal(t, 7, gatewayprotocol.GetOpsCyberPolicy(c).UpstreamOutTok)
	require.True(t, settleMarkedOpenAIResult(c, result))
	require.False(t, settleMarkedOpenAIResult(c, nil))
}
