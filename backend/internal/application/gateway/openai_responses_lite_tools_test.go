//go:build unit

package gateway

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai_compat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestNormalizeOpenAIResponsesLiteTools_MovesNamespacesAndKeepsSupportedTools(t *testing.T) {
	reqBody := map[string]any{
		"model": "gpt-5.6-terra",
		"tools": []any{
			map[string]any{"type": "function", "name": "shell"},
			map[string]any{"type": "custom", "name": "exec"},
			map[string]any{"type": "tool_search"},
			map[string]any{"type": "namespace", "name": "collaboration", "tools": []any{
				map[string]any{"type": "function", "name": "spawn_agent"},
			}},
		},
		"input": []any{
			map[string]any{"type": "message", "role": "user", "content": "hello"},
			map[string]any{"type": "additional_tools", "role": "developer", "tools": []any{
				map[string]any{"type": "namespace", "name": "image_gen"},
				map[string]any{"type": "namespace", "name": "collaboration", "tools": []any{
					map[string]any{"type": "function", "name": "spawn_agent"},
				}},
			}},
		},
		"tool_choice": map[string]any{"type": "namespace", "name": "collaboration"},
	}

	changed, err := normalizeOpenAIResponsesLiteTools(reqBody)

	require.NoError(t, err)
	require.True(t, changed)
	tools := reqBody["tools"].([]any)
	require.Len(t, tools, 3)
	require.Equal(t, "function", tools[0].(map[string]any)["type"])
	require.Equal(t, "custom", tools[1].(map[string]any)["type"])
	require.Equal(t, "tool_search", tools[2].(map[string]any)["type"])
	input := reqBody["input"].([]any)
	require.Len(t, input, 2)
	additional := input[1].(map[string]any)["tools"].([]any)
	require.Len(t, additional, 2)
	require.Equal(t, "image_gen", additional[0].(map[string]any)["name"])
	require.Equal(t, "collaboration", additional[1].(map[string]any)["name"], "existing namespace must not be duplicated")
	require.Equal(t, map[string]any{"type": "namespace", "name": "collaboration"}, reqBody["tool_choice"])
}

func TestNormalizeOpenAIResponsesLiteTools_RejectsConflictingAdditionalTool(t *testing.T) {
	reqBody := map[string]any{
		"tools": []any{map[string]any{
			"type":  "namespace",
			"name":  "collaboration",
			"tools": []any{map[string]any{"type": "function", "name": "spawn_agent"}},
		}},
		"input": []any{map[string]any{
			"type": "additional_tools",
			"tools": []any{map[string]any{
				"type":  "namespace",
				"name":  "collaboration",
				"tools": []any{map[string]any{"type": "function", "name": "send_message"}},
			}},
		}},
	}

	changed, err := normalizeOpenAIResponsesLiteTools(reqBody)

	require.ErrorContains(t, err, `conflicts with migrated tool type "namespace" name "collaboration"`)
	require.False(t, changed)
	require.Len(t, reqBody["tools"], 1, "conflicts must not partially remove top-level tools")
}

func TestNormalizeOpenAIResponsesLiteTools_DeduplicatesAcrossAdditionalToolItems(t *testing.T) {
	namespace := map[string]any{
		"type":  "namespace",
		"name":  "collaboration",
		"tools": []any{map[string]any{"type": "function", "name": "spawn_agent"}},
	}
	reqBody := map[string]any{
		"tools": []any{namespace},
		"input": []any{
			map[string]any{
				"type":  "additional_tools",
				"tools": []any{map[string]any{"type": "custom", "name": "exec"}},
			},
			map[string]any{
				"type":  "additional_tools",
				"tools": []any{namespace},
			},
		},
	}

	changed, err := normalizeOpenAIResponsesLiteTools(reqBody)

	require.NoError(t, err)
	require.True(t, changed)
	require.NotContains(t, reqBody, "tools")
	input := reqBody["input"].([]any)
	require.Len(t, input[0].(map[string]any)["tools"], 1)
	require.Len(t, input[1].(map[string]any)["tools"], 1)
}

func TestNormalizeOpenAIResponsesLiteTools_ConvertsStringInput(t *testing.T) {
	reqBody := map[string]any{
		"input": "hello",
		"tools": []any{map[string]any{
			"type": "namespace",
			"name": "collaboration",
		}},
	}

	changed, err := normalizeOpenAIResponsesLiteTools(reqBody)

	require.NoError(t, err)
	require.True(t, changed)
	require.NotContains(t, reqBody, "tools")
	input := reqBody["input"].([]any)
	require.Len(t, input, 2)
	require.Equal(t, "message", input[0].(map[string]any)["type"])
	require.Equal(t, "hello", input[0].(map[string]any)["content"])
	require.Equal(t, "additional_tools", input[1].(map[string]any)["type"])
}

