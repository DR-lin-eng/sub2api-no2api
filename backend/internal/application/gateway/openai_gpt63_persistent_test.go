//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	coderws "github.com/coder/websocket"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const astraPersistentModel = "gpt-6.3-astra"

// A local clock.sleep namespace is a client tool, not the hosted clock.
const astraCodexInput = `[{"type":"additional_tools","role":"developer","tools":[{"type":"namespace","name":"clock","tools":[{"type":"function","name":"sleep","parameters":{"type":"object"}}]}]},{"role":"user","content":"hello"}]`

func TestGPT63PersistentAPIKeyOutbound(t *testing.T) {
	for _, route := range []string{"native", "mapped-relay", "passthrough"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", route, stream), func(t *testing.T) {
				account := rawChatCompletionsTestAccount()
				model := astraPersistentModel
				switch route {
				case "native":
					account.Credentials["base_url"] = "https://api.openai.com"
				case "mapped-relay":
					model = "public"
					account.Credentials["model_mapping"] = map[string]any{model: astraPersistentModel}
				case "passthrough":
					account.Extra = map[string]any{"openai_passthrough": true}
				}
				body := []byte(fmt.Sprintf(`{"model":%q,"stream":%t,"store":false,"input":%s,"reasoning":{"effort":"disabled","context":"all_turns"},"include":["reasoning.encrypted_content"],"parallel_tool_calls":false}`, model, stream, astraCodexInput))
				c := astraTestContext("/v1/responses", body)
				c.Request.Header.Set("User-Agent", "codex_cli_rs/0.178.0")
				capture := &testutil.HttpUpstreamRecorder{}
				capture.OnDo = func() {
					// Enforce the public Responses contract before returning a synthetic completion.
					req := gjson.ParseBytes(capture.LastBody)
					code, ct := 200, "application/json"
					reply := `{"id":"resp_example","model":"gpt-6.3-astra","status":"completed","output":[],"usage":{"input_tokens":10,"output_tokens":1}}`
					if req.Get("reasoning.effort").Exists() || req.Get("reasoning.experimental.persistent.deadline").Str != "24h" || !req.Get(`tools.#(type=="clock")`).Exists() {
						code = 400
						reply = `{"error":{"type":"invalid_request_error","param":"reasoning.effort","message":"invalid persistent reasoning settings"}}`
					} else if stream {
						ct = "text/event-stream"
						reply = "data: " + `{"type":"response.completed","response":` + reply + "}\n\n"
					}
					capture.Resp = &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {ct}}, Body: io.NopCloser(strings.NewReader(reply))}
				}
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: capture}
				result, err := svc.Forward(context.Background(), c, account, body)
				require.Len(t, capture.Requests, 1)
				require.Equal(t, "/v1/responses", capture.LastReq.URL.Path)
				require.NoError(t, err, "outbound reasoning=%s tools=%s", gjson.GetBytes(capture.LastBody, "reasoning"), gjson.GetBytes(capture.LastBody, "tools"))
				require.Equal(t, http.StatusOK, c.Writer.Status())
				require.Equal(t, stringPtrForTest("persistent"), result.ReasoningEffort)
				got := gjson.ParseBytes(capture.LastBody)
				require.Equal(t, astraPersistentModel, got.Get("model").Str)
				require.Equal(t, "all_turns", got.Get("reasoning.context").Str)
				require.JSONEq(t, astraCodexInput, got.Get("input").Raw)
				require.Equal(t, "reasoning.encrypted_content", got.Get("include.0").Str)
				require.Equal(t, "false", got.Get("store").Raw)
				require.Equal(t, stream, got.Get("stream").Bool())
				require.Equal(t, "disabled", gjson.GetBytes(body, "reasoning.effort").Str)
			})
		}
	}
}

func TestGPT63PersistentUpdateCeiling(t *testing.T) {
	body := []byte(`{"model":"gpt-6.3-astra","reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"experimental":{"persistent":{"deadline":"24h"}}}},{"role":"user","content":"next"}]}`)
	_, _, err := ApplyOpenAIReasoningEffortPolicy(body, "high", nil, "deny")
	require.True(t, IsReasoningEffortPolicyDenied(err))
	capped, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "high", nil, "downgrade")
	require.NoError(t, err)
	require.True(t, changed)
	require.JSONEq(t, `{"effort":"high"}`, gjson.GetBytes(capped, "input.0.reasoning").Raw)
	require.Equal(t, stringPtrForTest("persistent"), extractOpenAIReasoningEffortFromBody(body, astraPersistentModel))
}

