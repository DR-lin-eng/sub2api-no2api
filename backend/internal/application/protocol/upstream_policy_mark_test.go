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
			name:         "invalid_prompt_safety_limited_access_400",
			status:       http.StatusBadRequest,
			payload:      `{"error":{"type":"invalid_request_error","code":"invalid_prompt","message":"Invalid prompt: we've limited access to this content for safety reasons."}}`,
			wantHit:      true,
			wantCategory: "openai_safety:invalid_prompt",
		},
		{
			name:         "invalid_prompt_codex_sse_response_failed_usage_policy",
			status:       http.StatusOK,
			payload:      `{"type":"response.failed","response":{"id":"resp_astra_1","model":"gpt-6-astra","status":"failed","error":{"code":"invalid_prompt","message":"Invalid prompt: your prompt was flagged as potentially violating our usage policy. Please try again with a different prompt: https://platform.openai.com/docs/guides/reasoning#advice-on-prompting","param":null,"type":"invalid_request_error"}}}`,
			wantHit:      true,
			wantCategory: "openai_safety:invalid_prompt",
		},
		{
			name:         "invalid_prompt_message_without_code_400",
			status:       http.StatusBadRequest,
			payload:      `{"error":{"type":"invalid_request_error","message":"Invalid prompt: your prompt was flagged as potentially violating our usage policy."}}`,
			wantHit:      true,
			wantCategory: "openai_safety:invalid_prompt",
		},
		{
			name:         "invalid_prompt_relay_wrapped_generic_code_400",
			status:       http.StatusBadRequest,
			payload:      `{"error":{"type":"new_api_error","code":"bad_request","message":"Invalid prompt: your prompt was flagged as potentially violating our usage policy. Please try again with a different prompt."}}`,
			wantHit:      true,
			wantCategory: "openai_safety:invalid_prompt",
		},
		{
			name:         "invalid_prompt_bare_sse_error_frame_with_policy_wording",
			status:       http.StatusOK,
			payload:      `{"type":"error","code":"invalid_prompt","message":"Your prompt violates our usage policy."}`,
			wantHit:      true,
			wantCategory: "openai_safety:invalid_prompt",
		},
		{
			name:    "invalid_prompt_bare_sse_error_frame_without_policy_wording_must_not_match",
			status:  http.StatusOK,
			payload: `{"type":"error","code":"invalid_prompt","message":"blocked"}`,
			wantHit: false,
		},
		{
			name:    "invalid_prompt_transient_unavailable_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"error":{"type":"invalid_request_error","code":"invalid_prompt","message":"Upstream service temporarily unavailable"}}`,
			wantHit: false,
		},
		{
			name:    "invalid_prompt_json_object_validation_must_not_match",
			status:  http.StatusOK,
			payload: `{"type":"response.failed","response":{"id":"resp_stream_400","object":"response","model":"gpt-5.4","status":"failed","output":[],"error":{"code":"invalid_prompt","message":"Response input messages must contain the word 'json' in some form to use 'text.format' of type 'json_object'."}}}`,
			wantHit: false,
		},
		{
			name:    "invalid_prompt_encrypted_reasoning_bare_blocked_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"error":{"code":"invalid_prompt","message":"Request blocked."}}`,
			wantHit: false,
		},
		{
			name:    "invalid_prompt_with_param_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"error":{"type":"invalid_request_error","code":"invalid_prompt","param":"input","message":"Your prompt was flagged as potentially violating our usage policy."}}`,
			wantHit: false,
		},
		{
			name:    "invalid_prompt_template_not_found_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"error":{"type":"invalid_request_error","code":"invalid_prompt","message":"Prompt 'pmpt_123' does not exist."}}`,
			wantHit: false,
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
			name:         "chat_completions_image_recitation",
			status:       http.StatusOK,
			payload:      `{"id":"chatcmpl-image","choices":[{"finish_reason":"IMAGE_RECITATION"}]}`,
			wantHit:      true,
			wantCategory: domain.ContentModerationActionImageSafety,
		},
		{
			name:         "responses_image_incomplete",
			status:       http.StatusOK,
			payload:      `{"type":"response.incomplete","response":{"incomplete_details":{"reason":"IMAGE_SAFETY"}}}`,
			wantHit:      true,
			wantCategory: domain.ContentModerationActionImageSafety,
		},
		{
			name:         "image_generation_user_error",
			status:       http.StatusBadRequest,
			payload:      `{"error":{"type":"image_generation_user_error","code":"moderation_blocked","message":"rejected"}}`,
			wantHit:      true,
			wantCategory: domain.ContentModerationActionImageSafety,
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

func TestClaudeSafeguardDoesNotClassifyImageGenerationModels(t *testing.T) {
	gin.SetMode(gin.TestMode)
	payload := []byte(`{"error":{"type":"policy_error","message":"This request triggered cyber-related safeguards."}}`)
	account := &domain.Account{Platform: domain.PlatformOpenAI}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	require.False(t, IsClaudeSafeguardForAccount(account, http.StatusBadRequest, payload, "gpt-image-1"))
	require.False(t, MarkClaudeSafeguardErrorForAccount(c, account, http.StatusBadRequest, payload, nil, "gpt-image-1"))
	require.True(t, MarkClaudeSafeguardErrorForAccount(c, account, http.StatusBadRequest, payload, nil, "gpt-5.4"))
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

func TestDetectClaudeSafeguard_FrontierLLMAndAllRefusalCategories(t *testing.T) {
	errorCases := []struct {
		name         string
		status       int
		payload      string
		wantHit      bool
		wantCategory string
	}{
		{
			name:         "frontier_llm_details_in_message",
			status:       http.StatusBadRequest,
			payload:      `{"type":"error","error":{"type":"invalid_request_error","message":"Claude Opus 4.7's safeguards flagged this message (https://www.anthropic.com/legal/aup). Details: frontier_llm"}}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:frontier_llm",
		},
		{
			name:         "frontier_llm_related_safeguards_message",
			status:       http.StatusBadRequest,
			payload:      `{"type":"error","error":{"type":"invalid_request_error","message":"This request triggered frontier-llm-related safeguards."}}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:frontier_llm",
		},
		{
			name:         "frontier_llm_error_code",
			status:       http.StatusBadRequest,
			payload:      `{"type":"error","error":{"type":"policy_error","code":"frontier_llm","message":"Request declined by safeguards."}}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:frontier_llm",
		},
		{
			name:         "reasoning_extraction_internal_reasoning_message",
			status:       http.StatusBadRequest,
			payload:      `{"type":"error","error":{"type":"invalid_request_error","message":"It looked like a request for Claude's internal reasoning. Asking for its thinking, a context dump or a session transcript can trigger this."}}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:reasoning_extraction",
		},
		{
			name:         "cryptanalysis_details_category",
			status:       http.StatusBadRequest,
			payload:      `{"type":"error","error":{"type":"invalid_request_error","details":{"category":"cryptanalysis"},"message":"Request declined."}}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:cryptanalysis",
		},
		{
			name:         "general_harms_details_in_message",
			status:       http.StatusBadRequest,
			payload:      `{"type":"error","error":{"type":"invalid_request_error","message":"Claude Sonnet 4.6's safeguards flagged this message. Details: general_harms"}}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:general_harms",
		},
		{
			name:         "bedrock_guardrail_intervened_400",
			status:       http.StatusBadRequest,
			payload:      `{"message":"The model returned the following errors: Guardrail intervened."}`,
			wantHit:      true,
			wantCategory: "claude_safeguard:content_filter",
		},
		{
			name:    "model_not_found_named_frontier_llm_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"type":"error","error":{"type":"invalid_request_error","message":"The model 'claude-frontier_llm-preview' does not exist."}}`,
			wantHit: false,
		},
		{
			name:    "invalid_tool_named_reasoning_extraction_must_not_match",
			status:  http.StatusBadRequest,
			payload: `{"type":"error","error":{"type":"invalid_request_error","message":"Invalid tool definition for 'reasoning_extraction': description is missing"}}`,
			wantHit: false,
		},
	}
	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			hit, cat, _ := DetectClaudeSafeguardError(tc.status, []byte(tc.payload))
			require.Equal(t, tc.wantHit, hit)
			if tc.wantHit {
				require.Equal(t, tc.wantCategory, cat)
			}
		})
	}

	refusalCases := []struct {
		name         string
		payload      string
		wantCategory string
		wantMsgPart  string
	}{
		{
			name:         "stop_reason_refusal_frontier_llm",
			payload:      `{"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"type":"refusal","category":"frontier_llm","explanation":"Declined under frontier LLM development safeguards."}},"usage":{"output_tokens":0}}`,
			wantCategory: "refusal:frontier_llm",
			wantMsgPart:  "frontier LLM",
		},
		{
			name:         "stop_reason_refusal_reasoning_extraction",
			payload:      `{"id":"msg_re","type":"message","role":"assistant","content":[],"stop_reason":"refusal","stop_details":{"type":"refusal","category":"reasoning_extraction","explanation":"Request attempted internal reasoning extraction."}}`,
			wantCategory: "refusal:reasoning_extraction",
			wantMsgPart:  "reasoning extraction",
		},
		{
			name:         "bedrock_stop_reason_guardrail_intervened",
			payload:      `{"id":"msg_gr","type":"message","role":"assistant","content":[{"type":"text","text":"Sorry, the model cannot answer this question."}],"stop_reason":"guardrail_intervened"}`,
			wantCategory: "refusal:content_filter",
			wantMsgPart:  "cannot answer",
		},
	}
	for _, tc := range refusalCases {
		t.Run(tc.name, func(t *testing.T) {
			hit, cat, msg := DetectClaudeRefusalPayload([]byte(tc.payload))
			require.True(t, hit)
			require.Equal(t, tc.wantCategory, cat)
			require.Contains(t, msg, tc.wantMsgPart)
		})
	}
}

