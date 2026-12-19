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
	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIWSHTTPBridgeVideoContinuation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const user = `{"type":"message","role":"user","content":[
		{"type":"input_video_reference","execution":"client","video_id":"clip"}
	]}`
	const meta = `{"type":"video_metadata_call","id":"vmc_1","call_id":"call_meta","execution":"client","video_id":"clip"}`
	const info = `{"type":"video_metadata_call_output","call_id":"call_meta","execution":"client",
		"output":{"width":128,"height":128,"duration_seconds":3,"source_fps":1,"has_audio":false}}`
	const reasoning = `{"type":"reasoning","summary":[],"encrypted_content":"opaque"}`
	const read = `{"type":"video_read_call","id":"vrc_2","call_id":"call_read","video_id":"clip",` +
		`"start_seconds":0,"end_seconds":1,"modalities":["frames"],"frames":{"fps":1},"status":"completed"}`
	// The response may omit execution. The replay input requires it.
	replayRead := `{"execution":"client",` + read[1:]
	const result = `{"type":"video_read_call_output","call_id":"call_read","execution":"client",
		"output":"Frame unavailable","status":"completed"}`
	const tools = `[{"type":"video_read","execution":"client"}]`

	response := func(id, item string) *http.Response {
		data := fmt.Sprintf(`data: {"type":"response.completed","response":{"id":%q,"model":"gpt-6.3-astra",`+
			`"status":"completed","output":[%s],"usage":{"input_tokens":1,"output_tokens":1}}}`, id, item)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(data + "\n\n")),
		}
	}
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
		response("resp_1", meta), response("resp_2", reasoning+","+read), response("resp_3", ""),
	}}
	cfg := newWSFailLoudTestConfig()
	cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
	cfg.Gateway.OpenAIWS.HTTPBridgeEnabled = true
	cfg.Gateway.OpenAIWS.HTTPBridgeThresholdBytes = 1
	svc := &OpenAIGatewayService{
		cfg: cfg, httpUpstream: upstream, cache: &stubGatewayCache{},
		openaiWSResolver: openaiws.NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector(),
	}
	account := &domain.Account{
		ID: 9123, Name: "video", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Concurrency: 1, Status: domain.StatusActive, Schedulable: true,
		Credentials: map[string]any{"access_token": "test-token"},
		Extra:       map[string]any{"responses_websockets_v2_enabled": true, "openai_oauth_responses_websockets_v2_mode": domain.OpenAIWSIngressModeHTTPBridge},
	}
	server, done := startWSIngressTestServer(t, svc, account)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), nil)
	require.NoError(t, err)
	defer func() { _ = client.CloseNow() }()
	// Turn 2 names its parent. Turn 3 relies on matching the result to the
	// preceding read on the same connection. HTTP needs the full sequence.
	for i, fields := range []string{
		`"input":[` + user + `]`,
		`"previous_response_id":"resp_1","input":[` + info + `]`,
		`"input":[` + result + `]`,
	} {
		req := fmt.Sprintf(`{"type":"response.create","store":false,"model":"gpt-6.3-astra","tools":%s,%s}`, tools, fields)
		require.NoError(t, client.Write(ctx, websocket.MessageText, []byte(req)))
		_, event, err := client.Read(ctx)
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("resp_%d", i+1), gjson.GetBytes(event, "response.id").String(), string(event))
		if i == 1 {
			require.JSONEq(t, read, gjson.GetBytes(event, "response.output.1").Raw)
		}
	}
	require.NoError(t, client.Close(websocket.StatusNormalClosure, "done"))
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.Len(t, upstream.Bodies, 3)
	for i, items := range [][]string{{user}, {user, meta, info}, {user, meta, info, reasoning, replayRead, result}} {
		require.False(t, gjson.GetBytes(upstream.Bodies[i], "previous_response_id").Exists())
		require.JSONEq(t, tools, gjson.GetBytes(upstream.Bodies[i], "tools").Raw)
		require.JSONEq(t, "["+strings.Join(items, ",")+"]", gjson.GetBytes(upstream.Bodies[i], "input").Raw, "turn %d", i+1)
	}
}

