//go:build unit

package handler

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const overloadedMessage = "Our servers are currently overloaded. Please try again later."

func requireOverloadRecovered(t *testing.T, body string) {
	t.Helper()
	// The completed response may repeat the text in its output snapshot.
	require.Equal(t, 1, strings.Count(body, `"delta":"recovered"`), body)
	require.Equal(t, 1, strings.Count(body, `"type":"response.completed"`), body)
	for _, hidden := range []string{"resp_rejected", "response.failed", "event: error", `"type":"error"`, "Upstream request failed", overloadedMessage} {
		require.NotContains(t, body, hidden)
	}
}

func requireOverloadTerminal(t *testing.T, body string) {
	t.Helper()
	require.NotContains(t, body, "Upstream request failed")
	require.NotContains(t, body, overloadedMessage)
	require.NotContains(t, body, "server_is_overloaded")
	require.NotContains(t, body, "response.completed")
	var terminals int
	for line := range strings.SplitSeq(body, "\n") {
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			require.True(t, gjson.Valid(data), body)
			event := gjson.Parse(data)
			require.NotEqual(t, "error", event.Get("type").Str, body)
			if event.Get("type").Str == "response.failed" {
				terminals++
				require.Equal(t, "failed", event.Get("response.status").Str)
				require.Equal(t, "server_error", event.Get("response.error.code").Str)
				require.Contains(t, event.Get("response.error.message").Str, "temporarily unavailable")
			}
		}
	}
	require.Equal(t, 1, terminals, body)
}

func newOverloadTestHandler(t *testing.T, upstream service.HTTPUpstream, passthrough bool, keepalive int) *OpenAIGatewayHandler {
	t.Helper()
	return newOpenAIResponsesFailoverTestHandler(t, upstream, func(accounts *[]service.Account, cfg *config.Config) {
		cfg.Gateway.StreamKeepaliveInterval = keepalive
		for i := range *accounts {
			(*accounts)[i].Extra = map[string]any{"openai_passthrough": passthrough}
		}
	})
}

type openAIResponsesCapacityUpstream struct {
	service.HTTPUpstream
	rejectionStatus int
	rejectionBody   string
	stream          bool
	accountIDs      []int64
}

func (u *openAIResponsesCapacityUpstream) Do(_ *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	u.accountIDs = append(u.accountIDs, accountID)
	status := http.StatusOK
	contentType := "application/json"
	body := `{"id":"resp_healthy","object":"response","model":"gpt-5.1","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`
	if u.stream && (accountID != 1 || u.rejectionStatus == http.StatusOK) {
		contentType = "text/event-stream"
		body = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n" +
			"data: {\"type\":\"response.completed\",\"response\":" + body + "}\n\n"
	}
	if accountID == 1 {
		status, body = u.rejectionStatus, u.rejectionBody
	}
	header := make(http.Header)
	header.Set("Content-Type", contentType)
	header.Set("Retry-After-Ms", "1")
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestOpenAIResponsesCapacityRetry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const capacityMessage = "Selected model is at capacity. Please try a different model."
	const capacityError = `{"type":"invalid_request_error","message":"` + capacityMessage + `"}`
	for _, test := range []struct {
		name        string
		passthrough bool
		stream      bool
		status      int
		body        string
	}{
		{
			name: "native_json", status: http.StatusBadRequest,
			body: `{"error":` + capacityError + `}`,
		},
		{
			name: "passthrough_json", passthrough: true, status: http.StatusBadRequest,
			body: `{"error":` + capacityError + `}`,
		},
		{
			name: "passthrough_sse", passthrough: true, stream: true, status: http.StatusOK,
			body: "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_rejected\"}}\n\n" +
				"event: error\ndata: {\"type\":\"error\",\"error\":" + capacityError + "}\n\n" +
				"event: response.failed\ndata: {\"type\":\"response.failed\",\"response\":{\"error\":" + capacityError + "}}\n\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			upstream := &openAIResponsesCapacityUpstream{rejectionStatus: test.status, rejectionBody: test.body, stream: test.stream}
			handler := newOverloadTestHandler(t, upstream, test.passthrough, 0)
			c, rec := newOpenAIResponsesFailoverTestContext(t, nil)
			req := httptest.NewRequest(http.MethodPost, "/v1/responses",
				strings.NewReader(fmt.Sprintf(`{"model":"gpt-5.1","stream":%t,"input":"hello"}`, test.stream)))
			req.Header.Set("Content-Type", "application/json")
			c.Request = req

			handler.Responses(c)

			require.Equal(t, []int64{1, 1, 1, 1, 2}, upstream.accountIDs)
			require.Equal(t, http.StatusOK, rec.Code)
			require.Contains(t, rec.Body.String(), "resp_healthy")
			require.NotContains(t, rec.Body.String(), capacityMessage)
			require.NotContains(t, rec.Body.String(), "resp_rejected")
		})
	}
}

