//go:build unit

package routes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestResponsesVideoReadClientReplay(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const tools = `[{"type":"video_read","execution":"client"}]`
	const message = `{"type":"message","role":"user","content":[
		{"type":"input_text","text":"What color is the first frame?"},
		{"type":"input_video_reference","execution":"client","video_id":"clip"}
	]}`
	const metadataCall = `{"type":"video_metadata_call","id":"vmc_1","call_id":"call_meta",
		"execution":"client","video_id":"clip"}`
	const metadataOutput = `{"type":"video_metadata_call_output","call_id":"call_meta",
		"execution":"client","output":{
			"width":1,"height":1,"duration_seconds":1,"source_fps":1,"has_audio":false
		}}`
	const readCall = `{"type":"video_read_call","id":"vrc_2","call_id":"call_read",
		"execution":"client","video_id":"clip","status":"completed","start_seconds":0,
		"end_seconds":1,"modalities":["frames"],"frames":{"fps":1},"compression":0.05}`
	const readOutput = `{"type":"video_read_call_output","call_id":"call_read",
		"execution":"client","status":"completed","output":{"frames":[{
			"timestamp_seconds":0,
			"image_url":"data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
		}]}}`
	const answer = `{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Black"}]}`

	response := func(id, output string, stream bool) *http.Response {
		body := fmt.Sprintf(`{"id":%q,"object":"response","model":"gpt-6.3-astra","status":"completed",
			"output":[%s],"usage":{"input_tokens":10,"output_tokens":5}}`, id, output)
		ct := "application/json"
		if stream {
			var compact bytes.Buffer
			require.NoError(t, json.Compact(&compact, []byte(body)))
			body = compact.String()
			body = "data: " + `{"type":"response.completed","response":` + body + "}\n\n"
			ct = "text/event-stream"
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{ct}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
	}

	for _, accountType := range []string{service.AccountTypeOAuth, service.AccountTypeAPIKey} {
		for _, passthrough := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/passthrough=%t", accountType, passthrough), func(t *testing.T) {
				account := newOAuthVideoTestAccount(803, 1, nil)
				if accountType == service.AccountTypeAPIKey {
					account.Type = accountType
					account.Credentials = map[string]any{"api_key": "sk-test"}
				}
				account.Extra = map[string]any{"openai_passthrough": passthrough, "openai_responses_supported": true}
				h := newVideoRouteHarness(t, false, service.PlatformOpenAI, []service.Account{account})
				h.upstream.customReply = func(_ int64, _ *http.Request, body []byte) *http.Response {
					step := len(h.upstream.snapshot()) - 1
					return response(fmt.Sprintf("resp_%d", step), []string{metadataCall, readCall, answer}[step], gjson.GetBytes(body, "stream").Bool())
				}
				// Stateless clients replay each returned call and its matching output.
				history := []string{message}
				for turn, step := range []struct{ expected, reply string }{
					{metadataCall, metadataOutput},
					{readCall, readOutput},
					{answer, ""},
				} {
					input := "[" + strings.Join(history, ",") + "]"
					body := fmt.Sprintf(`{"model":"gpt-6.3-astra","store":false,"stream":false,
						"include":["reasoning.encrypted_content"],"parallel_tool_calls":false,
						"tools":%s,"input":%s}`, tools, input)
					rec := postVideoReplay(h, body)
					require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
					calls := h.upstream.snapshot()
					require.Len(t, calls, turn+1)
					require.Equal(t, account.ID, calls[turn].accountID)
					require.True(t, strings.HasSuffix(calls[turn].url, "/responses"))
					require.JSONEq(t, tools, gjson.GetBytes(calls[turn].body, "tools").Raw)
					got := gjson.GetBytes(calls[turn].body, "input").Array()
					if accountType == service.AccountTypeOAuth && !passthrough && len(got) > 0 && got[0].Get("role").Str == "developer" {
						got = got[1:]
					}
					require.Len(t, got, len(history))
					for i, want := range history {
						require.JSONEq(t, want, got[i].Raw)
					}
					item := gjson.GetBytes(rec.Body.Bytes(), "output.0").Raw
					require.JSONEq(t, step.expected, item, rec.Body.String())
					if step.reply != "" {
						history = append(history, item, step.reply)
					}
				}
			})
		}
	}
}

func postVideoReplay(h *videoRouteHarness, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer sk-video-alice")
	req.Header.Set("Content-Type", "application/json")
	h.router.ServeHTTP(rec, req)
	return rec
}

func TestResponsesVideoSkipsChatOnlyAfterModelMapping(t *testing.T) {
	for _, native := range []bool{true, false} {
		var accounts []service.Account
		for i := 0; i < 2; i++ {
			supports := i == 1 && native
			target := "gpt-4o"
			if supports {
				target = "gpt-6.3-astra"
			}
			acc := newOAuthVideoTestAccount(int64(805+i), i+1, nil)
			acc.Type = service.AccountTypeAPIKey
			acc.Credentials = map[string]any{"api_key": "sk-test", "model_mapping": map[string]any{"public-alias": target}}
			acc.Extra = map[string]any{"openai_responses_supported": supports}
			accounts = append(accounts, acc)
		}
		h := newVideoRouteHarness(t, false, service.PlatformOpenAI, accounts)
		const body = `{"model":"public-alias","input":[{"role":"user","content":[{"type":"input_video_reference","execution":"client","video_id":"clip"}]}]}`
		rec := postVideoReplay(h, body)
		calls := h.upstream.snapshot()
		if !native {
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			require.Empty(t, calls)
			continue
		}
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Len(t, calls, 1)
		require.Equal(t, int64(806), calls[0].accountID)
		require.JSONEq(t, gjson.Get(body, "input").Raw, gjson.GetBytes(calls[0].body, "input").Raw)
	}
}