func TestOpenAIWSVideoReplayPreservesHostedReads(t *testing.T) {
	const read = `{"type":"video_read_call","id":"vrc_1","call_id":"call_hosted","execution":"server","file_id":"file_1","status":"completed"}`
	const output = `{"type":"video_read_call_output","call_id":"call_hosted","execution":"server","status":"completed","output":"unavailable"}`
	var collector openAIWSToolCallReplayCollector
	collector.AddEvent("response.output_item.done", []byte(`{"item":`+read+`}`))
	collector.AddEvent("response.completed", []byte(`{"response":{"output":[`+read+`,`+output+`]}}`))
	require.Equal(t, []json.RawMessage{json.RawMessage(read), json.RawMessage(output)}, collector.Items())
	require.Equal(t, collector.AllItems(), collector.Items())
}

func TestOpenAIWSVideoRetryRequiresMatchingCall(t *testing.T) {
	for _, typ := range []string{"video_metadata_call", "video_read_call"} {
		t.Run(typ, func(t *testing.T) {
			payload := []byte(`{"type":"response.create","previous_response_id":"resp_parent"}`)
			call := json.RawMessage(`{"type":"` + typ + `","id":"item_1","call_id":"call_video"}`)
			output := json.RawMessage(`{"type":"` + typ + `_output","call_id":"call_video","output":"unavailable"}`)
			_, safe, err := openaiws.BuildOpenAIWSCurrentTurnRetryPayload(payload, []json.RawMessage{output}, true, "gpt-6.3-astra")
			require.NoError(t, err)
			require.False(t, safe)
			retry, safe, err := openaiws.BuildOpenAIWSCurrentTurnRetryPayload(payload, []json.RawMessage{call, output}, true, "gpt-6.3-astra")
			require.NoError(t, err)
			require.True(t, safe)
			require.False(t, gjson.GetBytes(retry, "previous_response_id").Exists())
			require.JSONEq(t, string(call), gjson.GetBytes(retry, "input.0").Raw)
			require.JSONEq(t, string(output), gjson.GetBytes(retry, "input.1").Raw)
		})
	}
}

func TestFilterCodexInput_VideoCallIDs(t *testing.T) {
	for _, typ := range []string{
		"video_metadata_call", "video_metadata_call_output",
		"video_read_call", "video_read_call_output",
	} {
		t.Run(typ, func(t *testing.T) {
			for _, opts := range []codexInputFilterOptions{
				{},
				{PreserveReferences: true},
				{PreserveCallIDs: true},
				{PreserveReferences: true, PreserveCallIDs: true},
			} {
				input := []any{
					map[string]any{"type": typ, "call_id": "call_video"},
					map[string]any{"type": typ, "id": "vrc_other"},
					map[string]any{"type": "item_reference", "id": "call_video"},
				}
				filtered := filterCodexInputWithOptions(input, opts)
				require.Equal(t, "call_video", filtered[0].(map[string]any)["call_id"], "options: %+v", opts)
				require.NotContains(t, filtered[1], "call_id", "must not derive a video call ID from the item ID")
				if opts.PreserveReferences {
					require.Equal(t, "call_video", filtered[2].(map[string]any)["id"])
				}
			}
		})
	}
}