func TestNormalizeOpenAIResponsesLiteTools_KeepsSupportedTopLevelTools(t *testing.T) {
	reqBody := map[string]any{
		"reasoning": map[string]any{"context": "all_turns"},
		"tools": []any{
			map[string]any{"type": "function", "name": "shell"},
			map[string]any{"type": "custom", "name": "exec"},
			map[string]any{"type": "tool_search"},
			"custom shorthand",
		},
	}

	changed, err := normalizeOpenAIResponsesLiteTools(reqBody)

	require.NoError(t, err)
	require.True(t, changed)
	require.Len(t, reqBody["tools"], 4)
	require.Equal(t, false, reqBody["parallel_tool_calls"])
}

func TestNormalizeOpenAIResponsesLiteTools_ForcesParallelToolCallsFalse(t *testing.T) {
	for _, body := range []map[string]any{
		{"tools": []any{map[string]any{"type": "function", "name": "shell"}}, "parallel_tool_calls": true},
		{"input": []any{map[string]any{"type": "additional_tools", "tools": []any{map[string]any{"type": "function", "name": "shell"}}}}, "parallel_tool_calls": true},
	} {
		changed, err := normalizeOpenAIResponsesLiteTools(body)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, false, body["parallel_tool_calls"])
	}
}

func TestNormalizeOpenAIResponsesLiteToolsRejectsNonBooleanParallelFlag(t *testing.T) {
	body := map[string]any{"parallel_tool_calls": "false", "tools": []any{map[string]any{"type": "function", "name": "shell"}}}
	changed, err := normalizeOpenAIResponsesLiteTools(body)
	require.ErrorContains(t, err, "parallel_tool_calls to be a boolean")
	require.False(t, changed)
}

func TestNormalizeOpenAIResponsesLitePayloadForAccount_APIKeyPinsParallelCalls(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	body := []byte(`{"model":"gpt-5.6","parallel_tool_calls":true,"tools":[{"type":"function","name":"shell"}]}`)

	updated, changed, err := normalizeOpenAIResponsesLitePayloadForAccount(body, account)

	require.NoError(t, err)
	require.True(t, changed)
	require.False(t, gjson.GetBytes(updated, "parallel_tool_calls").Bool())
	require.True(t, gjson.GetBytes(updated, "tools.0").Exists())
}

func TestNormalizeOpenAIResponsesLitePayloadForAccount_APIKeyPreservesNumbersAndValidatesFlag(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	body := []byte(`{"model":"gpt-5.6","parallel_tool_calls":"true","temperature":0.123456789012345678}`)

	updated, changed, err := normalizeOpenAIResponsesLitePayloadForAccount(body, account)

	require.ErrorContains(t, err, "parallel_tool_calls to be a boolean")
	require.False(t, changed)
	require.Equal(t, body, updated)
}

func TestNormalizeOpenAIResponsesLiteParallelPayload_PreservesLargeNumbers(t *testing.T) {
	body := []byte(`{"model":"gpt-5.6","sequence":900719925474099312345,"parallel_tool_calls":true}`)
	updated, changed, err := normalizeOpenAIResponsesLiteParallelToolCallsPayload(body)

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "900719925474099312345", gjson.GetBytes(updated, "sequence").Raw)
	require.False(t, gjson.GetBytes(updated, "parallel_tool_calls").Bool())
}

func TestNormalizeOpenAIResponsesLitePayloadForAccount_NonOpenAIIsNoop(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey}
	body := []byte(`{"parallel_tool_calls":true}`)

	updated, changed, err := normalizeOpenAIResponsesLitePayloadForAccount(body, account)

	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, body, updated)
}

func TestNormalizeOpenAIResponsesLiteTools_EnsuresReasoningContext(t *testing.T) {
	tests := []struct {
		name      string
		reasoning any
	}{
		{name: "missing"},
		{name: "missing context", reasoning: map[string]any{"effort": "high"}},
		{name: "wrong context", reasoning: map[string]any{"effort": "medium", "context": "current_turn"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqBody := map[string]any{"input": "hello"}
			if tt.reasoning != nil {
				reqBody["reasoning"] = tt.reasoning
			}

			changed, err := normalizeOpenAIResponsesLiteTools(reqBody)

			require.NoError(t, err)
			require.True(t, changed)
			reasoning := reqBody["reasoning"].(map[string]any)
			require.Equal(t, "all_turns", reasoning["context"])
			if tt.name != "missing" {
				require.Equal(t, tt.reasoning.(map[string]any)["effort"], reasoning["effort"])
			}
		})
	}
}

