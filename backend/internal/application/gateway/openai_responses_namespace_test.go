package gateway

import (
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestShouldFlattenOpenAIResponsesNamespaces(t *testing.T) {
	oauth := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	flattenOAuth := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Extra:    map[string]any{"openai_responses_flatten_namespaces": true},
	}
	apiKey := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	grokOAuth := &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}

	tests := []struct {
		name               string
		account            *domain.Account
		transport          domain.OpenAIUpstreamTransport
		passthroughEnabled bool
		compactPath        bool
		want               bool
	}{
		{name: "oauth_http_preserves_by_default", account: oauth, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: false},
		{name: "oauth_http_passthrough_preserves_by_default", account: oauth, transport: domain.OpenAIUpstreamTransportHTTPSSE, passthroughEnabled: true, want: false},
		{name: "oauth_http_compatibility_switch", account: flattenOAuth, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: true},
		{name: "oauth_http_compact", account: oauth, transport: domain.OpenAIUpstreamTransportHTTPSSE, compactPath: true, want: true},
		{name: "oauth_wsv2", account: oauth, transport: domain.OpenAIUpstreamTransportResponsesWebsocketV2, want: false},
		{name: "oauth_wsv2_compatibility_switch", account: flattenOAuth, transport: domain.OpenAIUpstreamTransportResponsesWebsocketV2, want: false},
		{name: "oauth_wsv2_passthrough_compatibility_switch", account: flattenOAuth, transport: domain.OpenAIUpstreamTransportResponsesWebsocketV2, passthroughEnabled: true, want: true},
		{name: "apikey_http", account: apiKey, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: false},
		{name: "grok_oauth_http", account: grokOAuth, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: false},
		{name: "nil_account", account: nil, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, shouldFlattenOpenAIResponsesNamespaces(tt.account, tt.transport, tt.passthroughEnabled, tt.compactPath))
		})
	}
}

func TestShouldStripOpenAIResponsesInputNamespaces(t *testing.T) {
	oauth := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	apiKey := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	setupToken := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeSetupToken}
	grokOAuth := &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}

	tests := []struct {
		name               string
		account            *domain.Account
		transport          domain.OpenAIUpstreamTransport
		passthroughEnabled bool
		want               bool
	}{
		{name: "oauth_http", account: oauth, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: true},
		{name: "apikey_http", account: apiKey, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: true},
		{name: "oauth_wsv2", account: oauth, transport: domain.OpenAIUpstreamTransportResponsesWebsocketV2, want: false},
		{name: "apikey_wsv2", account: apiKey, transport: domain.OpenAIUpstreamTransportResponsesWebsocketV2, want: false},
		{name: "oauth_wsv2_passthrough", account: oauth, transport: domain.OpenAIUpstreamTransportResponsesWebsocketV2, passthroughEnabled: true, want: true},
		{name: "apikey_wsv2_passthrough", account: apiKey, transport: domain.OpenAIUpstreamTransportResponsesWebsocketV2, passthroughEnabled: true, want: true},
		{name: "setup_token_http", account: setupToken, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: false},
		{name: "grok_oauth_http", account: grokOAuth, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: false},
		{name: "nil_account", account: nil, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, shouldStripOpenAIResponsesInputNamespaces(tt.account, tt.transport, tt.passthroughEnabled))
		})
	}
}

