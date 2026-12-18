//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGPT63PublicPersistentReasoning(t *testing.T) {
	const model = "gpt-6.3-astra"
	body := []byte(`{"model":"gpt-6.3-astra","tools":[{"type":"clock"}],"reasoning":{"summary":"auto","experimental":{"persistent":{"deadline":"24h"}}}}`)
	const capped = `{"model":"gpt-6.3-astra","tools":[{"type":"clock"}],"reasoning":{"summary":"auto","effort":"high"}}`
	unbounded, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "", nil, ReasoningEffortOverLimitDeny)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, body, unbounded)

	denied, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "max", nil, ReasoningEffortOverLimitDeny)
	require.True(t, IsReasoningEffortPolicyDenied(err))
	require.False(t, changed)
	require.Equal(t, body, denied)

	result, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "high", nil, ReasoningEffortOverLimitDowngrade)
	require.NoError(t, err)
	require.True(t, changed)
	require.JSONEq(t, capped, string(result))
	again, changed, err := ApplyOpenAIReasoningEffortPolicy(result, "high", nil, ReasoningEffortOverLimitDowngrade)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, result, again)

	frame := []byte(`{"type":"response.create","reasoning":{"experimental":{"persistent":{"deadline":"24h"},"other":true}}}`)
	hooks := &openaiws.OpenAIWSIngressHooks{MaxReasoningEffort: "high", MaxReasoningEffortOverLimit: ReasoningEffortOverLimitDowngrade}
	got, err := strictAstraTestGateway().prepareGPT63WS(nil, frame, model, hooks)
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"response.create","reasoning":{"effort":"high","experimental":{"other":true}}}`, string(got))
	unchanged, err := strictAstraTestGateway().prepareGPT63WS(nil, frame, "gpt-6.2-astra", hooks)
	require.NoError(t, err)
	require.Equal(t, frame, unchanged)
}

func TestGPT63CompatHTTPRejectsDisabledReasoning(t *testing.T) {
	const model = "gpt-6.3-astra"
	for _, protocol := range []string{"chat", "responses", "messages"} {
		for _, effort := range []string{"none", "minimal"} {
			t.Run(protocol+"_"+effort, func(t *testing.T) {
				var body string
				switch protocol {
				case "chat":
					body = fmt.Sprintf(`{"model":"public","reasoning_effort":%q,"messages":[{"role":"user","content":"hi"}]}`, effort)
				case "responses":
					body = fmt.Sprintf(`{"model":"public","reasoning":{"effort":%q},"input":"hi"}`, effort)
				case "messages":
					body = fmt.Sprintf(`{"model":"public","output_config":{"effort":%q},"messages":[{"role":"user","content":"hi"}],"max_tokens":100}`, effort)
				}
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+protocol, strings.NewReader(body))
				account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"public": model}}}
				svc := strictAstraTestGateway()
				var err error
				switch protocol {
				case "chat":
					_, err = svc.forwardAsRawChatCompletions(context.Background(), c, account, []byte(body), "")
				case "responses":
					_, err = svc.forwardResponsesViaRawChatCompletions(context.Background(), c, account, []byte(body), time.Now())
				case "messages":
					_, err = svc.forwardAnthropicViaRawChatCompletions(context.Background(), c, account, []byte(body), "")
				}
				require.ErrorContains(t, err, "does not support reasoning effort")
				require.Equal(t, http.StatusBadRequest, recorder.Code)
			})
		}
	}
}

func TestGPT63StrictReasoningPreservesLegacyDefaultAndCanBeEnabled(t *testing.T) {
	body := []byte(`{"model":"gpt-6.3-astra","reasoning":{"effort":"minimal"},"input":"hi"}`)
	account := rawChatCompletionsTestAccount()
	legacy := &OpenAIGatewayService{cfg: &config.Config{}}
	got, err := legacy.prepareGPT63HTTP(context.Background(), nil, account, body, "gpt-6.3-astra", gpt63Responses, nil)
	require.NoError(t, err)
	require.Equal(t, body, got)

	strict := strictAstraTestGateway()
	_, err = strict.prepareGPT63HTTP(context.Background(), nil, account, body, "gpt-6.3-astra", gpt63Responses, nil)
	require.ErrorContains(t, err, "does not support reasoning effort")
}

func TestGPT63WebSocketResolvedModel(t *testing.T) {
	const dated = "gpt-6.3-astra-2026-12-11"
	for _, effort := range []string{"none", "minimal"} {
		body := []byte(fmt.Sprintf(`{"type":"response.create","reasoning":{"effort":%q}}`, effort))
		_, err := strictAstraTestGateway().prepareGPT63WS(nil, body, dated, nil)
		require.ErrorContains(t, err, "does not support reasoning effort")
	}
	body := []byte(`{"type":"response.create","temperature":0.4,"reasoning":{"effort":"disabled"}}`)
	normalized, err := strictAstraTestGateway().prepareGPT63WS(nil, body, dated, nil)
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"response.create","reasoning":{"effort":"disabled"}}`, string(normalized))
	unchanged, err := strictAstraTestGateway().prepareGPT63WS(nil, body, "gpt-4o", nil)
	require.NoError(t, err)
	require.Equal(t, body, unchanged)
}