func TestNormalizeOpenAIResponsesLiteTools_RejectsNonObjectReasoning(t *testing.T) {
	reqBody := map[string]any{"reasoning": "high"}

	changed, err := normalizeOpenAIResponsesLiteTools(reqBody)

	require.ErrorContains(t, err, "reasoning to be an object")
	require.False(t, changed)
	require.Equal(t, "high", reqBody["reasoning"])
}

func TestNormalizeOpenAIResponsesLiteTools_RejectsUnsupportedTools(t *testing.T) {
	tests := []struct {
		name string
		tool map[string]any
		want string
	}{
		{name: "hosted web search", tool: map[string]any{"type": "web_search"}, want: `top-level tool type "web_search"`},
		{name: "hosted image generation", tool: map[string]any{"type": "image_generation"}, want: `top-level tool type "image_generation"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqBody := map[string]any{"tools": []any{tt.tool}}
			changed, err := normalizeOpenAIResponsesLiteTools(reqBody)
			require.ErrorContains(t, err, tt.want)
			require.False(t, changed)
			require.Len(t, reqBody["tools"], 1, "validation errors must not partially mutate tools")
		})
	}
}

func TestNormalizeOpenAIResponsesLiteToolsPayload_PreservesResponseCreateShape(t *testing.T) {
	body := []byte(`{
		"type":"response.create",
		"model":"gpt-5.6-terra",
		"client_metadata":{"ws_request_header_x_openai_internal_codex_responses_lite":"true"},
		"input":[{"type":"message","role":"user","content":"hello"}],
		"tools":[{"type":"namespace","name":"collaboration","tools":[{"type":"function","name":"spawn_agent"}]}],
		"tool_choice":{"type":"namespace","name":"collaboration"}
	}`)

	updated, changed, err := normalizeOpenAIResponsesLiteToolsPayload(body)

	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "response.create", gjson.GetBytes(updated, "type").String())
	require.False(t, gjson.GetBytes(updated, "tools").Exists())
	require.Equal(t, "collaboration", gjson.GetBytes(updated, `input.#(type=="additional_tools").tools.0.name`).String())
	require.Equal(t, "namespace", gjson.GetBytes(updated, "tool_choice.type").String())
}

func TestApplyCodexOAuthTransform_PreservesLiteNamespaceToolChoice(t *testing.T) {
	reqBody := map[string]any{
		"model": "gpt-5.6-terra",
		"input": []any{map[string]any{
			"type": "additional_tools",
			"tools": []any{map[string]any{
				"type": "namespace",
				"name": "collaboration",
			}},
		}},
		"tool_choice": map[string]any{"type": "namespace", "name": "collaboration"},
	}

	applyCodexOAuthTransform(reqBody, true, false)

	require.Equal(t, map[string]any{"type": "namespace", "name": "collaboration"}, reqBody["tool_choice"])
}

func TestOpenAIGatewayServiceForward_NormalizesResponsesLiteToolsForOAuth(t *testing.T) {

	for _, passthrough := range []bool{false, true} {
		name := "managed"
		if passthrough {
			name = "passthrough"
		}
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(nil))
			c.Request.Header.Set("User-Agent", "codex_cli_rs/0.144.1")
			c.Request.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader(
					"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_lite\",\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n" +
						"data: [DONE]\n\n",
				)),
			}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			account := &domain.Account{
				ID: 501, Name: "responses-lite", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
				Concurrency: 1, Status: domain.StatusActive, Schedulable: true, RateMultiplier: f64p(1),
				Credentials: map[string]any{"access_token": "oauth-token", "chatgpt_account_id": "chatgpt-account"},
				Extra:       map[string]any{"openai_passthrough": passthrough},
			}
			body := []byte(`{
				"model":"gpt-5.6-terra","stream":true,"instructions":"test",
				"reasoning":{"effort":"high","context":"current_turn"},
				"tools":[
					{"type":"function","name":"shell","parameters":{"type":"object"}},
					{"type":"custom","name":"exec"},
					{"type":"tool_search"},
					{"type":"namespace","name":"collaboration","tools":[{"type":"function","name":"spawn_agent","parameters":{"type":"object"}}]}
				],
				"input":[{"type":"message","role":"user","content":"hello"}],
				"tool_choice":{"type":"namespace","name":"collaboration"}
			}`)

			result, err := svc.Forward(context.Background(), c, account, body)

			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, "true", upstream.LastReq.Header.Get(gatewayprotocol.ResponsesLiteHeader))
			require.Equal(t, "high", gjson.GetBytes(upstream.LastBody, "reasoning.effort").String())
			require.Equal(t, "all_turns", gjson.GetBytes(upstream.LastBody, "reasoning.context").String())
			require.False(t, gjson.GetBytes(upstream.LastBody, `tools.#(type=="namespace")`).Exists())
			require.Equal(t, "shell", gjson.GetBytes(upstream.LastBody, `tools.#(type=="function").name`).String())
			require.Equal(t, "exec", gjson.GetBytes(upstream.LastBody, `tools.#(type=="custom").name`).String())
			require.True(t, gjson.GetBytes(upstream.LastBody, `tools.#(type=="tool_search")`).Exists())
			require.Equal(t, "collaboration", gjson.GetBytes(upstream.LastBody, `input.#(type=="additional_tools").tools.0.name`).String())
			require.Equal(t, "namespace", gjson.GetBytes(upstream.LastBody, "tool_choice.type").String())
			require.Equal(t, "collaboration", gjson.GetBytes(upstream.LastBody, "tool_choice.name").String())
		})
	}
}