func TestShouldKeepOpenAIResponsesToolCallNamespacesForLiteDeclarations(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	body := []byte(`{"input":[{"type":"additional_tools","tools":[{"type":"namespace","name":"collaboration"}]},{"type":"function_call","namespace":"collaboration","name":"spawn_agent"}]}`)

	requestContext, _ := gin.CreateTestContext(httptest.NewRecorder())
	for _, c := range []*gin.Context{nil, requestContext} {
		require.True(t, shouldKeepOpenAIResponsesToolCallNamespaces(
			account, domain.OpenAIUpstreamTransportHTTPSSE, false, false, c, body,
		))
		require.False(t, shouldKeepOpenAIResponsesToolCallNamespaces(
			account, domain.OpenAIUpstreamTransportHTTPSSE, false, true, c, body,
		))
		require.False(t, shouldKeepOpenAIResponsesToolCallNamespaces(
			account, domain.OpenAIUpstreamTransportHTTPSSE, false, false, c,
			[]byte(`{"tools":[{"type":"function","namespace":"residual"}]}`),
		))
		require.True(t, shouldKeepOpenAIResponsesToolCallNamespaces(
			account, domain.OpenAIUpstreamTransportHTTPSSE, false, false, c,
			[]byte(`{"input":[{"type":"message"}],"tools":[{"type":"namespace","name":"top"}]}`),
		))
		require.False(t, shouldKeepOpenAIResponsesToolCallNamespaces(
			account, domain.OpenAIUpstreamTransportHTTPSSE, false, false, c,
			[]byte(`{"input":[{"type":"message","tools":[{"type":"namespace","name":"ignored"}]}]}`),
		))
	}
}

func TestStripOpenAIResponsesInputNamespaces(t *testing.T) {
	body := []byte(`{
		"meta":9007199254740993,
		"scientific":1.25e+42,
		"escaped":"line\\n\\u003ctag\\u003e",
		"tools":[{"type":"function","name":"keep","namespace":"tool-namespace"}],
		"input":[
			{"type":"function_call","namespace":"n0","name":"one","content":{"namespace":"nested"},"large":9007199254740993},
			{"type":"message","namespace":"n1","content":[{"type":"input_text","text":"hello","namespace":"nested-content"}]},
			{"type":"custom_tool_call","namespace":"n2","input":"{}"},
			{"type":"function_call_output","namespace":"n3","output":"ok"},
			{"type":"item","namespace":"n4"},
			{"type":"item","namespace":"n5"},
			{"type":"item","namespace":"n6"},
			{"type":"item","namespace":"n7"}
		]
	}`)

	stripped, err := stripOpenAIResponsesInputNamespaces(body, false)
	require.NoError(t, err)
	for index := 0; index < 8; index++ {
		require.False(t, gjson.GetBytes(stripped, "input."+strconv.Itoa(index)+".namespace").Exists())
	}
	require.Equal(t, "nested", gjson.GetBytes(stripped, "input.0.content.namespace").String())
	require.Equal(t, "nested-content", gjson.GetBytes(stripped, "input.1.content.0.namespace").String())
	require.Equal(t, "tool-namespace", gjson.GetBytes(stripped, "tools.0.namespace").String())
	require.Equal(t, gjson.GetBytes(body, "meta").Raw, gjson.GetBytes(stripped, "meta").Raw)
	require.Equal(t, gjson.GetBytes(body, "scientific").Raw, gjson.GetBytes(stripped, "scientific").Raw)
	require.Equal(t, gjson.GetBytes(body, "escaped").Raw, gjson.GetBytes(stripped, "escaped").Raw)
	require.Equal(t, gjson.GetBytes(body, "input.0.large").Raw, gjson.GetBytes(stripped, "input.0.large").Raw)
}

func TestStripOpenAIResponsesInputNamespacesPreservesToolCallsWhenRequested(t *testing.T) {
	body := []byte(`{"input":[
		{"type":"function_call","namespace":"collaboration","name":"spawn_agent"},
		{"type":"custom_tool_call","namespace":"tools","name":"run"},
		{"type":"message","namespace":"residual","content":[{"namespace":"nested"}]},
		{"type":"function_call_output","namespace":"residual","output":"ok"}
	]}`)

	stripped, err := stripOpenAIResponsesInputNamespaces(body, true)
	require.NoError(t, err)
	require.Equal(t, "collaboration", gjson.GetBytes(stripped, "input.0.namespace").String())
	require.Equal(t, "tools", gjson.GetBytes(stripped, "input.1.namespace").String())
	require.False(t, gjson.GetBytes(stripped, "input.2.namespace").Exists())
	require.Equal(t, "nested", gjson.GetBytes(stripped, "input.2.content.0.namespace").String())
	require.False(t, gjson.GetBytes(stripped, "input.3.namespace").Exists())
}

