package content

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	"github.com/stretchr/testify/require"
)

func TestRedactContentModerationSecrets_PreservesNormalURLsAndRedactsCredentials(t *testing.T) {
	input := strings.Join([]string{
		"访问 https://www.anthropic.com/legal/aup 与 https://platform.openai.com/docs/guides/safety/moderation/overview/quickstart 排查",
		"带参链接 https://claude.com/form/cyber-use-case?token=sec_tok_987654&utm_source=cli",
		`JSON转义带参 https://claude.com/form/cyber-use-case?mode=1\u0026token=json_esc_tok_555\u0026api_key=json_esc_key_666\u0026utm_medium=web\n下一行`,
		"HTML转义带参 https://claude.com/form/cyber-use-case?mode=1&amp;sig=html_esc_sig_777&amp;page=2",
		"内网认证 https://admin:MyP@ssw0rd123@internal.corp.example:8443/v1/login",
		"UUID 550e8400-e29b-41d4-a716-446655440000 哈希 cf5bbdc4cd508f3aaf0d2070d529d4a4ac29099f8ecc357f696df28e1df91554",
		"JSON {\"api_key\":\"sk-ant-api03-abcdefghijk123456\",\"fallback_credit_token\":\"tk_ref_01XFDUDY12345\",\"password\":\"superSecretPassword\"}",
		"路径 backend/internal/service/openai/gateway/responses/handler.go",
		"带斜杠密钥 aB3dE9fG1hJ2kL4m/N5pQ6rS7tU8vW9xY/z0Ab1Cd2Ef3Gh4Ij5K",
	}, "\n")

	out := redactContentModerationSecrets(input)

	// 普通 URL（含多级长路径）与代码相对路径保留
	require.Contains(t, out, "https://www.anthropic.com/legal/aup")
	require.Contains(t, out, "https://platform.openai.com/docs/guides/safety/moderation/overview/quickstart")
	require.Contains(t, out, "backend/internal/service/openai/gateway/responses/handler.go")
	require.NotContains(t, out, "aB3dE9fG1hJ2kL4m/N5pQ6rS7tU8vW9xY/z0Ab1Cd2Ef3Gh4Ij5K")

	// URL 敏感参数与 userinfo 脱敏，非敏感参数保留
	require.Contains(t, out, "https://claude.com/form/cyber-use-case?token=[已脱敏]&utm_source=cli")
	require.NotContains(t, out, "sec_tok_987654")
	require.Contains(t, out, `https://claude.com/form/cyber-use-case?mode=1\u0026token=[已脱敏]\u0026api_key=[已脱敏]\u0026utm_medium=web\n下一行`)
	require.NotContains(t, out, "json_esc_tok_555")
	require.NotContains(t, out, "json_esc_key_666")
	require.Contains(t, out, "https://claude.com/form/cyber-use-case?mode=1&amp;sig=[已脱敏]&amp;page=2")
	require.NotContains(t, out, "html_esc_sig_777")
	require.Contains(t, out, "https://[已脱敏]@internal.corp.example:8443/v1/login")
	require.NotContains(t, out, "MyP@ssw0rd123")

	// UUID、Hash、API Key、fallback_credit_token、密码全部脱敏
	require.NotContains(t, out, "550e8400-e29b-41d4-a716-446655440000")
	require.NotContains(t, out, "cf5bbdc4cd508f3aaf0d2070d529d4a4ac29099f8ecc357f696df28e1df91554")
	require.NotContains(t, out, "sk-ant-api03-abcdefghijk123456")
	require.NotContains(t, out, "tk_ref_01XFDUDY12345")
	require.NotContains(t, out, "superSecretPassword")
}