func TestGPT63NativeResponsesOutbound(t *testing.T) {
	const dated = "gpt-6.3-astra-2026-12-11"
	for _, route := range []string{"native", "relay", "passthrough"} {
		for _, effort := range []string{"none", "minimal", "high", "disabled"} {
			t.Run(route+"/"+effort, func(t *testing.T) {
				account := rawChatCompletionsTestAccount()
				model := dated
				switch route {
				case "native":
					account.Credentials["base_url"] = "https://api.openai.com"
				case "relay":
					model = "public"
					account.Credentials["model_mapping"] = map[string]any{model: dated}
				case "passthrough":
					account.Extra = map[string]any{"openai_passthrough": true}
				}
				body := []byte(fmt.Sprintf(`{"model":%q,"input":"hi","reasoning":{"effort":%q},"temperature":0.4,"top_p":0.8,"logprobs":true,"top_logprobs":2,"include":["message.output_text.logprobs","reasoning.encrypted_content"]}`, model, effort))
				capture := &testutil.HttpUpstreamRecorder{Err: errors.New("capture outbound request")}
				gateway := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: capture}
				gateway.cfg.Gateway.OpenAIGPT63StrictReasoning = true
				request := astraTestContext("/v1/responses", body)
				_, err := gateway.Forward(context.Background(), request, account, body)
				if effort == "none" || effort == "minimal" {
					require.Empty(t, capture.Requests)
					require.ErrorContains(t, err, "does not support reasoning effort")
					require.Equal(t, http.StatusBadRequest, request.Writer.Status())
					return
				}
				require.NotNil(t, capture.LastReq)
				var outbound map[string]any
				require.NoError(t, json.Unmarshal(capture.LastBody, &outbound))
				require.Equal(t, dated, outbound["model"])
				if effort == "disabled" {
					require.NotContains(t, outbound["reasoning"], "effort")
					require.Equal(t, "24h", gjson.GetBytes(capture.LastBody, "reasoning.experimental.persistent.deadline").Str)
					require.Equal(t, "clock", gjson.GetBytes(capture.LastBody, "tools.0.type").Str)
				} else {
					require.Equal(t, effort, outbound["reasoning"].(map[string]any)["effort"])
				}
				require.Equal(t, []any{"reasoning.encrypted_content"}, outbound["include"])
				for _, key := range []string{"temperature", "top_p", "logprobs", "top_logprobs"} {
					require.NotContains(t, outbound, key)
				}
			})
		}
	}
}

func TestGPT63RawChatSampling(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		model    string
		fallback bool
		keep     bool
	}{
		{name: "direct", model: "gpt-6.3-astra"},
		{name: "fallback", model: "gpt-6.3-astra-2026-12-11", fallback: true},
		{name: "unrelated", model: "gpt-4o", keep: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			body := []byte(`{"model":"public","messages":[{"role":"user","content":"hi"}],"reasoning_effort":"high","temperature":0.3,"top_p":0.8,"logprobs":true,"top_logprobs":2}`)
			account := rawChatCompletionsTestAccount()
			account.Credentials["model_mapping"] = map[string]any{"public": testCase.model}
			captured := &testutil.HttpUpstreamRecorder{}
			if testCase.fallback {
				captured.Responses = append(captured.Responses, &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"not found"}}`)),
				})
			}
			captured.Responses = append(captured.Responses, &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"id":"chatcmpl_1","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`)),
			})
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: captured}
			request := astraTestContext("/v1/chat/completions", body)
			var err error
			if testCase.fallback {
				_, err = svc.ForwardAsChatCompletions(context.Background(), request, account, body, "", "")
				require.Len(t, captured.Requests, 2)
				require.Equal(t, "/v1/responses", captured.Requests[0].URL.Path)
			} else {
				_, err = svc.forwardAsRawChatCompletions(context.Background(), request, account, body, "")
			}
			require.NoError(t, err)
			require.Equal(t, "/v1/chat/completions", captured.LastReq.URL.Path)
			var outbound map[string]any
			require.NoError(t, json.Unmarshal(captured.LastBody, &outbound))
			require.Equal(t, testCase.model, outbound["model"])
			require.Equal(t, "high", outbound["reasoning_effort"])
			for _, key := range []string{"temperature", "top_p", "logprobs", "top_logprobs"} {
				_, present := outbound[key]
				require.Equal(t, testCase.keep, present, key)
			}
		})
	}
}

