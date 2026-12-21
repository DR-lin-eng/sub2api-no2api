package gateway

import (
	"encoding/json"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type oauthCompatNormalizeCase struct {
	name      string
	normalize func([]byte) ([]byte, bool, error)
	strip     bool
}

func oauthCompatNormalizeCases() []oauthCompatNormalizeCase {
	return []oauthCompatNormalizeCase{
		{"transformed OAuth", func(b []byte) ([]byte, bool, error) {
			var req map[string]any
			if err := json.Unmarshal(b, &req); err != nil {
				return nil, false, err
			}
			result := applyCodexOAuthTransform(req, false, false)
			out, err := json.Marshal(req)
			return out, result.Modified, err
		}, true},
		{"OAuth passthrough", func(b []byte) ([]byte, bool, error) { return normalizeOpenAIPassthroughOAuthBody(b, false) }, true},
		{"OAuth compact", func(b []byte) ([]byte, bool, error) { return normalizeOpenAIPassthroughOAuthBody(b, true) }, true},
		{"OAuth websocket", func(b []byte) ([]byte, bool, error) {
			return normalizeOpenAIWSInputHints(b, &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth})
		}, true},
		{"API key websocket", func(b []byte) ([]byte, bool, error) {
			return normalizeOpenAIWSInputHints(b, &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey})
		}, false},
	}
}

func TestOAuthPromptCacheBreakpoint(t *testing.T) {
	const body = `{"model":"gpt-6.3-astra","prompt_cache_key":"copilot-key","prompt_cache_breakpoint":{"mode":"explicit"},"tools":[{"type":"function","name":"echo","parameters":{"type":"object","properties":{"prompt_cache_breakpoint":{"type":"string"}}}}],"input":[{"role":"system","content":[{"type":"input_text","text":"sys-1","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"input_text","text":"sys-2","prompt_cache_breakpoint":{"mode":"explicit"}}]},{"role":"user","prompt_cache_breakpoint":{"mode":"explicit"},"content":[{"type":"input_text","text":"mention prompt_cache_breakpoint"}]},{"type":"function_call","call_id":"fc_1","name":"echo","arguments":"{\"prompt_cache_breakpoint\":true}"}]}`
	for _, tt := range oauthCompatNormalizeCases() {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := tt.normalize([]byte(body))
			require.NoError(t, err)
			require.True(t, gjson.ValidBytes(out))
			require.Equal(t, !tt.strip, gjson.GetBytes(out, "prompt_cache_breakpoint").Exists())
			require.Equal(t, !tt.strip, gjson.GetBytes(out, "input.0.content.0.prompt_cache_breakpoint").Exists())
			require.Equal(t, !tt.strip, gjson.GetBytes(out, "input.0.content.1.prompt_cache_breakpoint").Exists())
			require.Equal(t, !tt.strip, gjson.GetBytes(out, "input.1.prompt_cache_breakpoint").Exists())
			require.Equal(t, "sys-1", gjson.GetBytes(out, "input.0.content.0.text").String())
			require.Equal(t, "sys-2", gjson.GetBytes(out, "input.0.content.1.text").String())
			require.Equal(t, "mention prompt_cache_breakpoint", gjson.GetBytes(out, "input.1.content.0.text").String())
			require.Equal(t, `{"prompt_cache_breakpoint":true}`, gjson.GetBytes(out, "input.2.arguments").String())
			require.Equal(t, "string", gjson.GetBytes(out, "tools.0.parameters.properties.prompt_cache_breakpoint.type").String())
			require.Equal(t, "copilot-key", gjson.GetBytes(out, "prompt_cache_key").String())
			if tt.name == "transformed OAuth" {
				require.Equal(t, "developer", gjson.GetBytes(out, "input.0.role").String())
			}
		})
	}
}

func TestOAuthPromptCacheBreakpointMixedItemAndContent(t *testing.T) {
	const raw = `{"input":[{"role":"system","prompt_cache_breakpoint":{"mode":"explicit"},"content":[null,"keep",{"type":"input_text","text":"a","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"input_text","text":"b","prompt_cache_breakpoint":{"mode":"explicit"}}]}]}`
	out, changed, err := stripResponseHints([]byte(raw), oauthResponseHints)
	require.NoError(t, err)
	require.True(t, changed)
	require.True(t, gjson.ValidBytes(out))
	require.False(t, gjson.GetBytes(out, "input.0.prompt_cache_breakpoint").Exists())
	require.False(t, gjson.GetBytes(out, "input.0.content.2.prompt_cache_breakpoint").Exists())
	require.False(t, gjson.GetBytes(out, "input.0.content.3.prompt_cache_breakpoint").Exists())
	require.Equal(t, "a", gjson.GetBytes(out, "input.0.content.2.text").String())
	require.Equal(t, "b", gjson.GetBytes(out, "input.0.content.3.text").String())
	require.Equal(t, "keep", gjson.GetBytes(out, "input.0.content.1").String())
}

func TestResponseHintEditsPreserveUserData(t *testing.T) {
	for _, input := range []string{
		`{"input":[{"prompt_cache_breakpoint":true,"content":[{"prompt_cache_breakpoint":1}],"internal_chat_message_metadata_passthrough":1}]}`,
		`{"input":[{"content":[{"prompt_cache_\u0062reakpoint":true}],"prompt_cache_breakpoint":true,"prompt_cache_breakpoint":false}]}`,
		` {"prompt_cache_breakpoint":{}, "input":[{"content":[{"prompt_cache_breakpoint":1}]}],"prompt_cache_breakpoint":null} `,
	} {
		original := []byte(input)
		out, changed, err := stripResponseHints(original, oauthResponseHints)
		require.NoError(t, err)
		require.True(t, changed)
		require.JSONEq(t, `{"input":[{"content":[{}]}]}`, string(out))
		require.Equal(t, input, string(original))
	}
	raw := []byte(`{"input":[{"role":"user","content":[{"text":"☀雪","prompt_cache_breakpoint":{},"opaque":9007199254740993}]}],"tools":[{"prompt_cache_breakpoint":true}]}`)
	out, changed, err := stripResponseHints(raw, oauthResponseHints)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, `{"input":[{"role":"user","content":[{"text":"☀雪","opaque":9007199254740993}]}],"tools":[{"prompt_cache_breakpoint":true}]}`, string(out))
	out, changed, err = stripResponseHints(out, oauthResponseHints)
	require.NoError(t, err)
	require.False(t, changed)
	require.True(t, json.Valid(out))
}
