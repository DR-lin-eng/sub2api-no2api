package gateway

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai_compat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIResponsesRejectedFieldRetryStateRejectsDuplicateBodyAndCap(t *testing.T) {
	initialBody := []byte(`{"model":"gpt-5.5"}`)
	state := newOpenAIResponsesRejectedFieldRetryState(initialBody)

	require.False(t, state.Allow(initialBody))
	for attempt := 0; attempt < maxOpenAIResponsesRejectedFieldRetries; attempt++ {
		nextBody := []byte(fmt.Sprintf(`{"model":"gpt-5.5","variant":%d}`, attempt))
		require.True(t, state.Allow(nextBody))
		require.False(t, state.Allow(nextBody))
	}
	require.False(t, state.Allow([]byte(`{"model":"gpt-5.5","variant":"overflow"}`)))
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyRejectsAmbiguousErrors(t *testing.T) {
	tests := []struct {
		name         string
		body         []byte
		responseBody []byte
	}{
		{name: "tool limit validation", body: []byte(`{"max_tool_calls":0}`), responseBody: []byte(`{"error":{"param":"max_tool_calls","message":"max_tool_calls must be at least 1"}}`)},
		{name: "tool limit conflict", body: []byte(`{"max_tool_calls":1}`), responseBody: []byte(`{"error":{"param":"max_tool_calls","message":"Unsupported parameter: truncation"}}`)},
		{name: "tool limit with usage", body: []byte(`{"max_tool_calls":1}`), responseBody: []byte(`{"error":{"param":"max_tool_calls","code":"unsupported_parameter"},"usage":{"input_tokens":3,"output_tokens":1}}`)},
		{
			name:         "namespace belongs to message",
			body:         []byte(`{"input":[{"type":"message","namespace":"keep"}]}`),
			responseBody: []byte(`{"error":{"code":"unknown_parameter","message":"Unknown parameter: 'input[0].namespace'.","param":"input[0].namespace"}}`),
		},
		{
			name:         "max output tokens only mentioned",
			body:         []byte(`{"max_output_tokens":4096}`),
			responseBody: []byte(`{"error":{"code":"invalid_request_error","message":"max_output_tokens must be positive","param":"max_output_tokens"}}`),
		},
		{
			name:         "structured param overrides namespace mention",
			body:         []byte(`{"input":[{"type":"function_call","namespace":"keep","arguments":"{}"}]}`),
			responseBody: []byte(`{"error":{"code":"unknown_parameter","message":"Unknown parameter: 'input[0].namespace'.","param":"tools"}}`),
		},
		{
			name:         "nested max output tokens param is not top level",
			body:         []byte(`{"max_output_tokens":4096,"input":[{"type":"message","content":{"max_output_tokens":"keep"}}]}`),
			responseBody: []byte(`{"error":{"code":"unknown_parameter","message":"Unknown parameter: input[0].content.max_output_tokens","param":"input[0].content.max_output_tokens"}}`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, tt.body, tt.responseBody)
			require.NoError(t, err)
			require.False(t, changed)
			require.Nil(t, retryBody)
		})
	}
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyFindsNamespacePathInMessage(t *testing.T) {
	body := []byte(`{"input":[{"type":"function_call","namespace":"keep","arguments":"{}"},{"type":"function_call","namespace":"remove","arguments":"{}"}]}`)
	responseBody := []byte(`{"error":{"code":"unknown_parameter","message":"input[0] was accepted; Unknown parameter: 'input[1].namespace'."}}`)

	retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, responseBody)

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "keep", gjson.GetBytes(retryBody, "input.0.namespace").String())
	require.False(t, gjson.GetBytes(retryBody, "input.1.namespace").Exists())
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyBindsNamespacePathToRejectionPhrase(t *testing.T) {
	body := []byte(`{"input":[{"type":"function_call","namespace":"keep","arguments":"{}"},{"type":"function_call","namespace":"remove","arguments":"{}"}]}`)
	responseBody := []byte(`{"error":{"code":"unknown_parameter","message":"input[0].namespace is supported; Unknown parameter: input[1].namespace."}}`)

	retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, responseBody)

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "keep", gjson.GetBytes(retryBody, "input.0.namespace").String())
	require.False(t, gjson.GetBytes(retryBody, "input.1.namespace").Exists())
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyStripsExternalMessageNamespace(t *testing.T) {
	body := []byte(`{"input":[{"type":"function_call_output","id":"fco_1","namespace":"agent","name":"browser_tabs","output":"<tabs/>"},{"type":"function_call_output","call_id":"call_1","namespace":"leftover","name":"exec","output":"ok"}]}`)
	responseBody := []byte(`{"error":{"code":"unknown_parameter","message":"Unknown parameter: 'input[0].namespace'.","param":"input[0].namespace"}}`)

	retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, responseBody)
	require.NoError(t, err)
	require.True(t, changed)
	require.False(t, gjson.GetBytes(retryBody, "input.0.namespace").Exists())
	require.Equal(t, "browser_tabs", gjson.GetBytes(retryBody, "input.0.name").String())

	// 带有效 call_id 的普通 function_call_output 不会被此反应式分支处理。
	ordinaryResp := []byte(`{"error":{"code":"unknown_parameter","message":"Unknown parameter: 'input[1].namespace'.","param":"input[1].namespace"}}`)
	retryBody, _, changed, err = normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, ordinaryResp)
	require.NoError(t, err)
	require.False(t, changed)
	require.Nil(t, retryBody)
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyDoesNotTreatMaxOutputTokensSuggestionAsRejection(t *testing.T) {
	body := []byte(`{"max_tokens":4096,"max_output_tokens":2048}`)
	responseBody := []byte(`{"error":{"code":"unknown_parameter","message":"Unknown parameter: max_tokens. Use max_output_tokens instead."}}`)

	retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, responseBody)

	require.NoError(t, err)
	require.False(t, changed)
	require.Nil(t, retryBody)
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyBindsMaxOutputTokensToRejectionPhrase(t *testing.T) {
	body := []byte(`{"max_output_tokens":2048}`)
	responseBody := []byte(`{"error":{"code":"unsupported_parameter","message":"Unsupported parameter: max_output_tokens."}}`)

	retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, responseBody)

	require.NoError(t, err)
	require.True(t, changed)
	require.False(t, gjson.GetBytes(retryBody, "max_output_tokens").Exists())
}