func TestStripOpenAIResponsesInputNamespacesLeavesOtherShapesByteExact(t *testing.T) {
	tests := [][]byte{
		[]byte(`{"input":"text","namespace":"top-level"}`),
		[]byte(`{"input":{"namespace":"single-object"}}`),
		[]byte(`{"input":[{"content":{"namespace":"nested-only"}}],"tools":[{"namespace":"keep"}]}`),
	}
	for _, body := range tests {
		stripped, err := stripOpenAIResponsesInputNamespaces(body, false)
		require.NoError(t, err)
		require.Equal(t, body, stripped)
	}
}

func TestShouldKeepOpenAIResponsesExternalMessageNamespaces(t *testing.T) {
	oauth := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	apiKey := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	setupToken := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeSetupToken}
	grokOAuth := &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}
	flattenOAuth := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Extra:    map[string]any{"openai_responses_flatten_namespaces": true},
	}

	tests := []struct {
		name               string
		account            *domain.Account
		transport          domain.OpenAIUpstreamTransport
		passthroughEnabled bool
		compactPath        bool
		want               bool
	}{
		{name: "oauth_http_keeps", account: oauth, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: true},
		{name: "oauth_http_passthrough_keeps", account: oauth, transport: domain.OpenAIUpstreamTransportHTTPSSE, passthroughEnabled: true, want: true},
		{name: "oauth_compact_strips", account: oauth, transport: domain.OpenAIUpstreamTransportHTTPSSE, compactPath: true, want: false},
		{name: "oauth_flatten_enabled_strips", account: flattenOAuth, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: false},
		{name: "apikey_http_keeps", account: apiKey, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: true},
		{name: "apikey_compact_strips", account: apiKey, transport: domain.OpenAIUpstreamTransportHTTPSSE, compactPath: true, want: false},
		{name: "setup_token_keeps", account: setupToken, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: true},
		{name: "grok_oauth_strips", account: grokOAuth, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: false},
		{name: "nil_account_strips", account: nil, transport: domain.OpenAIUpstreamTransportHTTPSSE, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, shouldKeepOpenAIResponsesExternalMessageNamespaces(
				tt.account, tt.transport, tt.passthroughEnabled, tt.compactPath,
			))
		})
	}
}