func TestGPT63ResponsesToChatDropsSamplingAfterMapping(t *testing.T) {
	account := passthroughArgsFallbackAccount()
	account.Credentials["model_mapping"] = map[string]any{"public": "gpt-6.3-astra"}
	body := []byte(`{"model":"public","input":"hi","temperature":0.3,"top_p":0.8,"reasoning":{"effort":"max"}}`)
	captured := &testutil.HttpUpstreamRecorder{Err: errors.New("capture outbound request")}
	svc := &OpenAIGatewayService{cfg: passthroughArgsTestConfig(), httpUpstream: captured}
	_, err := svc.forwardResponsesViaRawChatCompletions(context.Background(), astraTestContext("/v1/responses", body), account, body, time.Now())
	require.Error(t, err)
	var outbound map[string]any
	require.NoError(t, json.Unmarshal(captured.LastBody, &outbound))
	require.Equal(t, "gpt-6.3-astra", outbound["model"])
	require.Equal(t, "max", outbound["reasoning_effort"])
	require.NotContains(t, outbound, "temperature")
	require.NotContains(t, outbound, "top_p")
}

func TestGPT63ChatFallbackRejectsToolCalls(t *testing.T) {
	const model = "gpt-6.3-astra"
	for _, body := range []string{
		`{"model":"public","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"function","function":{"name":"ping","parameters":{"type":"object","properties":{}}}}]}`,
		`{"model":"public","messages":[{"role":"user","content":"hi"}],"functions":[{"name":"ping","parameters":{"type":"object","properties":{}}}]}`,
	} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"public": model}}}
		svc := strictAstraTestGateway()
		_, err := svc.forwardAsRawChatCompletions(context.Background(), c, account, []byte(body), "")
		require.ErrorContains(t, err, "requires Responses for tool calls")
		require.Equal(t, http.StatusBadRequest, recorder.Code)
	}
}

func TestGPT63MappedAliasPersistentCeilingEnforcedAcrossHTTPFallbacks(t *testing.T) {
	const model = "gpt-6.3-astra"
	denyCtx := context.WithValue(context.Background(), ctxkey.Group, &domain.Group{
		ID: 1, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, Hydrated: true,
		MaxReasoningEffort: "high", MaxReasoningEffortOverLimit: ReasoningEffortOverLimitDeny,
	})
	account := &domain.Account{
		ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"model_mapping": map[string]any{"public": model}},
	}
	svc := strictAstraTestGateway()

	t.Run("raw chat completions deny", func(t *testing.T) {
		body := `{"model":"public","reasoning_effort":"disabled","messages":[{"role":"user","content":"hi"}]}`
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		_, err := svc.forwardAsRawChatCompletions(denyCtx, c, account, []byte(body), "")
		require.True(t, IsReasoningEffortPolicyDenied(err))
		require.Equal(t, http.StatusForbidden, recorder.Code)
	})

	t.Run("responses chat fallback deny", func(t *testing.T) {
		body := `{"model":"public","reasoning":{"effort":"disabled"},"input":"hi"}`
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
		_, err := svc.forwardResponsesViaRawChatCompletions(denyCtx, c, account, []byte(body), time.Now())
		require.True(t, IsReasoningEffortPolicyDenied(err))
		require.Equal(t, http.StatusForbidden, recorder.Code)
		require.True(t, ops.IsResponseCommitted(c))
		var respBody map[string]any
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &respBody))
	})

	t.Run("passthrough deny on channel-mapped GPT-6.3 persistent", func(t *testing.T) {
		body := []byte(`{"model":"gpt-6.3-astra","reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]}`)
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(string(body)))
		passthroughAcct := &domain.Account{
			ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://api.openai.com/v1"},
			Extra:       map[string]any{"openai_passthrough": true},
		}
		_, err := svc.forwardOpenAIPassthrough(denyCtx, c, passthroughAcct, body, body, "public", false, nil, false, time.Now())
		require.True(t, IsReasoningEffortPolicyDenied(err))
		require.Equal(t, http.StatusForbidden, recorder.Code)
		require.True(t, ops.IsResponseCommitted(c))
		var respBody map[string]any
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &respBody))
	})

	t.Run("passthrough downgrade rewrites disabled effort before upstream", func(t *testing.T) {
		downgradeCtx := context.WithValue(context.Background(), ctxkey.Group, &domain.Group{
			ID: 1, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, Hydrated: true,
			MaxReasoningEffort: "high", MaxReasoningEffortOverLimit: ReasoningEffortOverLimitDowngrade,
		})
		body := []byte(`{"model":"gpt-6.3-astra","reasoning":{"effort":"disabled"},"input":"hi"}`)
		captured := &testutil.HttpUpstreamRecorder{Err: errors.New("capture passthrough outbound")}
		passthroughSvc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: captured}
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(string(body)))
		passthroughAcct := &domain.Account{
			ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://api.openai.com/v1"},
			Extra:       map[string]any{"openai_passthrough": true},
		}
		_, err := passthroughSvc.forwardOpenAIPassthrough(downgradeCtx, c, passthroughAcct, body, body, "public", false, nil, false, time.Now())
		require.Error(t, err)
		require.NotEmpty(t, captured.LastBody)
		var outbound map[string]any
		require.NoError(t, json.Unmarshal(captured.LastBody, &outbound))
		require.Equal(t, "high", outbound["reasoning"].(map[string]any)["effort"])
	})

	t.Run("policy denied on committed stream", func(t *testing.T) {
		body := []byte(`{"model":"public","reasoning":{"effort":"disabled"},"input":"hi"}`)
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Writer.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		_, _ = c.Writer.Write([]byte(": keepalive\n\n"))
		_, err := svc.Forward(denyCtx, c, account, body)
		require.True(t, IsReasoningEffortPolicyDenied(err))
		require.True(t, ops.IsResponseCommitted(c))
		require.Contains(t, recorder.Body.String(), "event: response.failed")
		require.Contains(t, recorder.Body.String(), "permission_error")
	})
}