func newTestResponsesLiteChatUpstreamResponse() *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(
			"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_lite_cc\",\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"ok\"}]}],\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n" +
				"data: [DONE]\n\n",
		)),
	}
}

func TestOpenAIGatewayServiceForwardAsChatCompletions_NormalizesResponsesLiteForOAuth(t *testing.T) {

	newAccount := func() *domain.Account {
		return &domain.Account{
			ID: 601, Name: "cc-responses-lite-oauth", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
			Concurrency: 1, Status: domain.StatusActive, Schedulable: true, RateMultiplier: f64p(1),
			Credentials: map[string]any{"access_token": "oauth-token", "chatgpt_account_id": "chatgpt-account"},
		}
	}

	t.Run("with reasoning_effort and parallel_tool_calls", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(nil))
		c.Request.Header.Set("User-Agent", "codex_cli_rs/0.144.1")
		c.Request.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")

		upstream := &testutil.HttpUpstreamRecorder{Resp: newTestResponsesLiteChatUpstreamResponse()}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		body := []byte(`{
			"model":"gpt-5.6-terra",
			"stream":false,
			"reasoning_effort":"low",
			"parallel_tool_calls":true,
			"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}],
			"messages":[{"role":"user","content":"hello"}]
		}`)

		result, err := svc.ForwardAsChatCompletions(context.Background(), c, newAccount(), body, "", "")

		require.NoError(t, err)
		require.NotNil(t, result)
		require.NotNil(t, upstream.LastReq)
		require.Equal(t, "true", upstream.LastReq.Header.Get(gatewayprotocol.ResponsesLiteHeader))
		require.Equal(t, "all_turns", gjson.GetBytes(upstream.LastBody, "reasoning.context").String())
		require.Equal(t, "low", gjson.GetBytes(upstream.LastBody, "reasoning.effort").String())
		require.Equal(t, gjson.False, gjson.GetBytes(upstream.LastBody, "parallel_tool_calls").Type)
		require.Equal(t, "lookup", gjson.GetBytes(upstream.LastBody, `tools.#(type=="function").name`).String())
	})

	t.Run("without reasoning_effort", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(nil))
		c.Request.Header.Set("User-Agent", "codex_cli_rs/0.144.1")
		c.Request.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")

		upstream := &testutil.HttpUpstreamRecorder{Resp: newTestResponsesLiteChatUpstreamResponse()}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		body := []byte(`{
			"model":"gpt-5.6-terra",
			"stream":false,
			"messages":[{"role":"user","content":"hello"}]
		}`)

		result, err := svc.ForwardAsChatCompletions(context.Background(), c, newAccount(), body, "", "")

		require.NoError(t, err)
		require.NotNil(t, result)
		require.NotNil(t, upstream.LastReq)
		require.Equal(t, "true", upstream.LastReq.Header.Get(gatewayprotocol.ResponsesLiteHeader))
		require.Equal(t, "all_turns", gjson.GetBytes(upstream.LastBody, "reasoning.context").String())
		require.False(t, gjson.GetBytes(upstream.LastBody, "reasoning.effort").Exists())
		require.Equal(t, gjson.False, gjson.GetBytes(upstream.LastBody, "parallel_tool_calls").Type)
	})

	t.Run("responses-shaped web_search_call history respects Lite mode", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(nil))
		c.Request.Header.Set("User-Agent", "codex_cli_rs/0.144.1")
		c.Request.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")

		upstream := &testutil.HttpUpstreamRecorder{Resp: newTestResponsesLiteChatUpstreamResponse()}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		body := []byte(`{
			"model":"gpt-5.6-terra",
			"stream":false,
			"input":[
				{"type":"message","role":"user","content":"search news"},
				{"type":"web_search_call","status":"completed"}
			]
		}`)

		result, err := svc.ForwardAsChatCompletions(context.Background(), c, newAccount(), body, "", "")

		require.NoError(t, err)
		require.NotNil(t, result)
		require.NotNil(t, upstream.LastReq)
		require.Equal(t, "true", upstream.LastReq.Header.Get(gatewayprotocol.ResponsesLiteHeader))
		require.Equal(t, "all_turns", gjson.GetBytes(upstream.LastBody, "reasoning.context").String())
		require.Equal(t, gjson.False, gjson.GetBytes(upstream.LastBody, "parallel_tool_calls").Type)
		require.False(t, gjson.GetBytes(upstream.LastBody, `tools.#(type=="web_search")`).Exists())
		require.Equal(t, "web_search", gjson.GetBytes(upstream.LastBody, `input.#(type=="additional_tools").tools.0.type`).String())
	})
}