func TestOpenAIGatewayService_APIKeyStripsAllIndexedNamespacesBeforeFirstForward(t *testing.T) {
	body := []byte(`{"model":"gpt-5.5","stream":false,"input":[{"type":"function_call","name":"first","namespace":"remove-first","arguments":"{}"},{"type":"custom_tool_call","name":"second","namespace":"remove-second","input":"{}"}]}`)
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		newOpenAIRejectedFieldTestResponse(http.StatusOK, `{"output":[],"usage":{"input_tokens":1,"output_tokens":1,"input_tokens_details":{"cached_tokens":0}}}`),
	}}

	result, err := newOpenAIRejectedFieldTestService(upstream).Forward(
		context.Background(),
		newOpenAIRejectedFieldTestContext(body),
		newOpenAIRejectedFieldTestAccount(),
		body,
	)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.Bodies, 1)
	require.False(t, gjson.GetBytes(upstream.Bodies[0], "input.0.namespace").Exists())
	require.False(t, gjson.GetBytes(upstream.Bodies[0], "input.1.namespace").Exists())
}

func TestOpenAIGatewayService_OpenAIHTTPStripsInputNamespacesBeforeFirstForward(t *testing.T) {
	accounts := []struct {
		name    string
		account *domain.Account
	}{
		{name: "oauth", account: newOpenAIOAuthNamespaceTestAccount()},
		{name: "apikey", account: newOpenAIRejectedFieldTestAccount()},
	}
	for _, tt := range accounts {
		for _, path := range []string{"/v1/responses", "/v1/responses/compact"} {
			t.Run(tt.name+path, func(t *testing.T) {
				body := []byte(`{"model":"gpt-5.5","stream":false,"instructions":"test","input":[{"type":"message","role":"user","namespace":"remove","content":[{"type":"input_text","text":"hello","namespace":"nested-keep"}]}]}`)
				upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
					newOpenAIRejectedFieldTestResponse(http.StatusOK, `{"id":"resp_namespace_ok","output":[],"usage":{"input_tokens":1,"output_tokens":1,"input_tokens_details":{"cached_tokens":0}}}`),
				}}
				c := newOpenAIRejectedFieldTestContext(body)
				c.Request.URL.Path = path

				result, err := newOpenAIRejectedFieldTestService(upstream).Forward(
					context.Background(),
					c,
					tt.account,
					body,
				)

				require.NoError(t, err)
				require.NotNil(t, result)
				require.Len(t, upstream.Bodies, 1, "namespace must be removed before the first upstream request")
				require.False(t, gjson.GetBytes(upstream.Bodies[0], "input.0.namespace").Exists())
				require.Equal(t, "nested-keep", gjson.GetBytes(upstream.Bodies[0], "input.0.content.0.namespace").String())
			})
		}
	}
}