func TestGPT63PersistentAPIKeyWS(t *testing.T) {
	account := rawChatCompletionsTestAccount()
	account.Credentials["model_mapping"] = map[string]any{"public": astraPersistentModel}
	session := &openAIWSIngressSession{ctx: context.Background(), c: astraTestContext("/v1/responses", nil), account: account, service: strictAstraTestGateway(), originalModel: "public"}
	frame := []byte(`{"type":"response.create","previous_response_id":"resp_first","input":[{"type":"function_call_output","call_id":"call_1","output":"ok"},{"type":"configuration_update","reasoning":{"effort":"disabled"}}],"tools":[{"type":"function","name":"read"}]}`)
	next, err := session.parseClientPayload(2, frame)
	require.NoError(t, err)
	got := gjson.ParseBytes(next.payloadRaw)
	require.Equal(t, astraPersistentModel, got.Get("model").Str)
	require.Equal(t, "resp_first", got.Get("previous_response_id").Str)
	require.Equal(t, "call_1", got.Get("input.0.call_id").Str)
	require.JSONEq(t, `{"experimental":{"persistent":{"deadline":"24h"}}}`, got.Get("input.1.reasoning").Raw)
	require.JSONEq(t, `[{"type":"function","name":"read"},{"type":"clock"}]`, got.Get("tools").Raw)
	require.False(t, got.Get("reasoning").Exists())

	session.account = &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	session.originalModel = astraPersistentModel
	oauth, err := session.parseClientPayload(2, frame)
	require.NoError(t, err)
	require.Equal(t, "disabled", gjson.GetBytes(oauth.payloadRaw, "input.1.reasoning.effort").Str)
	require.Len(t, gjson.GetBytes(oauth.payloadRaw, "tools").Array(), 1)
}

func TestGPT63PersistentSocketContinuation(t *testing.T) {
	const first = `{"type":"response.create","stream":true,"model":"gpt-6.3-astra","store":false,"reasoning":{"effort":"disabled"},"include":["reasoning.encrypted_content"],"input":[{"role":"user","content":"hello"}]}`
	const next = `{"type":"response.create","stream":true,"previous_response_id":"resp_first","store":false,"reasoning":{"effort":"disabled"},"include":["reasoning.encrypted_content"],"input":[{"type":"function_call_output","call_id":"call_read","output":"ok"}]}`
	const output = `[{"type":"reasoning_deadline","id":"rd_1","deadline":"2026-12-19T12:00:00Z","reason":"activated"},{"type":"current_time_reminder","id":"ctr_1","current_time":"2026-12-18T12:00:00Z"},{"type":"clock_call","id":"cc_1","call_id":"call_clock"},{"type":"clock_call_output","id":"cco_1","call_id":"call_clock","output":"2026-12-18T12:02:00Z"},{"type":"reasoning","id":"rs_1","encrypted_content":"opaque","summary":[]},{"type":"function_call","id":"fc_1","name":"read","call_id":"call_read","arguments":"{}"}]`
	events := []string{
		`{"type":"response.completed","response":{"id":"resp_first","model":"gpt-6.3-astra","status":"completed","output":` + output + `,"usage":{"input_tokens":10,"output_tokens":5}}}`,
		`{"type":"response.completed","response":{"id":"resp_second","model":"gpt-6.3-astra","status":"completed","output":[],"usage":{"input_tokens":20,"output_tokens":2}}}`,
	}
	for _, mode := range []string{domain.OpenAIWSIngressModePassthrough, domain.OpenAIWSIngressModeHTTPBridge} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			upstream := newStagedPassthroughConn()
			svc := newPassthroughLifecycleService(passthroughLifecycleConfig(), upstream)
			account := passthroughLifecycleAccount()
			account.Extra["openai_apikey_responses_websockets_v2_mode"] = mode
			httpUpstream := &testutil.HttpUpstreamRecorder{}
			svc.httpUpstream = httpUpstream
			for _, event := range events {
				httpUpstream.Responses = append(httpUpstream.Responses, &http.Response{
					StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}},
					Body: io.NopCloser(strings.NewReader("data: " + event + "\n\n")),
				})
			}
			server, done := startPassthroughLifecycleServer(t, ctx, svc, account)
			defer server.Close()
			client := dialPassthroughLifecycleClientWithPayload(t, server, []byte(first))
			defer func() { _ = client.CloseNow() }()
			var sent [][]byte
			for i, event := range events {
				if i != 0 {
					require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(next)))
				}
				if mode == domain.OpenAIWSIngressModePassthrough {
					sent = append(sent, requirePassthroughUpstreamWrite(t, upstream, 3*time.Second))
					upstream.Send(event)
				}
				_, msg, err := client.Read(ctx)
				require.NoError(t, err)
				require.Equal(t, "response.completed", gjson.GetBytes(msg, "type").Str)
			}
			require.NoError(t, client.Close(coderws.StatusNormalClosure, "done"))
			select {
			case <-done:
			case <-ctx.Done():
				t.Fatal("server did not exit")
			}
			if mode == domain.OpenAIWSIngressModeHTTPBridge {
				sent = httpUpstream.Bodies
				require.Len(t, sent, 2)
				require.False(t, gjson.GetBytes(sent[1], "previous_response_id").Exists())
				want := append(gjson.Get(first, "input").Array(), gjson.Parse(output).Array()...)
				want = append(want, gjson.Get(next, "input.0"))
				got := gjson.GetBytes(sent[1], "input").Array()
				require.Len(t, got, len(want))
				for i, item := range want {
					require.JSONEq(t, item.Raw, got[i].Raw)
				}
			} else {
				require.Equal(t, "resp_first", gjson.GetBytes(sent[1], "previous_response_id").Str)
				require.JSONEq(t, gjson.Get(next, "input").Raw, gjson.GetBytes(sent[1], "input").Raw)
			}
			for _, frame := range sent {
				if mode == domain.OpenAIWSIngressModePassthrough {
					require.False(t, gjson.GetBytes(frame, "stream").Exists())
				} else {
					require.True(t, gjson.GetBytes(frame, "stream").Bool())
				}
				require.JSONEq(t, `{"experimental":{"persistent":{"deadline":"24h"}}}`, gjson.GetBytes(frame, "reasoning").Raw)
				require.JSONEq(t, `[{"type":"clock"}]`, gjson.GetBytes(frame, "tools").Raw)
			}
		})
	}
}