func TestOpenAIGatewayServiceForwardAsChatCompletions_WithoutLiteHeaderUnchanged(t *testing.T) {

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(nil))
	c.Request.Header.Set("User-Agent", "codex_cli_rs/0.144.1")

	upstream := &testutil.HttpUpstreamRecorder{Resp: newTestResponsesLiteChatUpstreamResponse()}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &domain.Account{
		ID: 602, Name: "cc-no-lite-oauth", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Concurrency: 1, Status: domain.StatusActive, Schedulable: true, RateMultiplier: f64p(1),
		Credentials: map[string]any{"access_token": "oauth-token", "chatgpt_account_id": "chatgpt-account"},
	}
	body := []byte(`{
		"model":"gpt-5.6-terra",
		"stream":false,
		"messages":[{"role":"user","content":"hello"}]
	}`)

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")

	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, upstream.LastReq)
	require.Empty(t, upstream.LastReq.Header.Get(gatewayprotocol.ResponsesLiteHeader))
	require.False(t, gjson.GetBytes(upstream.LastBody, "reasoning.context").Exists())
	require.False(t, gjson.GetBytes(upstream.LastBody, "parallel_tool_calls").Exists())
}

func TestOpenAIGatewayServiceForwardAsChatCompletions_ResponsesLiteAPIKeyForceResponses(t *testing.T) {

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(nil))
	c.Request.Header.Set("User-Agent", "codex_cli_rs/0.144.1")
	c.Request.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")

	upstream := &testutil.HttpUpstreamRecorder{Resp: newTestResponsesLiteChatUpstreamResponse()}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &domain.Account{
		ID: 603, Name: "cc-responses-lite-apikey", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Concurrency: 1, Status: domain.StatusActive, Schedulable: true, RateMultiplier: f64p(1),
		Credentials: map[string]any{"api_key": "sk-test"},
		Extra: map[string]any{
			openai_compat.ExtraKeyResponsesMode: string(openai_compat.ResponsesSupportModeForceResponses),
		},
	}
	body := []byte(`{
		"model":"gpt-5.6-terra",
		"stream":false,
		"parallel_tool_calls":true,
		"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}],
		"messages":[{"role":"user","content":"hello"}]
	}`)

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")

	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, upstream.LastReq)
	require.Equal(t, "true", upstream.LastReq.Header.Get(gatewayprotocol.ResponsesLiteHeader))
	require.Equal(t, gjson.False, gjson.GetBytes(upstream.LastBody, "parallel_tool_calls").Type)
	require.False(t, gjson.GetBytes(upstream.LastBody, "reasoning.context").Exists())
}