func TestStripOpenAIResponsesInputNamespacesKeepsCodexExternalMessages(t *testing.T) {
	body := []byte(`{
		"input":[
			{"type":"function_call_output","id":"fco_1","namespace":"codex_app","name":"automation_update","output":"<heartbeat/>"},
			{"type":"function_call_output","id":"fco_2","call_id":"","namespace":"agent","name":"browser_tabs","output":"tabs"},
			{"type":"function_call_output","id":"fco_3","call_id":"   ","namespace":"agent","name":"terminal_info","output":"tty"},
			{"type":"function_call_output","call_id":"call_1","namespace":"codex_app","name":"exec","output":"ok"},
			{"type":"function_call_output","namespace":"leftover","output":"ok"},
			{"type":"function_call_output","call_id":null,"namespace":"agent","name":"browser_tabs","output":"bad"},
			{"type":"function_call_output","call_id":42,"namespace":"agent","name":"browser_tabs","output":"bad"},
			{"type":"function_call_output","namespace":"","name":"browser_tabs","output":"bad"},
			{"type":"function_call_output","namespace":"agent","name":"","output":"bad"},
			{"type":"function_call","namespace":"collaboration","name":"spawn_agent","call_id":"call_2","arguments":"{}"},
			{"type":"message","namespace":"leftover","role":"user","content":"hi"}
		]
	}`)

	// 仅保留 ExternalMessage（模拟 API Key 未声明 namespace 工具时）：
	// 前 3 个合法 ExternalMessage 保留 namespace，其余全部清理（含普通 tool output 和未声明工具的 function_call）。
	got, err := stripOpenAIResponsesInputNamespacesWithOptions(body, openAIResponsesInputNamespaceStripOptions{
		keepToolCallNamespaces:        false,
		keepExternalMessageNamespaces: true,
	})
	require.NoError(t, err)
	require.Equal(t, "codex_app", gjson.GetBytes(got, "input.0.namespace").String())
	require.Equal(t, "agent", gjson.GetBytes(got, "input.1.namespace").String())
	require.Equal(t, "agent", gjson.GetBytes(got, "input.2.namespace").String())
	for index := 3; index <= 10; index++ {
		require.False(t, gjson.GetBytes(got, "input."+strconv.Itoa(index)+".namespace").Exists(), "input.%d", index)
	}

	// 同时保留工具调用项与 ExternalMessage：input.9 的 function_call 也保留 namespace。
	gotBoth, err := stripOpenAIResponsesInputNamespacesWithOptions(body, openAIResponsesInputNamespaceStripOptions{
		keepToolCallNamespaces:        true,
		keepExternalMessageNamespaces: true,
	})
	require.NoError(t, err)
	require.Equal(t, "codex_app", gjson.GetBytes(gotBoth, "input.0.namespace").String())
	require.Equal(t, "agent", gjson.GetBytes(gotBoth, "input.1.namespace").String())
	require.Equal(t, "agent", gjson.GetBytes(gotBoth, "input.2.namespace").String())
	require.Equal(t, "collaboration", gjson.GetBytes(gotBoth, "input.9.namespace").String())
	for _, index := range []int{3, 4, 5, 6, 7, 8, 10} {
		require.False(t, gjson.GetBytes(gotBoth, "input."+strconv.Itoa(index)+".namespace").Exists(), "input.%d", index)
	}

	// 关闭保留（compact / flatten 模式）：所有项包括 ExternalMessage 均清理。
	gotNone, err := stripOpenAIResponsesInputNamespacesWithOptions(body, openAIResponsesInputNamespaceStripOptions{})
	require.NoError(t, err)
	for index := 0; index <= 10; index++ {
		require.False(t, gjson.GetBytes(gotNone, "input."+strconv.Itoa(index)+".namespace").Exists(), "input.%d", index)
	}

	// 重复键走私防护：任意关键字段（type/call_id/name/namespace）重复时不得豁免清理。
	smuggled := []struct {
		name string
		item string
	}{
		{"duplicate_call_id", `{"type":"function_call_output","call_id":"","call_id":"call_real","namespace":"leftover","name":"exec","output":"ok"}`},
		{"duplicate_type", `{"type":"function_call_output","type":"message","namespace":"leftover","name":"x","role":"user","content":"hi"}`},
		{"duplicate_namespace", `{"type":"function_call_output","namespace":"agent","namespace":null,"name":"browser_tabs","output":"ok"}`},
		{"duplicate_name", `{"type":"function_call_output","name":"browser_tabs","name":"","namespace":"leftover","output":"ok"}`},
	}
	for _, tc := range smuggled {
		t.Run(tc.name, func(t *testing.T) {
			require.False(t, isCodexExternalMessageOutputItem(gjson.Parse(tc.item)))
			req := []byte(`{"input":[` + tc.item + `]}`)
			stripped, err := stripOpenAIResponsesInputNamespacesWithOptions(req, openAIResponsesInputNamespaceStripOptions{
				keepToolCallNamespaces:        true,
				keepExternalMessageNamespaces: true,
			})
			require.NoError(t, err)
			require.NotEqual(t, string(req), string(stripped), "smuggled duplicate-key item must not be exempted")
		})
	}
}
