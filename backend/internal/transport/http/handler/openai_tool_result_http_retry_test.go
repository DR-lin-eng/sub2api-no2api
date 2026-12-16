//go:build unit

package handler

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIResponsesToolResultOverWS(t *testing.T) {
	const input = `[{"role":"user","content":"read fixture"},` + toolRetryCall + `,` + toolRetryResult + `]`
	calls, body := runOpenAIResponsesWSFailure(t, true, input, toolRetryFailure)
	require.Equal(t, int32(2), calls, body)
	requireOverloadRecovered(t, body)
	calls, body = runOpenAIResponsesWSFailure(t, false, input, toolRetryFailure)
	require.Equal(t, int32(1), calls, body)
	require.Equal(t, 1, strings.Count(body, "partial answer"), body)
	requireOverloadTerminal(t, body)
}

func TestOpenAIResponsesToolResultStopsAfterNewToolCall(t *testing.T) {
	const input = `[{"role":"user","content":"read fixture"},` + toolRetryCall + `,` + toolRetryResult + `]`
	const call = `{"type":"response.output_item.done","item":{"type":"function_call","call_id":"new_call","name":"read","arguments":"{}"}}`
	for _, pass := range []bool{false, true} {
		t.Run(fmt.Sprintf("pass=%t", pass), func(t *testing.T) {
			u := &openAIResponsesCapacityUpstream{
				stream: true, rejectionStatus: http.StatusOK,
				rejectionBody: "data: " + call + "\n\ndata: " + toolRetryFailure + "\n\n",
			}
			c, rec := newOpenAIResponsesFailoverTestContext(t, nil)
			c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"gpt-5.1","stream":true,"store":false,"input":` + input + `}`))
			newOverloadTestHandler(t, u, pass, 1).Responses(c)
			require.Equal(t, []int64{1}, u.accountIDs)
			require.Equal(t, 1, strings.Count(rec.Body.String(), "new_call"))
			requireOverloadTerminal(t, rec.Body.String())
		})
	}
}

func TestOpenAIResponsesToolResultRetry(t *testing.T) {
	for _, pass := range []bool{false, true} {
		for _, tc := range []struct {
			name   string
			stream bool
			status int
			body   string
		}{
			{"sse", true, 200, "data: " + toolRetryPreamble + "\n\ndata: " + toolRetryFailure + "\n\n"},
			{"bare", true, 200, "event: error\ndata: {\"error\":" + toolRetryError + "}\n\n"},
			{"stream_json", true, 200, `{"error":` + toolRetryError + `}`},
			{"json", false, 200, `{"error":` + toolRetryError + `}`},
			{"http", true, 503, `{"error":` + toolRetryError + `}`},
		} {
			t.Run(fmt.Sprintf("pass=%t/%s", pass, tc.name), func(t *testing.T) {
				reply := func(status int, body string) *http.Response {
					kind := "text/event-stream"
					if gjson.Valid(body) {
						kind = "application/json"
					}
					return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {kind}}, Body: io.NopCloser(strings.NewReader(body))}
				}
				ok := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"recovered\"}\n\ndata: " + toolRetryCompleted + "\n\n"
				u := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{reply(tc.status, tc.body), reply(200, ok)}}
				h := newOpenAIResponsesFailoverTestHandler(t, u, func(accounts *[]service.Account, cfg *config.Config) {
					*accounts = (*accounts)[:1]
					(*accounts)[0].Extra = map[string]any{"openai_passthrough": pass}
					cfg.Gateway.StreamKeepaliveInterval = 1
				})
				c, rec := newOpenAIResponsesFailoverTestContext(t, nil)
				body := fmt.Sprintf(`{"model":"gpt-5.1","store":false,"stream":%t,"input":[{"role":"user","content":"read fixture"},%s,%s]}`, tc.stream, toolRetryCall, toolRetryResult)
				c.Request.Body = io.NopCloser(strings.NewReader(body))
				h.Responses(c)
				wire := rec.Body.String()
				require.Equal(t, []int64{1, 1}, u.AccountIDs, wire)
				for _, sent := range u.Bodies {
					require.Equal(t, "already read once", gjson.GetBytes(sent, "input.#(type==\"function_call_output\").output").Str)
				}
				require.Equal(t, 200, rec.Code)
				require.Contains(t, wire, "resp_retry")
				require.NotContains(t, wire, "resp_rejected")
				require.NotContains(t, wire, "temporarily unavailable")
				if tc.stream {
					require.Contains(t, wire, ": keepalive")
					requireOverloadRecovered(t, wire)
				} else {
					require.True(t, gjson.Valid(wire), wire)
				}
			})
		}
	}
}