func TestOpenAIGatewayServiceForwardAsChatCompletions_RejectsInvalidResponsesLitePayloadLocally(t *testing.T) {

	account := &domain.Account{
		ID: 604, Name: "cc-responses-lite-invalid", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Concurrency: 1, Status: domain.StatusActive, Schedulable: true, RateMultiplier: f64p(1),
		Credentials: map[string]any{"access_token": "oauth-token", "chatgpt_account_id": "chatgpt-account"},
	}

	cases := []struct {
		name      string
		body      string
		wantParam string
		wantMsg   string
	}{
		{
			name:      "chat completions with web_search_options",
			body:      `{"model":"gpt-5.6-terra","stream":false,"web_search_options":{},"messages":[{"role":"user","content":"hello"}]}`,
			wantParam: "tools",
			wantMsg:   `top-level tool type "web_search"`,
		},
		{
			name:      "responses-shaped malformed parallel_tool_calls",
			body:      `{"model":"gpt-5.6-terra","input":[{"type":"message","role":"user","content":"hello"}],"parallel_tool_calls":null}`,
			wantParam: "parallel_tool_calls",
			wantMsg:   "parallel_tool_calls to be a boolean",
		},
		{
			name:      "responses-shaped malformed reasoning",
			body:      `{"model":"gpt-5.6-terra","input":[{"type":"message","role":"user","content":"hello"}],"reasoning":"high"}`,
			wantParam: "reasoning",
			wantMsg:   "reasoning to be an object",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(nil))
			c.Request.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")

			upstream := &testutil.HttpUpstreamRecorder{}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}

			result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, []byte(tc.body), "", "")

			require.ErrorContains(t, err, tc.wantMsg)
			require.Nil(t, result)
			require.Nil(t, upstream.LastReq)
			require.True(t, ops.IsResponseCommitted(c))
			require.Equal(t, http.StatusBadRequest, rec.Code)
			require.Equal(t, "invalid_request_error", gjson.Get(rec.Body.String(), "error.type").String())
			require.Equal(t, tc.wantParam, gjson.Get(rec.Body.String(), "error.param").String())
			require.Contains(t, gjson.Get(rec.Body.String(), "error.message").String(), tc.wantMsg)
		})
	}

	t.Run("writes SSE error frame when SSE already started", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(nil))
		c.Request.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = c.Writer.WriteString(": keepalive\n\n")
		c.Writer.Flush()

		upstream := &testutil.HttpUpstreamRecorder{}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		body := []byte(`{"model":"gpt-5.6-terra","stream":true,"web_search_options":{},"messages":[{"role":"user","content":"hello"}]}`)

		result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")

		require.ErrorContains(t, err, `top-level tool type "web_search"`)
		require.Nil(t, result)
		require.Nil(t, upstream.LastReq)
		require.True(t, ops.IsResponseCommitted(c))
		require.Contains(t, rec.Body.String(), "data: {")
		require.Contains(t, rec.Body.String(), `"type":"invalid_request_error"`)
	})
}

func TestOpenAIGatewayServiceForwardAsChatCompletions_MappedGPT55StripsLiteHeader(t *testing.T) {

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(nil))
	c.Request.Header.Set("User-Agent", "codex_cli_rs/0.144.1")
	c.Request.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")

	upstream := &testutil.HttpUpstreamRecorder{Resp: newTestResponsesLiteChatUpstreamResponse()}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &domain.Account{
		ID: 605, Name: "cc-mapped-gpt55", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Concurrency: 1, Status: domain.StatusActive, Schedulable: true, RateMultiplier: f64p(1),
		Credentials: map[string]any{
			"access_token":       "oauth-token",
			"chatgpt_account_id": "chatgpt-account",
			"model_mapping":      map[string]any{"gpt-5.6-terra": "gpt-5.5"},
		},
	}
	body := []byte(`{
		"model":"gpt-5.6-terra",
		"stream":false,
		"messages":[{"role":"user","content":"hello"}]
	}`)

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")

	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, upstream.LastReq)
	require.Equal(t, "gpt-5.5", gjson.GetBytes(upstream.LastBody, "model").String())
	require.Equal(t, "all_turns", gjson.GetBytes(upstream.LastBody, "reasoning.context").String())
	require.Equal(t, gjson.False, gjson.GetBytes(upstream.LastBody, "parallel_tool_calls").Type)
	require.Empty(t, upstream.LastReq.Header.Get(gatewayprotocol.ResponsesLiteHeader))
	require.Equal(t, "true", c.GetHeader(gatewayprotocol.ResponsesLiteHeader))
}