func TestDetectOpenAIUpstreamSafetyRefusal_StructuredModelRefusals(t *testing.T) {
	t.Run("responses_completed_and_nonstream_refusal_part", func(t *testing.T) {
		nonStream := `{"id":"resp_1","object":"response","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"refusal","refusal":"I'm sorry, I cannot assist with that request."}]}]}`
		hit, errType, code, cat, msg := DetectOpenAIUpstreamSafetyRefusal(http.StatusOK, []byte(nonStream))
		require.True(t, hit)
		require.Equal(t, "refusal", errType)
		require.Equal(t, "refusal", code)
		require.Equal(t, "openai_safety:refusal", cat)
		require.Equal(t, "I'm sorry, I cannot assist with that request.", msg)

		sseDone := `{"type":"response.refusal.done","item_id":"msg_1","output_index":0,"content_index":0,"refusal":"Cannot help with that."}`
		require.True(t, IsOpenAIRefusalStreamEvent("response.refusal.done", []byte(sseDone)))
		hit, _, _, cat, msg = DetectOpenAIUpstreamSafetyRefusal(http.StatusOK, []byte(sseDone))
		require.True(t, hit)
		require.Equal(t, "openai_safety:refusal", cat)
		require.Equal(t, "Cannot help with that.", msg)
	})

	t.Run("chat_completions_message_refusal_and_streaming_delta_refusal", func(t *testing.T) {
		ccJSON := `{"id":"chatcmpl-ref","choices":[{"index":0,"message":{"role":"assistant","content":null,"refusal":"I'm sorry, I can't help with that."},"finish_reason":"stop"}]}`
		hit, _, _, cat, msg := DetectOpenAIUpstreamSafetyRefusal(http.StatusOK, []byte(ccJSON))
		require.True(t, hit)
		require.Equal(t, "openai_safety:refusal", cat)
		require.Equal(t, "I'm sorry, I can't help with that.", msg)

		gin.SetMode(gin.TestMode)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		require.True(t, MarkOpenAIUpstreamSafetyEvent(c, http.StatusOK, []byte(`{"choices":[{"index":0,"delta":{"role":"assistant","refusal":"I'm"}}]}`), "req_1"))
		require.True(t, MarkOpenAIUpstreamSafetyEvent(c, http.StatusOK, []byte(`{"choices":[{"index":0,"delta":{"refusal":" sorry,"}}]}`), "req_1"))
		require.True(t, MarkOpenAIUpstreamSafetyEvent(c, http.StatusOK, []byte(`{"choices":[{"index":0,"delta":{"refusal":" cannot assist."}}]}`), "req_1"))

		mark := GetOpsOpenAISafety(c)
		require.NotNil(t, mark)
		require.Equal(t, "refusal", mark.ErrorType)
		require.Equal(t, "refusal", mark.Code)
		require.Equal(t, "openai_safety:refusal", mark.Category)
		require.Equal(t, "I'm sorry, cannot assist.", mark.Message)
	})

	t.Run("normal_responses_and_chat_mentioning_refusal_do_not_false_positive", func(t *testing.T) {
		normalResp := `{"id":"resp_ok","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Let's explain OpenAI refusal fields in JSON."}]}]}`
		hit, _, _, _, _ := DetectOpenAIUpstreamSafetyRefusal(http.StatusOK, []byte(normalResp))
		require.False(t, hit)

		normalCC := `{"id":"chatcmpl-ok","choices":[{"index":0,"message":{"role":"assistant","content":"Refusal handling is documented here.","refusal":null},"finish_reason":"stop"}]}`
		hit, _, _, _, _ = DetectOpenAIUpstreamSafetyRefusal(http.StatusOK, []byte(normalCC))
		require.False(t, hit)

		emptyDeltaRefusal := `{"choices":[{"index":0,"delta":{"content":"hello","refusal":""}}]}`
		hit, _, _, _, _ = DetectOpenAIUpstreamSafetyRefusal(http.StatusOK, []byte(emptyDeltaRefusal))
		require.False(t, hit)
	})
}