func TestOpenAIGatewayService_RetriesExplicitMaxOutputTokensRejection(t *testing.T) {
	body := []byte(`{"model":"gpt-5.5","stream":false,"max_output_tokens":4096,"input":[{"type":"message","role":"user","content":{"max_output_tokens":"keep"}}]}`)
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		newOpenAIRejectedFieldTestResponse(http.StatusBadRequest, `{"error":{"code":"unsupported_parameter","message":"Unsupported parameter: max_output_tokens","param":"max_output_tokens","type":"invalid_request_error"}}`),
		newOpenAIRejectedFieldTestResponse(http.StatusOK, `{"output":[],"usage":{"input_tokens":1,"output_tokens":1,"input_tokens_details":{"cached_tokens":0}}}`),
	}}

	result, err := newOpenAIRejectedFieldTestService(upstream).Forward(
		context.Background(),
		newOpenAIRejectedFieldTestContext(body),
		newOpenAIRejectedFieldTestAccount(),
		body,
	)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.Bodies, 2)
	require.Equal(t, int64(4096), gjson.GetBytes(upstream.Bodies[0], "max_output_tokens").Int())
	require.False(t, gjson.GetBytes(upstream.Bodies[1], "max_output_tokens").Exists())
	require.Equal(t, "keep", gjson.GetBytes(upstream.Bodies[1], "input.0.content.max_output_tokens").String())
}

func TestOpenAIGatewayService_ComposesProactiveNamespaceStripWithRejectedFieldRetry(t *testing.T) {
	body := []byte(`{"model":"gpt-5.5","stream":false,"max_output_tokens":2048,"input":[{"type":"function_call","name":"first","namespace":"remove-first","arguments":"{}"},{"type":"custom_tool_call","name":"second","namespace":"remove-second","input":"{}"}]}`)
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		newOpenAIRejectedFieldTestResponse(http.StatusBadRequest, `{"error":{"code":"unsupported_parameter","message":"Unsupported parameter: max_output_tokens","param":"max_output_tokens"}}`),
		newOpenAIRejectedFieldTestResponse(http.StatusOK, `{"output":[],"usage":{"input_tokens":1,"output_tokens":1,"input_tokens_details":{"cached_tokens":0}}}`),
	}}

	result, err := newOpenAIRejectedFieldTestService(upstream).Forward(
		context.Background(),
		newOpenAIRejectedFieldTestContext(body),
		newOpenAIRejectedFieldTestAccount(),
		body,
	)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.Bodies, 2)
	for _, forwardedBody := range upstream.Bodies {
		require.False(t, gjson.GetBytes(forwardedBody, "input.0.namespace").Exists())
		require.False(t, gjson.GetBytes(forwardedBody, "input.1.namespace").Exists())
	}
	require.Equal(t, int64(2048), gjson.GetBytes(upstream.Bodies[0], "max_output_tokens").Int())
	require.False(t, gjson.GetBytes(upstream.Bodies[1], "max_output_tokens").Exists())
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyClearsStatusForWholeType(t *testing.T) {
	items := make([]string, 0, 11)
	for i := 0; i < 10; i++ {
		items = append(items, `{"type":"tool_search_output","status":"completed","call_id":"call_`+strconv.Itoa(i)+`","tools":[]}`)
	}
	items = append(items, `{"type":"message","role":"user","status":"completed","content":"hi"}`)
	body := []byte(`{"input":[` + strings.Join(items, ",") + `]}`)
	responseBody := []byte(`{"error":{"code":"unknown_parameter","message":"Unknown parameter: 'input[7].status'.","param":"input[7].status"}}`)

	retryBody, reason, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, responseBody)
	require.NoError(t, err)
	require.True(t, changed)
	require.NotEmpty(t, reason)
	for i := 0; i < 10; i++ {
		require.False(t, gjson.GetBytes(retryBody, "input."+strconv.Itoa(i)+".status").Exists())
		require.Equal(t, "call_"+strconv.Itoa(i), gjson.GetBytes(retryBody, "input."+strconv.Itoa(i)+".call_id").String())
	}
	require.Equal(t, "completed", gjson.GetBytes(retryBody, "input.10.status").String())
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyClearsUntypedStatusAtIndexOnly(t *testing.T) {
	body := []byte(`{"input":[{"status":"keep_a"},{"status":"remove"}]}`)
	responseBody := []byte(`{"error":{"code":"unknown_parameter","message":"Unknown parameter: 'input[1].status'.","param":"input[1].status"}}`)

	retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, responseBody)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "keep_a", gjson.GetBytes(retryBody, "input.0.status").String())
	require.False(t, gjson.GetBytes(retryBody, "input.1.status").Exists())
}