func TestGPT63PersistentRejectsChatOnlyFallback(t *testing.T) {
	captured := &testutil.HttpUpstreamRecorder{Err: fmt.Errorf("unexpected upstream call")}
	svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: captured}
	body := []byte(`{"model":"gpt-6.3-astra","input":"hi","reasoning":{"effort":"disabled"}}`)
	c := astraTestContext("/v1/responses", body)
	_, err := svc.Forward(context.Background(), c, forceChatResponsesFallbackAccount(), body)
	require.Empty(t, captured.Requests)
	require.ErrorContains(t, err, "requires Responses")
	require.Equal(t, http.StatusBadRequest, c.Writer.Status())
}

func TestGPT63PersistentPublicAndCodexForms(t *testing.T) {
	for _, body := range []string{
		`{"reasoning":{"effort":"persistent","summary":"auto"},"tools":[]}`,
		`{"reasoning":{"effort":"dis\u0061bled","experimental":{"other":true}},"tools":null,"truncation":"disabled"}`,
		`{"reasoning_effort":"persistent"}`,
		`{"reasoning":{"experimental":{"persistent":{"deadline":"24h"}}},"tools":[{"type":"clock"}]}`,
		`{"reasoning":{"effort":null,"experimental":{"persistent":{"deadline":"24h"}}}}`,
	} {
		got, err := normalizeGPT63PersistentResponses([]byte(body), false)
		require.NoError(t, err)
		require.Equal(t, "24h", gjson.GetBytes(got, "reasoning.experimental.persistent.deadline").Str)
		require.Equal(t, gjson.Null, gjson.GetBytes(got, "reasoning.effort").Type)
		require.False(t, gjson.GetBytes(got, "reasoning_effort").Exists())
		require.False(t, gjson.GetBytes(got, "truncation").Exists())
		require.Equal(t, gjson.Get(body, "reasoning.summary").Raw, gjson.GetBytes(got, "reasoning.summary").Raw)
		require.Equal(t, gjson.Get(body, "reasoning.experimental.other").Raw, gjson.GetBytes(got, "reasoning.experimental.other").Raw)
		require.JSONEq(t, `[{"type":"clock"}]`, gjson.GetBytes(got, "tools").Raw)
		again, err := normalizeGPT63PersistentResponses(got, false)
		require.NoError(t, err)
		require.Equal(t, got, again)
	}

	const prefix = `{"role":"user", "content":[{"type":"input_text","text":"disabled, persistent, configuration_update"}]}`
	const history = `{"type":"configuration_update","reasoning":{"effort":"high"}},` + prefix
	body := []byte(` {"input":[` + history + `,{"type":"configuration_upd\u0061te","reasoning":{"e\u0066fort":"disabled"}},{"type":"configuration_update","reasoning":{"effort":"low"}}],"reasoning":{"effort":"disabled"},"tools":[{"type":"clock"}]}`)
	got, err := normalizeGPT63PersistentResponses(body, false)
	require.NoError(t, err)
	require.Contains(t, string(got), history)
	require.JSONEq(t, `{"experimental":{"persistent":{"deadline":"24h"}}}`, gjson.GetBytes(got, "input.2.reasoning").Raw)
	require.Equal(t, "low", gjson.GetBytes(got, "input.3.reasoning.effort").Str)
	require.Equal(t, "24h", gjson.GetBytes(got, "reasoning.experimental.persistent.deadline").Str)
	require.False(t, usesGPT63PersistentReasoning(got, astraPersistentModel))
	require.Equal(t, "low", *extractOpenAIReasoningEffortFromBody(got, astraPersistentModel))
}