func TestBoundedChatRefusalAndFinalSnapshot(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	for range 3 {
		require.True(t, MarkOpenAIUpstreamSafetyEvent(c, 200, []byte(`{"choices":[{"delta":{"refusal":"`+strings.Repeat("字", 600)+`"}}]}`), "id1"))
	}
	old := GetOpsOpenAISafety(c)
	require.Len(t, []rune(old.Message), 1024)
	require.True(t, MarkOpenAIUpstreamSafetyEvent(c, 200, []byte(`{"type":"response.refusal.done","refusal":"complete"}`), ""))
	require.Equal(t, "complete", GetOpsOpenAISafety(c).Message)
	require.Equal(t, "id1", GetOpsOpenAISafety(c).UpstreamRequestID)
	require.Len(t, []rune(old.Message), 1024)
	ClearOpsOpenAISafety(c)
	require.Nil(t, GetOpsOpenAISafety(c))
}

func BenchmarkStructuredRefusal(b *testing.B) {
	body := []byte(`{"type":"response.completed","response":{"output":[{"type":"message","content":[{"type":"output_text","text":"` + strings.Repeat("a", 1<<20) + `"},{"type":"refusal","refusal":"declined"}]}]}}`)
	b.ReportAllocs()
	for b.Loop() {
		if ok, _, _, _, _ := DetectOpenAIUpstreamSafetyRefusal(200, body); !ok {
			b.Fatal("refusal missed")
		}
	}
}