func TestResponsesVideoHistoryRequiresResponsesEvenWithoutTools(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, item := range []string{
		`{"role":"user","content":[{"type":"input_video_reference","execution":"client","video_id":"clip"}]}`,
		`{"type":"video_read_call_output","call_id":"call_read","output":"unavailable"}`,
		`{"type":"video_metadata_call","call_id":"call_meta","video_id":"clip"}`,
	} {
		body := `{"model":"gpt-4o","input":[` + item + `]}`
		c := astraTestContext("/v1/responses", []byte(body))
		upstream := &testutil.HttpUpstreamRecorder{}
		svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
		_, err := svc.forwardResponsesViaRawChatCompletions(t.Context(), c, forceChatResponsesFallbackAccount(), []byte(body), time.Now())
		require.ErrorContains(t, err, "requires Responses for video input")
		require.Equal(t, http.StatusBadRequest, c.Writer.Status())
		require.Empty(t, upstream.Requests)
	}
	require.False(t, hasResponsesVideoInput(nil, []byte(`[{"role":"user","content":[{"type":"input_text","text":"input_video_reference"}]}]`)))
}

func TestVideoReplayOpaqueIDsAndOrphanIsolation(t *testing.T) {
	id := "call_" + strings.Repeat("x", 96)
	body := []byte(fmt.Sprintf(`{"input":[{"type":"item_reference","id":%q},{"type":"video_read_call","call_id":%q,"id":"vrc_1"},{"type":"video_read_call_output","call_id":%q,"output":"unavailable"},{"type":"reasoning","id":"rs_1","encrypted_content":"secret"}]}`, id, id, id))
	normalized, changed, err := sanitizeOpenAIResponsesInputIDs(body, true)
	require.NoError(t, err)
	require.True(t, changed)
	for _, path := range []string{"input.0.id", "input.1.call_id", "input.2.call_id"} {
		require.Equal(t, id, gjson.GetBytes(normalized, path).Str)
	}
	require.False(t, gjson.GetBytes(normalized, "input.3.id").Exists())
	const history = `{"type":"video_metadata_call","call_id":"same"},{"type":"video_read_call_output","call_id":"read","output":"unavailable"},{"type":"function_call","call_id":"keep"},{"type":"function_call_output","call_id":"keep","output":"ok"},{"type":"function_call_output","name":"notice","output":"independent"}`
	mixed := []byte(`{"input":[` + history + `,{"type":"function_call_output","call_id":"same","output":"orphan"}]}`)
	require.JSONEq(t, `{"input":[`+history+`]}`, string(CleanVideoReplayInput(mixed)))
	stateful := append([]byte(`{"previous_response_id":"resp_1",`), mixed[1:]...)
	require.Equal(t, stateful, CleanVideoReplayInput(stateful))
	for _, mismatch := range []string{"function_call_output", "video_read_call_output"} {
		_, ok, err := openaiws.BuildOpenAIWSCurrentTurnRetryPayload([]byte(`{"previous_response_id":"resp_1"}`), []json.RawMessage{
			json.RawMessage(`{"type":"video_metadata_call","call_id":"same"}`), json.RawMessage(`{"type":"` + mismatch + `","call_id":"same","output":"bad"}`),
		}, true, "gpt-6.3-astra")
		require.NoError(t, err)
		require.False(t, ok)
	}
}

func TestVideoBridgeTruncationAndOrder(t *testing.T) {
	const call = `{"type":"video_read_call","call_id":"read","video_id":"clip"}`
	const reasoning = `{"type":"reasoning","id":"rs_1","encrypted_content":"opaque"}`
	var collector openAIWSToolCallReplayCollector
	collector.AddEvent("response.output_item.done", []byte(`{"item":`+call+`}`))
	collector.AddEvent("response.completed", []byte(`{"response":{"output":[`+reasoning+`,`+call+`]}}`))
	require.True(t, collector.ReplayComplete())
	require.Len(t, collector.Items(), 2)
	require.JSONEq(t, reasoning, string(collector.Items()[0]))
	require.Equal(t, "client", gjson.GetBytes(collector.Items()[1], "execution").Str)
	collector = openAIWSToolCallReplayCollector{allBytes: openaiws.OpenAIWSAccountFailoverReplayMaxBytes}
	collector.AddEvent("response.output_item.done", []byte(`{"item":`+call+`}`))
	require.False(t, collector.ReplayComplete())
	require.Empty(t, collector.Items())
	require.True(t, collector.allTruncated)
}