func newOpenAIRejectedFieldTestService(upstream *testutil.HttpUpstreamRecorder) *OpenAIGatewayService {
	return &OpenAIGatewayService{
		cfg: &config.Config{Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{Enabled: false},
		}},
		httpUpstream: upstream,
	}
}

func newOpenAIRejectedFieldTestContext(body []byte) *gin.Context {

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("User-Agent", "curl/8.0")
	return c
}

func newOpenAIRejectedFieldTestAccount() *domain.Account {
	return &domain.Account{
		ID:          5107,
		Name:        "responses-compatible",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Concurrency: 1,
		Credentials: map[string]any{
			"api_key":  "sk-test",
			"base_url": "https://compat.example",
		},
		Extra: map[string]any{
			openai_compat.ExtraKeyResponsesMode:      string(openai_compat.ResponsesSupportModeAuto),
			openai_compat.ExtraKeyResponsesSupported: true,
		},
		Status:      domain.StatusActive,
		Schedulable: true,
	}
}

func newOpenAIOAuthNamespaceTestAccount() *domain.Account {
	return &domain.Account{
		ID:          5108,
		Name:        "openai-oauth-namespace",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Concurrency: 1,
		Credentials: map[string]any{
			"access_token":       "oauth-token",
			"chatgpt_account_id": "chatgpt-account",
		},
		Status:      domain.StatusActive,
		Schedulable: true,
	}
}

func newOpenAIRejectedFieldTestResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyRemovesModelRejectedPromptCacheBreakpoint(t *testing.T) {
	tests := []struct {
		name         string
		body         []byte
		responseBody []byte
		removedPath  string
		preserved    string
		reason       string
	}{
		{
			name:         "top level",
			body:         []byte(`{"model":"gpt-5.6-sol","prompt_cache_breakpoint":{"type":"message_start"},"input":"hello"}`),
			responseBody: []byte(`{"error":{"code":"invalid_parameter","message":"prompt_cache_breakpoint is not supported on this model","param":"prompt_cache_breakpoint"}}`),
			removedPath:  "prompt_cache_breakpoint",
			preserved:    "input",
			reason:       "prompt_cache_breakpoint parameter rejection",
		},
		{
			name:         "indexed path from message",
			body:         []byte(`{"input":[{"type":"message","prompt_cache_breakpoint":{"type":"message_start"}},{"type":"message","prompt_cache_breakpoint":{"type":"message_end"}}]}`),
			responseBody: []byte(`{"error":{"code":"invalid_parameter","message":"input[1].prompt_cache_breakpoint is not supported on this model"}}`),
			removedPath:  "input.1.prompt_cache_breakpoint",
			preserved:    "input.0.prompt_cache_breakpoint",
			reason:       "indexed prompt_cache_breakpoint parameter rejection",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			retryBody, reason, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, tt.body, tt.responseBody)

			require.NoError(t, err)
			require.True(t, changed)
			require.Equal(t, tt.reason, reason)
			require.False(t, gjson.GetBytes(retryBody, tt.removedPath).Exists())
			require.True(t, gjson.GetBytes(retryBody, tt.preserved).Exists())
		})
	}
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyRejectsAmbiguousPromptCacheBreakpointErrors(t *testing.T) {
	body := []byte(`{"prompt_cache_breakpoint":{"type":"message_start"},"input":[{"type":"message","prompt_cache_breakpoint":{"type":"message_end"},"content":[{"type":"input_text","text":"hi","prompt_cache_breakpoint":{"mode":"explicit"}}]}]}`)
	tests := []struct {
		name         string
		responseBody []byte
	}{
		{
			name:         "structured param disagrees",
			responseBody: []byte(`{"error":{"code":"invalid_parameter","message":"input[0].prompt_cache_breakpoint is not supported on this model","param":"prompt_cache_breakpoint"}}`),
		},
		{
			name:         "index out of bounds",
			responseBody: []byte(`{"error":{"code":"invalid_parameter","message":"input[4].prompt_cache_breakpoint is not supported on this model","param":"input[4].prompt_cache_breakpoint"}}`),
		},
		{
			name:         "content path disagrees with param",
			responseBody: []byte(`{"error":{"code":"invalid_parameter","message":"input[0].content[0].prompt_cache_breakpoint is not supported on this model","param":"prompt_cache_breakpoint"}}`),
		},
		{
			name:         "content path disagrees on unknown_parameter",
			responseBody: []byte(`{"error":{"code":"unknown_parameter","message":"input[0].content[0].prompt_cache_breakpoint is not supported on this model","param":"prompt_cache_breakpoint"}}`),
		},
		{
			name:         "content index out of bounds",
			responseBody: []byte(`{"error":{"code":"invalid_parameter","message":"input[0].content[5].prompt_cache_breakpoint is not supported on this model","param":"input[0].content[5].prompt_cache_breakpoint"}}`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, tt.responseBody)

			require.NoError(t, err)
			require.False(t, changed)
			require.Nil(t, retryBody)
		})
	}
}