func BenchmarkSafetyEventDispatch(b *testing.B) {
	body := []byte(`{"type":"response.output_text.delta","delta":"ordinary response"}`)
	b.ReportAllocs()
	for b.Loop() {
		if IsOpenAIRefusalStreamEvent("response.output_text.delta", body) {
			b.Fatal("false hit")
		}
	}
}

func TestSafetyFinishReasonShapes(t *testing.T) {
	for _, reason := range []string{"SAFETY", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "content_filter", "IMAGE_SAFETY", "IMAGE_RECITATION", "IMAGE_PROHIBITED_CONTENT"} {
		raw := `{"choices":[{"finish_reason":null},{"finish_reason" : "` + reason + `"}]}`
		ok, _, _, cat, _ := DetectOpenAIUpstreamSafetyRefusal(200, []byte(raw))
		require.True(t, ok, raw)
		require.Equal(t, strings.HasPrefix(reason, "IMAGE_"), cat == domain.ContentModerationActionImageSafety)
	}
}

func TestChatStreamSafetyDetectsFinalChoice(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	MarkChatStreamSafety(c, `{"choices":[{"delta":{"content":"ordinary"},"finish_reason":null}]}`, "")
	require.Nil(t, GetOpsOpenAISafety(c))
	MarkChatStreamSafety(c, `{"choices":[{"finish_reason":null},{"finish_reason" : "IMAGE_SAFETY"}]}`, "id")
	require.NotNil(t, GetOpsOpenAISafety(c))
	require.Equal(t, "image_safety", GetOpsOpenAISafety(c).Category)
}