func TestOpenAIResponsesOverloadExhausted(t *testing.T) {
	const rejection = `{"error":{"type":"invalid_request_error","message":"` + overloadedMessage + `"}}`
	// The long hint skips same-account backoff. Both accounts must be tried
	// without passing the upstream's long delay on to the client.
	response := func(status int, contentType, body string) *http.Response {
		return &http.Response{StatusCode: status, Header: http.Header{
			"Content-Type": {contentType}, "Retry-After": {"326"},
		}, Body: io.NopCloser(strings.NewReader(body))}
	}
	for _, passthrough := range []bool{false, true} {
		for _, tc := range []struct {
			name   string
			status int
			stream bool
		}{
			{"400", http.StatusBadRequest, false},
			{"429", http.StatusTooManyRequests, false},
			{"400_after_keepalive", http.StatusBadRequest, true},
			{"sse_after_keepalive", http.StatusOK, true},
		} {
			t.Run(fmt.Sprintf("pass=%t/%s", passthrough, tc.name), func(t *testing.T) {
				first := response(tc.status, "application/json", rejection)
				if tc.stream {
					first = response(http.StatusOK, "text/event-stream", "event: keepalive\ndata: {\"type\":\"keepalive\"}\n\n"+
						"event: error\ndata: {\"type\":\"error\",\"message\":\""+overloadedMessage+"\"}\n\n")
				}
				last := response(tc.status, "application/json", rejection)
				if tc.status == http.StatusOK {
					last = response(tc.status, "text/event-stream", "event: error\ndata: "+rejection+"\n\n")
				}
				upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{first, last}}
				h := newOverloadTestHandler(t, upstream, passthrough, 0)
				c, rec := newOpenAIResponsesFailoverTestContext(t, nil)
				if tc.stream {
					c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"gpt-5.1","stream":true,"input":"hello"}`))
				}
				h.Responses(c)
				body := rec.Body.String()
				require.Equal(t, []int64{1, 2}, upstream.AccountIDs, body)
				if tc.stream {
					require.Equal(t, http.StatusOK, rec.Code)
					require.Contains(t, body, "event: keepalive")
					requireOverloadTerminal(t, body)
				} else {
					require.Equal(t, http.StatusServiceUnavailable, rec.Code, body)
					require.True(t, gjson.Valid(body))
					require.Equal(t, "server_error", gjson.Get(body, "error.code").Str)
					require.Contains(t, gjson.Get(body, "error.message").Str, "temporarily unavailable")
				}
				require.Empty(t, rec.Header().Get("Retry-After"))
			})
		}
	}
}

func TestOpenAIResponsesOverloadKeepsStreamAliveDuringRetry(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		t.Run(fmt.Sprintf("pass=%t", passthrough), func(t *testing.T) {
			var calls atomic.Int32
			const rejection = `{"error":{"type":"service_unavailable_error","message":"` + overloadedMessage + `"}}`
			upstream := &testutil.HttpUpstreamRecorder{
				OnDo: func() { calls.Add(1) },
				Responses: []*http.Response{
					{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}, "Retry-After-Ms": {"1700"}},
						Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_rejected\"}}\n\nevent: error\ndata: " + rejection + "\n\n"))},
					{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}, "Retry-After": {"326"}},
						Body: io.NopCloser(strings.NewReader(rejection))},
					{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}},
						Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.output_text.delta\",\"delta\":\"recovered\"}\n\n" +
							"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_healthy\",\"output\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n"))},
				},
			}
			h := newOverloadTestHandler(t, upstream, passthrough, 1)
			router := gin.New()
			done := make(chan struct{})
			router.POST("/v1/responses", func(c *gin.Context) {
				defer close(done)
				fixture, _ := newOpenAIResponsesFailoverTestContext(t, c.Request.Context())
				for key, value := range fixture.Keys {
					c.Set(key, value)
				}
				h.Responses(c)
			})
			server := httptest.NewServer(router)
			defer server.Close()
			client := server.Client()
			client.Timeout = 6 * time.Second
			resp, err := client.Post(server.URL+"/v1/responses", "application/json", strings.NewReader(`{"model":"gpt-5.1","stream":true,"store":false,"input":"hello"}`))
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			reader := bufio.NewReader(resp.Body)
			first, err := reader.ReadString('\n')
			require.NoError(t, err)
			require.True(t, strings.HasPrefix(first, ":"), first)
			require.Equal(t, int32(1), calls.Load(), "heartbeat must arrive before the retry starts")
			body, err := io.ReadAll(reader)
			require.NoError(t, err)
			<-done
			require.Equal(t, []int64{1, 1, 2}, upstream.AccountIDs)
			require.Equal(t, http.StatusOK, resp.StatusCode)
			require.Contains(t, string(body), ": keepalive\n\n", "periodic heartbeat during backoff")
			requireOverloadRecovered(t, string(body))
		})
	}
}

type cancelOnOverloadHeartbeat struct {
	gin.ResponseWriter
	cancel context.CancelFunc
}

func (w cancelOnOverloadHeartbeat) Flush() {
	w.ResponseWriter.Flush()
	w.cancel()
}

func TestOpenAIResponsesOverloadCanceledOnHeartbeat(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c, rec := newOpenAIResponsesFailoverTestContext(t, ctx)
	c.Writer = cancelOnOverloadHeartbeat{c.Writer, cancel}
	c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"gpt-5.1","stream":true,"input":"hello"}`))
	upstream := &openAIResponsesCapacityUpstream{
		rejectionStatus: http.StatusBadRequest,
		rejectionBody:   `{"error":{"message":"` + overloadedMessage + `"}}`,
	}
	newOverloadTestHandler(t, upstream, false, 10).Responses(c)
	require.Equal(t, ": keepalive\n\n", rec.Body.String())
	require.Equal(t, []int64{1}, upstream.accountIDs)
}

func TestOpenAIResponsesOverloadAfterToolCall(t *testing.T) {
	const tool = `{"type":"response.output_item.done","item":{"type":"function_call","call_id":"call_123","name":"inspect","arguments":"{}"}}`
	const rejection = `{"type":"error","message":"` + overloadedMessage + `"}`
	for _, passthrough := range []bool{false, true} {
		t.Run(fmt.Sprintf("pass=%t", passthrough), func(t *testing.T) {
			c, rec := newOpenAIResponsesFailoverTestContext(t, nil)
			c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"gpt-5.1","stream":true,"input":"hello"}`))
			upstream := &openAIResponsesCapacityUpstream{
				stream: true, rejectionStatus: http.StatusOK,
				rejectionBody: "data: " + tool + "\n\nevent: error\ndata: " + rejection + "\n\n",
			}
			newOverloadTestHandler(t, upstream, passthrough, 1).Responses(c)
			require.Equal(t, []int64{1}, upstream.accountIDs)
			require.Equal(t, 1, strings.Count(rec.Body.String(), "call_123"))
			requireOverloadTerminal(t, rec.Body.String())
		})
	}
}

func TestOpenAIResponsesWSOverloadBeforeOutput(t *testing.T) {
	calls, body := runOpenAIResponsesWSOverload(t, true)
	require.Equal(t, int32(2), calls, body)
	require.True(t, strings.HasPrefix(body, ": keepalive\n\n"), body)
	requireOverloadRecovered(t, body)
}

func TestOpenAIResponsesWSOverloadAfterOutput(t *testing.T) {
	calls, body := runOpenAIResponsesWSOverload(t, false)
	require.Equal(t, int32(1), calls)
	require.Equal(t, 1, strings.Count(body, "partial answer"), body)
	requireOverloadTerminal(t, body)
}

func runOpenAIResponsesWSOverload(t *testing.T, beforeOutput bool) (int32, string) {
	t.Helper()
	const overload = `{"type":"error","error":{"type":"service_unavailable_error","code":"server_is_overloaded","message":"` + overloadedMessage + `"}}`
	return runOpenAIResponsesWSFailure(t, beforeOutput, `"hello"`, overload)
}

func runOpenAIResponsesWSFailure(t *testing.T, beforeOutput bool, input, failure string) (int32, string) {
	t.Helper()
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt := calls.Add(1)
		upgrader := websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("unexpected HTTP replay or failed upgrade: %v", err)
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, frame, err := conn.ReadMessage()
		if err == nil && gjson.GetBytes(frame, "generate").Type == gjson.False {
			err = conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.completed","response":{"id":"resp_prewarm","status":"completed","output":[]}}`))
			if err == nil {
				_, _, err = conn.ReadMessage()
			}
		}
		if err != nil {
			t.Errorf("read business request: %v", err)
			return
		}
		events := []string{`{"type":"response.output_text.delta","response_id":"resp_started","delta":"partial answer"}`, failure}
		if beforeOutput {
			events = []string{`{"type":"response.created","response":{"id":"resp_rejected"}}`, failure}
			if attempt > 1 {
				events = []string{`{"type":"response.output_text.delta","delta":"recovered"}`,
					`{"type":"response.completed","response":{"id":"resp_healthy","output":[],"usage":{"input_tokens":1,"output_tokens":1}}}`}
			}
		}
		for _, event := range events {
			if err := conn.WriteMessage(websocket.TextMessage, []byte(event)); err != nil {
				t.Errorf("write event: %v", err)
				return
			}
		}
	}))
	defer upstream.Close()
	h := newOpenAIResponsesFailoverTestHandler(t, &openAIWSSizeErrorHTTPUpstream{client: upstream.Client()}, func(accounts *[]service.Account, cfg *config.Config) {
		*accounts = (*accounts)[:1]
		cfg.Security.URLAllowlist.Enabled = false
		cfg.Security.URLAllowlist.AllowInsecureHTTP = true
		cfg.Gateway.StreamKeepaliveInterval = 1
		cfg.Gateway.OpenAIWS.Enabled = true
		cfg.Gateway.OpenAIWS.OAuthEnabled = true
		cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
		(*accounts)[0].Extra = map[string]any{
			service.CodexPrewarmContinuationExtraKey: true,
			"custom_base_url_enabled":                true, "custom_base_url": upstream.URL,
		}
	})
	c, rec := newOpenAIResponsesFailoverTestContext(t, nil)
	c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"gpt-5.6-sol","stream":true,"store":false,"input":` + input + `,"instructions":"fixture"}`))
	h.Responses(c)
	return calls.Load(), rec.Body.String()
}