func TestOpenAIResponsesRejectedFieldRetryStateAllowsPromptCacheBreakpointVariantOnce(t *testing.T) {
	body := []byte(`{"input":[{"prompt_cache_breakpoint":{"type":"message_start"}}]}`)
	responseBody := []byte(`{"error":{"code":"invalid_parameter","message":"input[0].prompt_cache_breakpoint is not supported on this model","param":"input[0].prompt_cache_breakpoint"}}`)
	state := newOpenAIResponsesRejectedFieldRetryState(body)

	retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, responseBody)
	require.NoError(t, err)
	require.True(t, changed)
	require.True(t, state.Allow(retryBody))
	require.False(t, state.Allow(retryBody))
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyRemovesNestedPromptCacheBreakpoints(t *testing.T) {
	body := []byte(`{"model":"gpt-6.3-astra","prompt_cache_key":"k1","input":[{"role":"system","content":[{"type":"input_text","text":"sys1","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"input_text","text":"sys2","prompt_cache_breakpoint":{"mode":"explicit"}}]},{"role":"user","prompt_cache_breakpoint":{"mode":"explicit"},"content":[{"type":"input_text","text":"hi","prompt_cache_breakpoint":{"mode":"explicit"}}]},{"type":"function_call","call_id":"fc_1","name":"echo","arguments":"{\"prompt_cache_breakpoint\":true}"}]}`)

	t.Run("unqualified rejection removes nested breakpoints", func(t *testing.T) {
		for _, resp := range [][]byte{
			[]byte(`{"error":{"code":"invalid_parameter","message":"prompt_cache_breakpoint is not supported on this model","param":"prompt_cache_breakpoint"}}`),
			[]byte(`{"detail":"prompt_cache_breakpoint is not supported on this model"}`),
		} {
			retryBody, reason, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, resp)
			require.NoError(t, err)
			require.True(t, changed)
			require.Equal(t, "prompt_cache_breakpoint parameter rejection", reason)
			require.False(t, gjson.GetBytes(retryBody, "input.0.content.0.prompt_cache_breakpoint").Exists())
			require.False(t, gjson.GetBytes(retryBody, "input.0.content.1.prompt_cache_breakpoint").Exists())
			require.False(t, gjson.GetBytes(retryBody, "input.1.prompt_cache_breakpoint").Exists())
			require.False(t, gjson.GetBytes(retryBody, "input.1.content.0.prompt_cache_breakpoint").Exists())
			require.Equal(t, "sys1", gjson.GetBytes(retryBody, "input.0.content.0.text").String())
			require.Equal(t, "sys2", gjson.GetBytes(retryBody, "input.0.content.1.text").String())
			require.Equal(t, "k1", gjson.GetBytes(retryBody, "prompt_cache_key").String())
			require.Equal(t, `{"prompt_cache_breakpoint":true}`, gjson.GetBytes(retryBody, "input.2.arguments").String())
		}
	})

	t.Run("indexed content rejection clears content breakpoints in one pass", func(t *testing.T) {
		for _, resp := range [][]byte{
			[]byte(`{"error":{"code":"invalid_parameter","message":"input[0].content[0].prompt_cache_breakpoint is not supported on this model","param":"input[0].content[0].prompt_cache_breakpoint"}}`),
			[]byte(`{"error":{"code":"invalid_request_error","message":"input[0].content[1].prompt_cache_breakpoint is not supported on this model"}}`),
			[]byte(`{"error":{"code":"unknown_parameter","message":"Unknown parameter: 'input[0].content[0].prompt_cache_breakpoint'.","param":"input[0].content[0].prompt_cache_breakpoint"}}`),
		} {
			retryBody, reason, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, resp)
			require.NoError(t, err)
			require.True(t, changed)
			require.Equal(t, "indexed content prompt_cache_breakpoint parameter rejection", reason)
			require.False(t, gjson.GetBytes(retryBody, "input.0.content.0.prompt_cache_breakpoint").Exists())
			require.False(t, gjson.GetBytes(retryBody, "input.0.content.1.prompt_cache_breakpoint").Exists())
			require.False(t, gjson.GetBytes(retryBody, "input.1.content.0.prompt_cache_breakpoint").Exists())
			require.True(t, gjson.GetBytes(retryBody, "input.1.prompt_cache_breakpoint").Exists())
			require.Equal(t, `{"prompt_cache_breakpoint":true}`, gjson.GetBytes(retryBody, "input.2.arguments").String())
		}
	})
}

func TestOpenAIGatewayService_OAuthStripsNestedPromptCacheBreakpoints(t *testing.T) {
	body := []byte(`{"model":"gpt-6.3-astra","stream":false,"prompt_cache_key":"copilot-key","input":[{"role":"system","content":[{"type":"input_text","text":"sys1","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"input_text","text":"sys2","prompt_cache_breakpoint":{"mode":"explicit"}}]},{"role":"user","content":[{"type":"input_text","text":"hello"}]}]}`)
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		newOpenAIRejectedFieldTestResponse(http.StatusOK, `{"output":[],"usage":{"input_tokens":1,"output_tokens":1,"input_tokens_details":{"cached_tokens":0}}}`),
	}}

	result, err := newOpenAIRejectedFieldTestService(upstream).Forward(
		context.Background(),
		newOpenAIRejectedFieldTestContext(body),
		newOpenAIOAuthNamespaceTestAccount(),
		body,
	)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.Bodies, 1)
	require.Equal(t, "developer", gjson.GetBytes(upstream.Bodies[0], "input.0.role").String())
	require.False(t, gjson.GetBytes(upstream.Bodies[0], "input.0.content.0.prompt_cache_breakpoint").Exists())
	require.False(t, gjson.GetBytes(upstream.Bodies[0], "input.0.content.1.prompt_cache_breakpoint").Exists())
	require.Equal(t, "sys1", gjson.GetBytes(upstream.Bodies[0], "input.0.content.0.text").String())
	require.Equal(t, "sys2", gjson.GetBytes(upstream.Bodies[0], "input.0.content.1.text").String())
}