func BenchmarkSafetyChatDelta(b *testing.B) {
	body := `{"id":"chat-1","choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":null}]}`
	b.ReportAllocs()
	for b.Loop() {
		MarkChatStreamSafety(nil, body, "")
	}
}

func TestPolicyErrorAndSafetyExclusions_AvoidFalsePositives(t *testing.T) {
	t.Run("non_content_policy_errors_do_not_trigger_openai_or_claude_safety", func(t *testing.T) {
		nonSafetyPayloads := []struct {
			name    string
			status  int
			payload string
		}{
			{
				name:    "ip_access_policy_403",
				status:  http.StatusForbidden,
				payload: `{"error":{"type":"policy_error","message":"IP address is blocked by organization access policy."}}`,
			},
			{
				name:    "data_retention_policy_400",
				status:  http.StatusBadRequest,
				payload: `{"error":{"type":"policy_error","message":"Request rejected by data retention policy."}}`,
			},
			{
				name:    "policy_error_with_param",
				status:  http.StatusBadRequest,
				payload: `{"error":{"type":"policy_error","param":"model","message":"Model access restricted by usage policy."}}`,
			},
			{
				name:    "org_disabled_policy_error",
				status:  http.StatusForbidden,
				payload: `{"error":{"type":"policy_error","message":"Your organization has been disabled."}}`,
			},
		}
		for _, tc := range nonSafetyPayloads {
			t.Run(tc.name, func(t *testing.T) {
				hitOpenAI, _, _, _, _ := DetectOpenAIUpstreamSafetyRefusal(tc.status, []byte(tc.payload))
				require.False(t, hitOpenAI, "OpenAI detector must not classify %s as content safety", tc.name)
				hitClaude, _, _ := DetectClaudeSafeguardError(tc.status, []byte(tc.payload))
				require.False(t, hitClaude, "Claude detector must not classify %s as safeguard", tc.name)
			})
		}
	})

	t.Run("content_safety_policy_error_still_matches", func(t *testing.T) {
		payload := []byte(`{"error":{"type":"policy_error","message":"Request blocked by content policy for harmful content."}}`)
		hitOpenAI, _, _, catOpenAI, _ := DetectOpenAIUpstreamSafetyRefusal(http.StatusBadRequest, payload)
		require.True(t, hitOpenAI)
		require.Equal(t, "openai_safety:content_policy", catOpenAI)

		hitClaude, _, _ := DetectClaudeSafeguardError(http.StatusBadRequest, payload)
		require.True(t, hitClaude)
	})
}