func strictAstraTestGateway() *OpenAIGatewayService {
	cfg := rawChatCompletionsTestConfig()
	cfg.Gateway.OpenAIGPT63StrictReasoning = true
	return &OpenAIGatewayService{cfg: cfg}
}

func astraTestContext(path string, body []byte) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
	return c
}

func TestGPT63ConfigurationUpdatesAndMixedCatalog(t *testing.T) {
	const model = "gpt-6.3-astra"
	const prefix = `{"model":"gpt-6.3-astra","input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}},`
	original := []byte(prefix + `{"type":"configuration_update","reasoning":{"effort":"low"}}]}`)
	out, changed, err := ApplyOpenAIReasoningEffortPolicy(original, "high", nil, "deny")
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, original, out)
	invalidTail := []byte(prefix + `{"type":"configuration_update","reasoning":{"effort":"unknown"}}]}`)
	_, _, err = ApplyOpenAIReasoningEffortPolicy(invalidTail, "high", nil, "deny")
	require.True(t, IsReasoningEffortPolicyDenied(err))
	capped, changed, err := ApplyOpenAIReasoningEffortPolicy(invalidTail, "high", nil, "downgrade")
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, strings.Replace(string(invalidTail), "disabled", "high", 1), string(capped))
	for _, kind := range []string{domain.AccountTypeOAuth, domain.AccountTypeAPIKey} {
		a := &domain.Account{Platform: domain.PlatformOpenAI, Type: kind}
		require.Equal(t, model+"-2026-12-11", domain.NormalizeOpenAIModelForUpstream(a, model+"-2026-12-11"))
	}
	oauth := domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	relay := newCodexFallbackAPIKeyAccount(nil)
	caps := localAstraCapabilities([]string{model}, []domain.Account{oauth, relay})[model]
	require.True(t, caps.seen)
	require.False(t, caps.audio)
	require.False(t, caps.lite)
	relay.Credentials["model_mapping"] = map[string]any{"alias": model}
	caps = localAstraCapabilities([]string{"alias"}, []domain.Account{relay})["alias"]
	require.True(t, caps.seen)
	require.False(t, caps.audio)
	require.False(t, caps.lite)
}