func TestOpenAIGatewayService_APIKeyRetriesRejectedNestedPromptCacheBreakpoints(t *testing.T) {
	body := []byte(`{"model":"gpt-6.3-astra","stream":false,"prompt_cache_key":"copilot-key","input":[{"role":"system","content":[{"type":"input_text","text":"sys1","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"input_text","text":"sys2","prompt_cache_breakpoint":{"mode":"explicit"}}]},{"role":"user","content":[{"type":"input_text","text":"hello"}]}]}`)
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		newOpenAIRejectedFieldTestResponse(http.StatusBadRequest, `{"error":{"code":"invalid_parameter","message":"prompt_cache_breakpoint is not supported on this model","param":"prompt_cache_breakpoint"}}`),
		newOpenAIRejectedFieldTestResponse(http.StatusOK, `{"output":[],"usage":{"input_tokens":1,"output_tokens":1,"input_tokens_details":{"cached_tokens":0}}}`),
	}}

	result, err := newOpenAIRejectedFieldTestService(upstream).Forward(
		context.Background(),
		newOpenAIRejectedFieldTestContext(body),
		newOpenAIRejectedFieldTestAccount(),
		body,
	)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.Bodies, 2)
	require.True(t, gjson.GetBytes(upstream.Bodies[0], "input.0.content.0.prompt_cache_breakpoint").Exists())
	require.True(t, gjson.GetBytes(upstream.Bodies[0], "input.0.content.1.prompt_cache_breakpoint").Exists())
	require.False(t, gjson.GetBytes(upstream.Bodies[1], "input.0.content.0.prompt_cache_breakpoint").Exists())
	require.False(t, gjson.GetBytes(upstream.Bodies[1], "input.0.content.1.prompt_cache_breakpoint").Exists())
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyAcceptsEitherCacheModelRejectionSignal(t *testing.T) {
	tests := []struct {
		name         string
		responseBody []byte
	}{
		{
			name:         "invalid parameter code",
			responseBody: []byte(`{"error":{"code":"invalid_parameter","message":"This optional cache hint cannot be used here","param":"prompt_cache_breakpoint"}}`),
		},
		{
			name:         "model rejection message",
			responseBody: []byte(`{"error":{"code":"invalid_request_error","message":"prompt_cache_breakpoint is not supported on this model","param":"prompt_cache_breakpoint"}}`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, []byte(`{"prompt_cache_breakpoint":true,"input":"keep"}`), tt.responseBody)

			require.NoError(t, err)
			require.True(t, changed)
			require.False(t, gjson.GetBytes(retryBody, "prompt_cache_breakpoint").Exists())
			require.Equal(t, "keep", gjson.GetBytes(retryBody, "input").String())
		})
	}
}

func TestResponsesRejectionRetriesDoNotReplayUsageOrRefillOnAccountSwitch(t *testing.T) {
	body := []byte(`{"max_output_tokens":64}`)
	reply := []byte(`{"error":{"code":"unsupported_parameter","param":"max_output_tokens"}}`)
	billed := []byte(`{"usage":{"input_tokens":3,"output_tokens":1},"error":{"code":"unsupported_parameter","param":"max_output_tokens"}}`)
	c := newOpenAIRejectedFieldTestContext(body)
	for _, caseData := range []struct {
		reply    []byte
		complete bool
	}{{reply, false}, {billed, true}, {reply[:len(reply)-1], true}} {
		var state *openAIResponsesRejectedFieldRetryState
		_, ok, err := retryCompatResponsesField(t.Context(), c, body, caseData.reply, caseData.complete, &state)
		require.NoError(t, err)
		require.False(t, ok)
	}
	for i := 0; i <= maxOpenAIResponsesRejectedFieldRetries; i++ {
		var state *openAIResponsesRejectedFieldRetryState
		_, ok, err := retryCompatResponsesField(t.Context(), c, body, reply, true, &state)
		require.NoError(t, err)
		require.Equal(t, i < maxOpenAIResponsesRejectedFieldRetries, ok)
	}
}

