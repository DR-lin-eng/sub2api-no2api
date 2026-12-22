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
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIPlaceholderToolsPreserveOtherDeclarations(t *testing.T) {
	const preserved = `{"type":"future_tool","id":9007199254740993,"parameters":{"type":"None"}},{"name":"legacy"}`
	original := []byte(`{"tools":[` + preserved + `],"input":[{"tools":[{"type":"None"}]}]}`)
	out, changed, err := dropOpenAIPlaceholderTools(original)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, original, out)
	dirty := []byte(`{"tools":[null,{"type":"\u004eone"},` + preserved + `],"input":[{"tools":[{"type":"None"}]}]}`)
	out, changed, err = dropOpenAIPlaceholderTools(dirty)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, original, out)
	req := map[string]any{"tools": []any{nil, map[string]any{"type": "None"}, map[string]any{"type": nil}, map[string]any{"name": "legacy"}, map[string]any{"type": "future_tool"}}}
	require.True(t, normalizeCodexTools(req))
	require.Equal(t, []any{map[string]any{"name": "legacy"}, map[string]any{"type": "future_tool"}}, req["tools"])
	require.False(t, normalizeCodexTools(req))
}

func TestOpenAIPlaceholderToolsOnly(t *testing.T) {
	raw := []byte(`{"tools":[{"type":"None"}],"parallel_tool_calls":true,"tool_choice":"none"}`)
	out, changed, err := normalizeOpenAIWSInputHints(raw, structuredInputRetryTestAccount())
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "[]", gjson.GetBytes(out, "tools").Raw)
	require.False(t, gjson.GetBytes(out, "parallel_tool_calls").Exists())
	require.Equal(t, "none", gjson.GetBytes(out, "tool_choice").Str)
	out, changed, err = normalizeOpenAIWSInputHints(raw, &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeAPIKey})
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, raw, out)
}

func TestOpenAIPlaceholderTools(t *testing.T) {
	const input = `{"model":"gpt-5.4","instructions":"test","input":"hello","stream":true,"tool_choice":"none","tools":[
 {"type":"None"},{"type":"function","name":"valid","parameters":{"type":"object","properties":{"type":{"type":"string","default":"None"}}}},
 {"type":null},{"type":"  "},{"type":" NULL "},{"type":"web_search"},{"type":"nOnE"}
 ]}`
	for _, account := range []*domain.Account{structuredInputRetryTestAccount(), newCodexMaxOutputTokensTestOAuthAccount()} {
		check := func(t *testing.T, body []byte) {
			t.Helper()
			require.Equal(t, `["function","web_search"]`, gjson.GetBytes(body, "tools.#.type").Raw)
			require.Equal(t, "None", gjson.GetBytes(body, "tools.0.parameters.properties.type.default").Str)
			require.Equal(t, "none", gjson.GetBytes(body, "tool_choice").Str)
		}
		t.Run("HTTP/"+account.Type, func(t *testing.T) {
			const done = `{"type":"response.completed","response":{"id":"resp","model":"gpt-5.4","status":"completed","output":[],"usage":{"input_tokens":2,"output_tokens":1}}}`
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + done + "\n\n"))}}
			svc := &OpenAIGatewayService{cfg: structuredInputRetryTestConfig(), httpUpstream: upstream}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(input))
			SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
			_, err := svc.Forward(c.Request.Context(), c, account, []byte(input))
			require.NoError(t, err)
			check(t, upstream.LastBody)
		})
		t.Run("WebSocket/"+account.Type, func(t *testing.T) {
			out, _, err := normalizeOpenAIWSInputHints([]byte(input), account)
			require.NoError(t, err)
			check(t, out)
		})
	}
}