func TestGPT63EscapedAndAliasedConfigurationUpdates(t *testing.T) {
	body := []byte(`{"model":"public","input":[{"type":"configuration_upd\u0061te","reasoning":{"e\u0066fort":"max"}}]}`)
	require.Equal(t, "max", *RequestedReasoningEffortFromBody(body))
	escaped, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "high", nil, "downgrade")
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, strings.Replace(string(body), "max", "high", 1), string(escaped))
	_, _, err = ApplyOpenAIReasoningEffortPolicy(body, "high", nil, "deny")
	require.True(t, IsReasoningEffortPolicyDenied(err))
	plain := []byte(`{"model":"public","input":[{"type":"configuration_update","reasoning":{"effort":"max"}}]}`)
	mappings := []domain.ReasoningEffortMapping{{From: "max", To: "high", Model: "public"}, {From: "high", To: "medium", Model: "public"}}
	capped, changed, err := ApplyOpenAIReasoningEffortPolicy(plain, "high", mappings, "downgrade")
	require.NoError(t, err)
	require.True(t, changed)
	resolved, err := strictAstraTestGateway().prepareGPT63(capped, "gpt-6.3-astra", "high", "downgrade", false)
	require.NoError(t, err)
	require.Equal(t, strings.Replace(string(plain), "max", "high", 1), string(resolved))
}

func BenchmarkGPT63Policy(b *testing.B) {
	const message = `{"role":"user","content":"ordinary user message for benchmark replay"},`
	for _, tc := range []struct{ name, tail string }{
		{"plain", `{"role":"user","content":"hi"}`},
		{"active", `{"type":"configuration_update","reasoning":{"effort":"disabled"}}`},
	} {
		body := []byte(`{"model":"gpt-6.3-astra","input":[` + strings.Repeat(message, 1000) + tc.tail + `]}`)
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, _, err := ApplyOpenAIReasoningEffortPolicy(body, "high", nil, "downgrade")
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestGPT63RelayManifestTemplate(t *testing.T) {
	const model = "gpt-6.3-astra"
	legacy := openai.CodexBaseInstructionsForModel("gpt-5.5")
	official := openai.CodexBaseInstructionsForModel(model)
	for _, tc := range []struct{ name, slug, target, input, want string }{
		{"旧模板", model, model, legacy, official},
		{"公开别名", "public", model, legacy, official},
		{"别名缺少模板", "public", model, "", official},
		{"保留自定义模板", model, model, legacy + " 自定义", legacy + " 自定义"},
		{"其他型号", "gpt-5.5", "gpt-5.5", legacy, legacy},
		{"映射到旧型号", model, "gpt-5.5", legacy, legacy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := newCodexFallbackAPIKeyAccount(map[string]any{tc.slug: tc.target})
			messages := map[string]any{"custom": true}
			if tc.input != "" {
				messages["instructions_template"] = tc.input
			}
			body, err := json.Marshal(map[string]any{"models": []any{map[string]any{"slug": tc.slug, "model_messages": messages}}})
			require.NoError(t, err)
			response, err := EnrichCodexModelsManifest(body, &account)
			require.NoError(t, err)
			require.Equal(t, tc.slug, gjson.GetBytes(response, "models.0.slug").String())
			require.True(t, gjson.GetBytes(response, "models.0.model_messages.custom").Bool())
			require.True(t, tc.want == gjson.GetBytes(response, "models.0.model_messages.instructions_template").String(), "unexpected Codex template")
		})
	}
}

func TestGPT63ModelSpellingAndLegacyMax(t *testing.T) {
	for _, id := range []string{"openai/GPT-6.3-ASTRA-max", "gpt6.3_astra", "gpt-6.3-astra-openai-compact", "gpt-6.3-astra-2026-12-11"} {
		require.True(t, openai.IsGPT63AstraModelSpelling(id), id)
		require.Equal(t, openai.CodexBaseInstructionsForModel("gpt-6.3-astra"), openai.CodexBaseInstructionsForModel(id))
		require.Equal(t, "gpt-6.3-astra", domain.ResponsesToolModelBase(id))
	}
	for _, id := range []string{"gpt-6.3-astra-preview", "gpt-6.3-astra-ultra", "gpt-6.3-astra-persistent", "gpt-6.3-astra-healthcare", "gpt-6.3-astra-2026-1-2"} {
		require.False(t, openai.IsGPT63AstraModelSpelling(id), id)
	}
	for _, id := range []string{"gpt-5.5", "gpt-5.5-pro", "openai/gpt-5.4-mini-2026-10-02", "gpt-5.2-codex-high", "gpt-5.4-openai-compact"} {
		require.Equal(t, "xhigh", gatewayprotocol.NormalizeOpenAIReasoningEffortForModel("max", id), id)
	}
	for _, id := range []string{"gpt-5.50", "gpt-5.5-preview", "gpt-6.3-astra", "custom-alias", ""} {
		require.Equal(t, "max", gatewayprotocol.NormalizeOpenAIReasoningEffortForModel("max", id), id)
	}
}
