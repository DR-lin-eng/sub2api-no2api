package protocol

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDetectClaudeSafeguardError_ExactRealPayloads(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		payload      string
		wantHit      bool
		wantCategory string
	}{
		{
			name:         "claude_code_cyber_safeguards_400",
			status:       http.StatusBadRequest,
			payload:      `{"type":"error","error":{"type":"invalid_request_error","message":"Claude Code is unable to respond to this request, which appears to violate our Usage Policy (https://www.anthropic.com/legal/aup). This request triggered cyber-related safeguards. To request an adjustment pursuant to our Cyber Verification Program based on how you use Claude, fill out https://claude.com/form/cyber-use-case?token=secret123"}}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:cyber",
		},
		{
			name:         "model_safeguards_flagged_400",
			status:       http.StatusBadRequest,
			payload:      `{"type":"error","error":{"type":"invalid_request_error","message":"Claude Opus 4.6's safeguards flagged this message. Our intentionally broad safeguards allow us to deliver more capabilities faster, but can sometimes flag legitimate cybersecurity work. Apply to the Cyber Verification Program to reduce these interruptions."}}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:cyber",
		},
		{
			name:         "anthropic_content_filtering_policy_400",
			status:       http.StatusBadRequest,
			payload:      `{"type":"error","error":{"type":"invalid_request_error","message":"Output blocked by content filtering policy"}}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:content_filter",
		},
		{
			name:         "bedrock_500_content_filtering_policy",
			status:       http.StatusInternalServerError,
			payload:      `{"message":"Output blocked by content filtering policy"}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:content_filter",
		},
		{
			name:         "sse_inband_error_event_200",
			status:       http.StatusOK,
			payload:      `{"type":"error","error":{"type":"invalid_request_error","message":"Output blocked by content filtering policy"}}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:content_filter",
		},
		{
			name:    "account_disabled_400_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"type":"error","error":{"type":"invalid_request_error","message":"Your organization has been disabled."}}`,
			wantHit: false,
		},
		{
			name:    "credit_balance_400_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the Anthropic API."}}`,
			wantHit: false,
		},
		{
			name:    "updated_consumer_terms_must_not_match",
			status:  http.StatusOK,
			payload: `{"type":"error","error":{"type":"invalid_request_error","message":"Updated consumer terms"}}`,
			wantHit: false,
		},
		{
			name:    "schema_validation_400_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"type":"error","error":{"type":"invalid_request_error","message":"Invalid schema for field messages"}}`,
			wantHit: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hit, cat, _ := DetectClaudeSafeguardError(tc.status, []byte(tc.payload))
			require.Equal(t, tc.wantHit, hit)
			if tc.wantHit {
				require.Equal(t, tc.wantCategory, cat)
			}
		})
	}
}

func TestDetectClaudeRefusalPayload_StreamAndNonStream(t *testing.T) {
	t.Run("message_delta_with_stop_details_cyber_and_credit_token_scrubbed", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		sseData := []byte(`{"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"type":"refusal","category":"cyber","explanation":"This request was declined because it could enable cyber harm.","fallback_credit_token":"tk_ref_01XFDUDY999999","recommended_model":"claude-sonnet-4-6"}},"usage":{"output_tokens":15}}`)

		usage := &domain.ClaudeUsage{InputTokens: 120, OutputTokens: 15}
		require.True(t, MarkClaudeRefusalPayload(c, domain.PlatformAnthropic, sseData, usage))

		mark := GetOpsCyberPolicy(c)
		require.NotNil(t, mark)
		require.Equal(t, domain.ContentModerationActionClaudeSafeguard, mark.EffectiveAction())
		require.Equal(t, "refusal:cyber", mark.EffectiveCategory())
		require.Equal(t, domain.PlatformAnthropic, mark.EffectiveProvider(""))
		require.Equal(t, "This request was declined because it could enable cyber harm.", mark.Message)
		require.Equal(t, http.StatusOK, mark.UpstreamStatus)
		require.Equal(t, 120, mark.UpstreamInTok)
		require.Equal(t, 15, mark.UpstreamOutTok)
		require.NotContains(t, mark.Body, "tk_ref_01XFDUDY999999")
	})

	t.Run("non_stream_refusal_without_stop_details_uses_text_content", func(t *testing.T) {
		payload := []byte(`{"id":"msg_01","type":"message","role":"assistant","stop_reason":"refusal","stop_details":null,"content":[{"type":"text","text":"I'm not able to help with that."}],"usage":{"input_tokens":10,"output_tokens":8}}`)
		hit, cat, msg := DetectClaudeRefusalPayload(payload)
		require.True(t, hit)
		require.Equal(t, "refusal", cat)
		require.Equal(t, "I'm not able to help with that.", msg)
	})

	t.Run("normal_end_turn_mentioning_word_refusal_must_not_match", func(t *testing.T) {
		payload := []byte(`{"id":"msg_02","type":"message","role":"assistant","stop_reason":"end_turn","content":[{"type":"text","text":"Let's discuss refusal handling in Go."}],"usage":{"input_tokens":10,"output_tokens":8}}`)
		hit, _, _ := DetectClaudeRefusalPayload(payload)
		require.False(t, hit)
	})
}