func TestGPT63PersistentRejectsInvalidCombinations(t *testing.T) {
	for _, tc := range []struct{ fields, key string }{
		{`"reasoning":{"effort":"high","experimental":{"persistent":{"deadline":"24h"}}}`, "reasoning.effort"},
		{`"reasoning":{"experimental":{"persistent":{"deadline":"1h"}}}`, "deadline"},
		{`"input":[{"type":"configuration_update","reasoning":{"experimental":{"persistent":{}}}}]`, "deadline"},
		{`"reasoning":{"effort":"disabled"},"truncation":"auto"`, "truncation"},
		{`"reasoning":{"effort":"disabled"},"conversation":"conv_a"`, "conversation"},
		{`"reasoning":{"effort":"disabled"},"multi_agent":{"enabled":true}`, "multi_agent"},
		{`"reasoning":{"effort":"disabled"},"tools":{}`, "tools"},
	} {
		body := []byte(`{"model":"gpt-6.3-astra",` + tc.fields + `}`)
		capture := &testutil.HttpUpstreamRecorder{}
		svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: capture}
		c := astraTestContext("/v1/responses", body)
		_, err := svc.Forward(context.Background(), c, rawChatCompletionsTestAccount(), body)
		require.ErrorContains(t, err, tc.key)
		require.Equal(t, http.StatusBadRequest, c.Writer.Status())
		require.Empty(t, capture.Requests)
	}
}

func TestGPT63PersistentChatBridge(t *testing.T) {
	for _, mode := range []string{"responses", "chat-only"} {
		body := []byte(`{"model":"gpt-6.3-astra","reasoning_effort":"persistent","messages":[{"role":"user","content":"hi"}]}`)
		capture := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
			StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}},
			Body: io.NopCloser(strings.NewReader(`data: {"type":"response.completed","response":{"id":"resp_chat","model":"gpt-6.3-astra","output":[],"usage":{"input_tokens":2,"output_tokens":1}}}` + "\n\n")),
		}}
		account := rawChatCompletionsTestAccount()
		if mode == "chat-only" {
			account = forceChatResponsesFallbackAccount()
		}
		svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: capture}
		c := astraTestContext("/v1/chat/completions", body)
		result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")
		if mode == "chat-only" {
			require.ErrorContains(t, err, "requires Responses")
			require.Empty(t, capture.Requests)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, stringPtrForTest("persistent"), result.ReasoningEffort)
		require.Equal(t, "/v1/responses", capture.LastReq.URL.Path)
		require.JSONEq(t, `{"summary":"auto","experimental":{"persistent":{"deadline":"24h"}}}`, gjson.GetBytes(capture.LastBody, "reasoning").Raw)
		require.JSONEq(t, `[{"type":"clock"}]`, gjson.GetBytes(capture.LastBody, "tools").Raw)
	}
}

func TestGPT63PersistentWarmupAndBackground(t *testing.T) {
	svc, account := strictAstraTestGateway(), rawChatCompletionsTestAccount()
	body := []byte(`{"type":"response.create","model":"gpt-6.3-astra","stream":true,"generate":false,"store":false,"reasoning":{"effort":"disabled","context":"all_turns"},"input":[]}`)
	warmup, err := svc.prepareGPT63WS(account, body, astraPersistentModel, nil)
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(warmup, "stream").Exists())
	require.Equal(t, "false", gjson.GetBytes(warmup, "generate").Raw)
	require.Equal(t, "24h", gjson.GetBytes(warmup, "reasoning.experimental.persistent.deadline").Str)
	require.JSONEq(t, `[{"type":"clock"}]`, gjson.GetBytes(warmup, "tools").Raw)
	oauth, err := svc.prepareGPT63WS(&domain.Account{Type: domain.AccountTypeOAuth, Platform: domain.PlatformOpenAI}, body, astraPersistentModel, nil)
	require.NoError(t, err)
	require.Equal(t, body, oauth)

	background := []byte(`{"model":"gpt-6.3-astra","background":true,"reasoning":{"effort":"disabled"},"input":"hi"}`)
	_, err = svc.prepareGPT63WS(account, background, astraPersistentModel, nil)
	require.ErrorContains(t, err, "background")
	httpBody, err := svc.prepareGPT63HTTP(context.Background(), nil, account, background, astraPersistentModel, gpt63Responses, nil)
	require.NoError(t, err)
	require.True(t, gjson.GetBytes(httpBody, "background").Bool())
}