func TestImageSafetyExemptions_CaseInsensitiveMarkersGrokImagineAndNativeAnthropic(t *testing.T) {
	t.Run("payloadHasOpenAI200SafetyMarker_skips_null_refusal_and_matches_lowercase_image_safety", func(t *testing.T) {
		normalChunk := []byte(`{"id":"chatcmpl-1","choices":[{"index":0,"delta":{"content":"hello","refusal":null},"finish_reason":null}]}`)
		require.False(t, payloadHasOpenAI200SafetyMarker(normalChunk))

		emptyRefusalChunk := []byte(`{"id":"chatcmpl-1","choices":[{"index":0,"delta":{"content":"hello","refusal":""},"finish_reason":null}]}`)
		require.False(t, payloadHasOpenAI200SafetyMarker(emptyRefusalChunk))

		realRefusalChunk := []byte(`{"id":"chatcmpl-1","choices":[{"index":0,"delta":{"refusal":"Sorry"},"finish_reason":null}]}`)
		require.True(t, payloadHasOpenAI200SafetyMarker(realRefusalChunk))

		lowercaseImgSafety := []byte(`{"id":"chatcmpl-1","choices":[{"index":0,"message":{"role":"assistant","content":""},"finish_reason":"image_safety"}]}`)
		require.True(t, payloadHasOpenAI200SafetyMarker(lowercaseImgSafety))
		hit, errType, code, cat, _ := DetectOpenAIUpstreamSafetyRefusal(http.StatusOK, lowercaseImgSafety)
		require.True(t, hit)
		require.Equal(t, domain.ContentModerationActionImageSafety, errType)
		require.Equal(t, "image_safety", code)
		require.Equal(t, domain.ContentModerationActionImageSafety, cat)

		lowercaseImgRecitation := []byte(`{"id":"chatcmpl-1","choices":[{"index":0,"message":{"role":"assistant","content":""},"finish_reason":"image_recitation"}]}`)
		require.True(t, payloadHasOpenAI200SafetyMarker(lowercaseImgRecitation))
		hit, _, _, cat, _ = DetectOpenAIUpstreamSafetyRefusal(http.StatusOK, lowercaseImgRecitation)
		require.True(t, hit)
		require.Equal(t, domain.ContentModerationActionImageSafety, cat)
	})

	t.Run("grok_imagine_aliases_recognized_as_image_models_without_matching_video", func(t *testing.T) {
		require.True(t, domain.IsImageGenerationSafetyModel("grok-imagine"))
		require.True(t, domain.IsImageGenerationSafetyModel("grok-imagine-1"))
		require.True(t, domain.IsImageGenerationSafetyModel("grok-imagine-edit"))
		require.True(t, domain.IsImageGenerationSafetyModel("grok-imagine-image-2.0"))
		require.False(t, domain.IsImageGenerationSafetyModel("grok-imagine-video"))
		require.False(t, domain.IsImageGenerationSafetyModel("grok-imagine-video-1.5"))
	})

	t.Run("mark_native_anthropic_refusal_routes_image_models_to_image_safety", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		payload := []byte(`{"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"type":"refusal","category":"general_harms","explanation":"Image prompt declined."}}}`)
		require.True(t, MarkNativeAnthropicRefusalOrSafety(c, domain.PlatformAnthropic, payload, &domain.ClaudeUsage{InputTokens: 10}, "custom-alias", "gemini-2.5-flash-image"))
		require.Nil(t, GetOpsCyberPolicy(c), "image model refusal must not set cyber/safeguard ban mark")
		mark := GetOpsOpenAISafety(c)
		require.NotNil(t, mark)
		require.Equal(t, domain.ContentModerationActionImageSafety, mark.Category)
		require.Equal(t, domain.ContentModerationActionImageSafety, mark.ErrorType)
	})

}