func TestDetectOpenAIUpstreamSafetyRefusal_OrdinaryModels(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		payload      string
		wantHit      bool
		wantCategory string
	}{
		{
			name:         "invalid_prompt_code_400",
			status:       http.StatusBadRequest,
			payload:      `{"error":{"message":"Invalid prompt: your prompt was flagged as potentially violating our usage policy.","type":"invalid_request_error","code":"invalid_prompt"}}`,
			wantHit:      true,
			wantCategory: "openai_safety:invalid_prompt",
		},
		{
			name:         "invalid_prompt_type_400",
			status:       http.StatusBadRequest,
			payload:      `{"error":{"type":"invalid_prompt","message":"Your prompt was flagged."}}`,
			wantHit:      true,
			wantCategory: "openai_safety:invalid_prompt",
		},
		{
			name:         "response_incomplete_content_filter",
			status:       http.StatusOK,
			payload:      `{"type":"response.incomplete","response":{"id":"resp_1","status":"incomplete","incomplete_details":{"reason":"content_filter"}}}`,
			wantHit:      true,
			wantCategory: "openai_safety:content_filter",
		},
		{
			name:         "chat_completions_finish_reason_content_filter",
			status:       http.StatusOK,
			payload:      `{"id":"chatcmpl-1","choices":[{"index":0,"message":{"role":"assistant","content":""},"finish_reason":"content_filter"}]}`,
			wantHit:      true,
			wantCategory: "openai_safety:content_filter",
		},
		{
			name:    "cyber_policy_excluded_from_openai_safety",
			status:  http.StatusBadRequest,
			payload: `{"error":{"code":"cyber_policy","message":"flagged"}}`,
			wantHit: false,
		},
		{
			name:    "invalid_prompt_cache_key_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"error":{"code":"invalid_prompt_cache_key","message":"bad cache key"}}`,
			wantHit: false,
		},
		{
			name:    "response_incomplete_max_output_tokens_must_not_match",
			status:  http.StatusOK,
			payload: `{"type":"response.incomplete","response":{"id":"resp_1","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}}}`,
			wantHit: false,
		},
		{
			name:    "param_validation_error_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"error":{"type":"invalid_request_error","param":"temperature","message":"invalid value"}}`,
			wantHit: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hit, _, _, cat, _ := DetectOpenAIUpstreamSafetyRefusal(tc.status, []byte(tc.payload))
			require.Equal(t, tc.wantHit, hit)
			if tc.wantHit {
				require.Equal(t, tc.wantCategory, cat)
			}
		})
	}
}

func TestNativeAnthropicScopingAndCategoryTruncation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("non_claude_cn_model_bare_refusal_falls_back_to_openai_safety", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		payload := []byte(`{"type":"message_delta","delta":{"stop_reason":"refusal"}}`)
		require.True(t, MarkNativeAnthropicRefusalOrSafety(c, domain.PlatformKimi, payload, &domain.ClaudeUsage{InputTokens: 10, OutputTokens: 2}, "kimi-k2"))
		require.Nil(t, GetOpsCyberPolicy(c))
		safety := GetOpsOpenAISafety(c)
		require.NotNil(t, safety)
		require.Equal(t, "openai_safety:refusal", safety.Category)
	})

	t.Run("claude_refusal_preserves_account_fallback_provider_and_truncates_category", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		longCat := strings.Repeat("cyber_sub_category_", 6)
		payload := []byte(`{"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"type":"refusal","category":"` + longCat + `","explanation":"Declined."}}}`)
		require.True(t, MarkNativeAnthropicRefusalOrSafety(c, "", payload, &domain.ClaudeUsage{InputTokens: 10, OutputTokens: 2}, "claude-sonnet-4-6"))
		mark := GetOpsCyberPolicy(c)
		require.NotNil(t, mark)
		require.LessOrEqual(t, len([]rune(mark.EffectiveCategory())), domain.MaxModerationCategoryRunes)
		require.Equal(t, domain.PlatformCommandCode, mark.EffectiveProvider(domain.PlatformCommandCode))
		require.Equal(t, domain.PlatformAnthropic, mark.EffectiveProvider(""))
	})
}

func BenchmarkSafetyStreamChunk(b *testing.B) {
	payload := []byte(`{"type":"response.output_text.delta","delta":"ordinary response"}`)
	b.ReportAllocs()
	for b.Loop() {
		if MarkOpenAIUpstreamSafetyEvent(nil, 200, payload, "") || MarkClaudeRefusalPayload(nil, "", payload, nil) {
			b.Fatal("unexpected hit")
		}
	}
}