func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyRemovesExplicitlyRejectedTopLevelMaxToolCalls(t *testing.T) {
	body := []byte(`{"model":"gpt-5.4","max_tool_calls":1,"tools":[{"type":"web_search"}],"input":"keep"}`)
	responses := [][]byte{
		[]byte(`{"error":{"code":"unsupported_parameter","message":"Unsupported parameter: max_tool_calls","param":"max_tool_calls"}}`),
		[]byte(`{"error":{"type":"invalid_request_error","message":"Unsupported parameter: max_tool_calls"}}`),
		[]byte(`{"detail":"Unsupported parameter: max_tool_calls"}`),
		[]byte(`{"error":{"code":"unknown_parameter","message":"Unknown parameter: 'max_tool_calls'."}}`),
	}
	for _, responseBody := range responses {
		retryBody, reason, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, responseBody)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, "max_tool_calls parameter rejection", reason)
		require.False(t, gjson.GetBytes(retryBody, "max_tool_calls").Exists())
		require.Equal(t, "web_search", gjson.GetBytes(retryBody, "tools.0.type").String())
		require.Equal(t, "keep", gjson.GetBytes(retryBody, "input").String())
	}
}

func TestOpenAIGatewayService_APIKeyRetriesExplicitlyRejectedTopLevelMaxToolCalls(t *testing.T) {
	body := []byte(`{"model":"gpt-5.4","stream":false,"max_tool_calls":1,"tools":[{"type":"web_search"}],"input":"keep"}`)
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		newOpenAIRejectedFieldTestResponse(http.StatusBadRequest, `{"error":{"type":"invalid_request_error","message":"Unsupported parameter: max_tool_calls"}}`),
		newOpenAIRejectedFieldTestResponse(http.StatusOK, `{"output":[],"usage":{"input_tokens":1,"output_tokens":1,"input_tokens_details":{"cached_tokens":0}}}`),
	}}

	result, err := newOpenAIRejectedFieldTestService(upstream).Forward(
		context.Background(), newOpenAIRejectedFieldTestContext(body), newOpenAIRejectedFieldTestAccount(), body,
	)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.Bodies, 2)
	require.Equal(t, int64(1), gjson.GetBytes(upstream.Bodies[0], "max_tool_calls").Int())
	require.False(t, gjson.GetBytes(upstream.Bodies[1], "max_tool_calls").Exists())
	require.Equal(t, "web_search", gjson.GetBytes(upstream.Bodies[1], "tools.0.type").String())
	require.Equal(t, "keep", gjson.GetBytes(upstream.Bodies[1], "input").String())
}

func TestOpenAIGatewayService_OAuthPassthrough_PopulatesUpstreamModel(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, stream := range []bool{true, false} {
		name := "stream"
		if !stream {
			name = "non-stream"
		}
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(nil))
			c.Request.Header.Set("User-Agent", "codex_cli_rs/0.177.3")
			c.Request.Header.Set("Content-Type", "application/json")

			sse := strings.Join([]string{
				`event: response.completed`,
				`data: {"type":"response.completed","response":{"id":"resp_pass_model","model":"gpt-6.3-astra","status":"completed","output":[],"usage":{"input_tokens":12,"output_tokens":5}}}`,
				``,
				``,
			}, "\n")
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}, "x-request-id": []string{"rid_pass_model"}},
				Body:       io.NopCloser(strings.NewReader(sse)),
			}}

			svc := &OpenAIGatewayService{
				cfg:          &config.Config{Gateway: config.GatewayConfig{ForceCodexCLI: false}},
				httpUpstream: upstream,
			}
			account := &domain.Account{
				ID:          42,
				Name:        "openai-oauth-passthrough",
				Platform:    domain.PlatformOpenAI,
				Type:        domain.AccountTypeOAuth,
				Concurrency: 1,
				Credentials: map[string]any{
					"access_token":       "oauth-token",
					"chatgpt_account_id": "chatgpt-acc",
				},
				Extra:       map[string]any{"openai_passthrough": true},
				Status:      domain.StatusActive,
				Schedulable: true,
			}

			body := []byte(fmt.Sprintf(`{"model":"gpt-6.3-astra","stream":%t,"instructions":"test","input":[{"type":"text","text":"hi"}]}`, stream))
			result, err := svc.Forward(context.Background(), c, account, body)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, "gpt-6.3-astra", result.Model)
			require.True(t, result.HTTPPassthrough)
			require.Equal(t, "gpt-6.3-astra", result.UpstreamModel)
			require.Equal(t, "gpt-6.3-astra", result.UpstreamResponseModel)
			opsModel, exists := c.Get("ops_upstream_model")
			require.True(t, exists)
			require.Equal(t, "gpt-6.3-astra", opsModel)
		})
	}
}