func TestExtractPostModerationAuditText_ProtocolsAndToolLoops(t *testing.T) {
	t.Run("openai_chat_tool_continuation_recovers_user_and_tool_output", func(t *testing.T) {
		body := []byte(`{
			"model":"gpt-6.3-astra",
			"messages":[
				{"role":"system","content":"You are a coding assistant."},
				{"role":"user","content":"帮我审计 https://target.example.com/api/v1/auth 的鉴权逻辑"},
				{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"curl","arguments":"{}"}}]},
				{"role":"tool","tool_call_id":"call_1","content":"HTTP/1.1 200 OK\nX-Example: enabled"}
			]
		}`)
		got := ExtractPostModerationAuditText(domain.ContentModerationProtocolOpenAIChat, body)
		require.Contains(t, got, "帮我审计 https://target.example.com/api/v1/auth 的鉴权逻辑")
		require.Contains(t, got, "[Tool Output]")
		require.Contains(t, got, "X-Example: enabled")
	})

	t.Run("openai_responses_ws_envelope_and_function_call_output", func(t *testing.T) {
		wsPayload := []byte(`{
			"type":"response.create",
			"response":{
				"model":"gpt-5.4",
				"input":[
					{"role":"user","content":[{"type":"input_text","text":"分析这个抓包脚本"}]},
					{"type":"function_call","call_id":"c1","name":"shell","arguments":"{}"},
					{"type":"function_call_output","call_id":"c1","output":"sample tool output"}
				]
			}
		}`)
		got := ExtractPostModerationAuditText(domain.ContentModerationProtocolOpenAIResponses, wsPayload)
		require.Contains(t, got, "分析这个抓包脚本")
		require.Contains(t, got, "[Tool Output]\nsample tool output")
	})

	t.Run("anthropic_messages_tool_result_turn_skips_system_reminder_and_recovers_prompt", func(t *testing.T) {
		body := []byte(`{
			"model":"claude-opus-4-6",
			"messages":[
				{"role":"user","content":[
					{"type":"text","text":"<system-reminder>CLAUDE.md context</system-reminder>"},
					{"type":"text","text":"检查扫描器在 https://demo.example.org/login 上的输出"}
				]},
				{"role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"Bash","input":{}}]},
				{"role":"user","content":[
					{"type":"tool_result","tool_use_id":"toolu_1","content":[{"type":"text","text":"sample result"}]}
				]}
			]
		}`)
		got := ExtractPostModerationAuditText(domain.ContentModerationProtocolAnthropicMessages, body)
		require.NotContains(t, got, "CLAUDE.md context")
		require.Contains(t, got, "检查扫描器在 https://demo.example.org/login 上的输出")
		require.Contains(t, got, "[Tool Output]\nsample result")
	})
}

func TestRecordCyberPolicyEvent_StoresLongPromptWithNormalURLAndSupportsClaudeSafeguard(t *testing.T) {
	repo := &testutil.ContentModerationTestRepo{}
	svc := NewContentModerationService(
		&testutil.ContentModerationTestSettingRepo{Values: map[string]string{
			domain.SettingKeyRiskControlEnabled: "true",
		}},
		repo,
		nil, nil, nil, nil, nil,
	)
	t.Cleanup(svc.Stop)

	longPrompt := strings.Repeat("审计请求上下文 ", 60) + "目标地址 https://target.example.com/api/debug?token=my_secret_123&mode=1"
	require.Greater(t, len([]rune(longPrompt)), 400, "prompt must exceed legacy 240-rune cap")

	svc.RecordCyberPolicyEvent(context.Background(), CyberPolicyRecordInput{
		RequestID:       "req-claude-1",
		UserID:          42,
		UserEmail:       "sec@example.com",
		Endpoint:        "/v1/messages",
		Provider:        domain.PlatformAnthropic,
		Action:          domain.ContentModerationActionClaudeSafeguard,
		Category:        "claude_safeguard:cyber",
		Model:           "claude-opus-4-6",
		Prompt:          longPrompt,
		UpstreamMessage: "This request triggered cyber-related safeguards. Fill out https://claude.com/form/cyber-use-case?token=form_tok_999",
		UpstreamStatus:  http.StatusBadRequest,
	})

	logs := testutil.RequireContentModerationLogCount(t, repo, 1)
	require.Len(t, logs, 1)
	got := logs[0]
	require.Equal(t, domain.ContentModerationActionClaudeSafeguard, got.Action)
	require.Equal(t, "claude_safeguard:cyber", got.HighestCategory)
	require.Equal(t, domain.PlatformAnthropic, got.Provider)
	require.Contains(t, got.InputExcerpt, "https://target.example.com/api/debug?token=[已脱敏]&mode=1")
	require.NotContains(t, got.InputExcerpt, "my_secret_123")
	require.Contains(t, got.Error, "https://claude.com/form/cyber-use-case?token=[已脱敏]")
	require.NotContains(t, got.Error, "form_tok_999")
}

func BenchmarkPostModerationHistory(b *testing.B) {
	body := []byte(`{"input":[` + strings.Repeat(`{"role":"assistant","content":"previous response"},`, 1000) + `{"role":"user","content":"review report"},{"type":"function_call_output","output":"sample"}]}`)
	b.ReportAllocs()
	for b.Loop() {
		if got := ExtractPostModerationAuditText(domain.ContentModerationProtocolOpenAIResponses, body); got != "review report\n\n[Tool Output]\nsample" {
			b.Fatal(got)
		}
	}
}

func TestPostModerationBoundedPromptAndAuthorization(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"` + strings.Repeat("文", 50000) + `"}]}`)
	got := ExtractPostModerationAuditText(domain.ContentModerationProtocolOpenAIChat, body)
	require.Equal(t, strings.Repeat("文", domain.MaxFlaggedModerationExcerptRunes), got)
	text := redactContentModerationSecrets(`Authorization: Bearer shortkey https:\/\/person:credential@sample.org\/path?sig=private123&lang=en`)
	require.NotContains(t, text, "shortkey")
	require.NotContains(t, text, "credential")
	require.NotContains(t, text, "private123")
	require.Contains(t, text, "sample.org/path?sig=[已脱敏]&lang=en")
}