func TestMaxToolCallsAcrossTransports(t *testing.T) {
	for _, tt := range oauthCompatNormalizeCases() {
		raw := []byte(`{"model":"gpt-5.4","max_tool_calls":2,"max_output_tokens":88,"input":[{"role":"user","content":"hi","max_tool_calls":3}]}`)
		out, _, err := tt.normalize(raw)
		require.NoError(t, err)
		require.Equal(t, !tt.strip, gjson.GetBytes(out, "max_tool_calls").Exists(), tt.name)
		require.Equal(t, int64(3), gjson.GetBytes(out, "input.0.max_tool_calls").Int())
	}
	for _, raw := range []string{`   { "tools": [null,{"type":"valid"},null,{"name":"legacy"},null] }  `, `{"to\u006fls":[{"type":"valid"},null,{"name":"legacy"}]}`, `{"tools":[{"type":"valid"}, {"ty\u0070e":""} ,{"name":"legacy"}]}`} {
		out, changed, err := dropOpenAIPlaceholderTools([]byte(raw))
		require.NoError(t, err)
		require.True(t, changed)
		require.JSONEq(t, `{"tools":[{"type":"valid"},{"name":"legacy"}]}`, string(out))
	}
}

func TestCodexMiniMaxImageForwarding(t *testing.T) {
	const imageURL = "https://example.test/scan.png"
	const body = `{"model":"MiniMax-M4","input":[{"role":"user","content":[{"type":"input_text","text":"describe"},{"type":"input_image","image_url":"https://example.test/scan.png"}]}],"stream":true}`
	for _, protocol := range []string{domain.APIProtocolResponses, domain.APIProtocolAdaptive, domain.APIProtocolChatCompletions, domain.APIProtocolAnthropic} {
		t.Run(protocol, func(t *testing.T) {
			events := "data: " + `{"type":"response.completed","response":{"id":"result","model":"MiniMax-M4","status":"completed","output":[],"usage":{"input_tokens":10,"output_tokens":1}}}` + "\n\n"
			switch protocol {
			case domain.APIProtocolChatCompletions:
				events = "data: " + `{"id":"chat","object":"chat.completion.chunk","model":"MiniMax-M4","choices":[{"index":0,"delta":{"content":"done"},"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"
			case domain.APIProtocolAnthropic:
				events = ""
			}
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(events))}}
			if protocol == domain.APIProtocolAnthropic {
				upstream.Resp = nativeAnthropicStreamResponse()
			}
			svc := newOpenAIRejectedFieldTestService(upstream)
			account := &domain.Account{ID: 12, Platform: domain.PlatformMiniMax, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key", "api_protocol": protocol}}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
			SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
			_, err := svc.Forward(context.Background(), c, account, []byte(body))
			require.NoError(t, err)
			switch protocol {
			case domain.APIProtocolAnthropic:
				require.True(t, strings.HasSuffix(upstream.LastReq.URL.Path, "/v1/messages"))
				require.Equal(t, imageURL, gjson.GetBytes(upstream.LastBody, "messages.0.content.1.source.url").String())
			case domain.APIProtocolChatCompletions:
				require.Equal(t, "/v1/chat/completions", upstream.LastReq.URL.Path)
				require.Equal(t, imageURL, gjson.GetBytes(upstream.LastBody, "messages.0.content.1.image_url.url").String())
			default:
				require.Equal(t, "/v1/responses", upstream.LastReq.URL.Path)
				require.Equal(t, imageURL, gjson.GetBytes(upstream.LastBody, "input.0.content.1.image_url").String())
			}
		})
	}
}

func TestLargeWSFramesKeepExactToolSemantics(t *testing.T) {
	account := newCodexMaxOutputTokensTestOAuthAccount()
	for _, item := range []string{`null`, `{"type":null}`, `{"ty\u0070e":"none"}`, `{"type" : " NoNe "}`, `{"type":""}`, `{"type":"\u004eULL"}`, `{"type":"　"}`} {
		raw := []byte(`{"input":"` + strings.Repeat("x", 1<<20) + `","tools":[` + item + `,{"type":"function","name":"keep"}]}`)
		out, changed, err := normalizeOpenAIWSInputHints(raw, account)
		require.NoError(t, err)
		require.True(t, changed, item)
		require.Equal(t, `[{"type":"function","name":"keep"}]`, gjson.GetBytes(out, "tools").Raw)
	}
}