func TestPersistentUsageEffortForms(t *testing.T) {
	for _, tc := range []struct{ model, fields, want string }{
		{astraPersistentModel, `"reasoning":{"effort":" Disabled "}`, "persistent"},
		{"gpt-6.3-astra-2026-12-11", `"reasoning_effort":"disabled"`, "persistent"},
		{astraPersistentModel, `"reasoning":{"experimental":{"persistent":{"deadline":"24h"}}}`, "persistent"},
		{astraPersistentModel, `"reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]`, "persistent"},
		{astraPersistentModel, `"reasoning":{"effort":"disabled"},"input":[{"type":"configuration_update","reasoning":{"effort":"high"}}]`, "high"},
		{astraPersistentModel, `"reasoning_effort":"bogus"`, ""},
		{"gpt-6.2-astra", `"reasoning_effort":"disabled"`, ""},
		{"gpt-6.2-astra", `"reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]`, "low"},
	} {
		body := []byte(fmt.Sprintf(`{"model":%q,%s}`, tc.model, tc.fields))
		var parsed map[string]any
		require.NoError(t, json.Unmarshal(body, &parsed))
		for _, got := range []*string{RequestedReasoningEffortFromBody(body), extractOpenAIReasoningEffort(parsed, tc.model), extractOpenAIReasoningEffortFromBody(body, tc.model)} {
			if tc.want == "" {
				require.Nil(t, got, string(body))
			} else {
				require.Equal(t, &tc.want, got, string(body))
			}
		}
	}
	svc := strictAstraTestGateway()
	svc.cfg.Gateway.OpenAIFirstOutputTimeoutSeconds = 30
	svc.cfg.Gateway.OpenAIHighEffortFirstOutputTimeoutSeconds = 300
	require.Equal(t, 30*time.Second, svc.openAIFirstOutputTimeout("persistent"))
	require.Equal(t, svc.openAIFirstOutputTimeout(""), svc.openAIFirstOutputTimeout("persistent"))
	require.Equal(t, 1.0, domain.ReasoningEffortBillingMultiplier("persistent", map[string]float64{"high": 3, "max": 4}))
}

func TestPersistentAliasUsageAfterCeiling(t *testing.T) {
	body := []byte(`{"model":"public","reasoning":{"effort":"disabled"},"input":"hello"}`)
	require.Nil(t, RequestedReasoningEffortFromBody(body))
	require.Equal(t, stringPtrForTest("persistent"), requestedReasoningEffort(body, astraPersistentModel))
	account := rawChatCompletionsTestAccount()
	account.Credentials["model_mapping"] = map[string]any{"public": astraPersistentModel}
	ctx := WithOpenAIReasoningEffortPolicy(t.Context(), "high", nil, "downgrade")
	capture := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"resp_cap","model":"gpt-6.3-astra","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`))}}
	svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: capture}
	got, err := svc.Forward(ctx, astraTestContext("/v1/responses", body), account, body)
	require.NoError(t, err)
	require.Equal(t, stringPtrForTest("high"), got.ReasoningEffort)
	require.Equal(t, stringPtrForTest("persistent"), got.RequestedReasoningEffort)
	session := &openAIWSIngressSession{ctx: ctx, c: astraTestContext("/v1/responses", nil), account: account, service: svc, originalModel: "public", hooks: &openaiws.OpenAIWSIngressHooks{MaxReasoningEffort: "high"}}
	frame, err := session.parseClientPayload(2, []byte(`{"type":"response.create","reasoning_effort":"disabled","input":"hi"}`))
	require.NoError(t, err)
	require.Equal(t, stringPtrForTest("persistent"), frame.requestedReasoningEffort)
	require.Equal(t, stringPtrForTest("high"), extractOpenAIReasoningEffortFromBody(frame.payloadRaw, astraPersistentModel))
}
