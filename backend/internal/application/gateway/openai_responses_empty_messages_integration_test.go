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
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func emptyMessagesSSE(events [][]byte) []byte {
	var out bytes.Buffer
	for _, e := range events {
		out.WriteString("event: ")
		out.WriteString(gjson.GetBytes(e, "type").Str)
		out.WriteString("\ndata: ")
		out.Write(e)
		out.WriteString("\n\n")
	}
	return out.Bytes()
}

func TestResponsesEmptyMessagesHTTPPaths(t *testing.T) {
	for _, tc := range []struct {
		name        string
		passthrough bool
		interval    int
	}{{"synchronous", false, 0}, {"asynchronous", false, 30}, {"passthrough", true, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			body := emptyMessagesSSE(emptyMessageFixture(t, " \n\t"))
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(bytes.NewReader(body))}
			svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize, StreamDataIntervalTimeout: tc.interval}}, toolCorrector: NewCodexToolCorrector()}
			account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
			var usage *domain.OpenAIUsage
			if tc.passthrough {
				r, err := svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
				require.NoError(t, err)
				usage = r.usage
			} else {
				r, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
				require.NoError(t, err)
				usage = r.usage
			}
			require.Equal(t, 7, usage.InputTokens)
			require.Equal(t, 19, usage.OutputTokens)
			require.NotContains(t, rec.Body.String(), "msg_blank")
			require.Contains(t, rec.Body.String(), "opaque-reasoning-preserved")
			require.Contains(t, rec.Body.String(), `line one\n\n  line two`)
			require.Contains(t, rec.Body.String(), `"call_id":"call_1"`)
			assertOpenAISSEFrames(t, rec.Body.String(), []string{"response.created", "response.output_item.added", "response.output_item.done", "response.output_item.added", "response.output_item.done", "response.output_item.added", "response.output_item.done", "response.completed"})
		})
	}
}

func TestResponsesEmptyMessagesNonStreamingPaths(t *testing.T) {
	fixture := emptyMessageFixture(t, " ")
	jsonBody := []byte(gjson.GetBytes(fixture[len(fixture)-1], "response").Raw)
	for _, pass := range []bool{false, true} {
		for _, asSSE := range []bool{false, true} {
			name := "native"
			if pass {
				name = "passthrough"
			}
			if asSSE {
				name += "-sse-to-json"
			}
			t.Run(name, func(t *testing.T) {
				body := jsonBody
				contentType := "application/json"
				if asSSE {
					body = emptyMessagesSSE(fixture)
					contentType = "text/event-stream"
				}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(bytes.NewReader(body))}
				svc := &OpenAIGatewayService{toolCorrector: NewCodexToolCorrector()}
				a := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
				if pass {
					r, err := svc.handleNonStreamingResponsePassthrough(c.Request.Context(), resp, c, a, "model", "model")
					require.NoError(t, err)
					require.Equal(t, 19, r.usage.OutputTokens)
				} else {
					r, err := svc.handleNonStreamingResponse(c.Request.Context(), resp, c, a, "model", "model")
					require.NoError(t, err)
					require.Equal(t, 19, r.usage.OutputTokens)
				}
				require.Len(t, gjson.Get(rec.Body.String(), "output").Array(), 3)
				require.NotContains(t, rec.Body.String(), "msg_blank")
				require.Contains(t, rec.Body.String(), "opaque-reasoning-preserved")
			})
		}
	}
}

func TestResponsesEmptyMessagesKeepSSEHeartbeatsImmediate(t *testing.T) {
	rec := httptest.NewRecorder()
	w := newOpenAIResponsesSSEMessageWriter(rec, 0)
	fixture := emptyMessageFixture(t, " ")
	_, err := w.Write(emptyMessagesSSE(fixture[1:4]))
	require.NoError(t, err)
	w.Flush()
	require.Empty(t, rec.Body.String())
	_, err = w.Write([]byte(": keepalive\n\n"))
	require.NoError(t, err)
	w.Flush()
	require.Equal(t, ": keepalive\n\n", rec.Body.String())
	_, err = w.Write(emptyMessagesSSE(fixture[4:]))
	require.NoError(t, err)
	require.NoError(t, w.Finish())
	require.NotContains(t, rec.Body.String(), "msg_blank")
}

func TestResponsesEmptyMessagesFastPathKeepsPreviouslyDeliveredIndex(t *testing.T) {
	visible := emptyMessageEvent(t, "response.output_text.delta", 0, map[string]any{
		"sequence_number": 0, "item_id": "msg_1", "delta": "visible",
	})
	blank := emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{
		"sequence_number": 1, "item": emptyMessageItem("msg_1", " "),
	})
	rec := httptest.NewRecorder()
	w := newOpenAIResponsesSSEMessageWriter(rec, 0)
	_, err := w.Write(emptyMessagesSSE([][]byte{visible, blank}))
	require.NoError(t, err)
	require.NoError(t, w.Finish())
	require.Contains(t, rec.Body.String(), "visible")
	require.Contains(t, rec.Body.String(), "msg_1")
	require.Equal(t, 1, strings.Count(rec.Body.String(), `"type":"response.output_text.delta"`))
	require.Equal(t, 1, strings.Count(rec.Body.String(), `"type":"response.output_item.done"`))
}

func TestResponsesEmptyMessagesFastPathKeepsItemWithoutOutputIndex(t *testing.T) {
	visible := emptyMessageEvent(t, "response.output_text.delta", -1, map[string]any{
		"sequence_number": 0, "item_id": "msg_1", "delta": "visible",
	})
	blank := emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{
		"sequence_number": 1, "item": emptyMessageItem("msg_1", " "),
	})
	rec := httptest.NewRecorder()
	w := newOpenAIResponsesSSEMessageWriter(rec, 0)
	_, err := w.Write(emptyMessagesSSE([][]byte{visible, blank}))
	require.NoError(t, err)
	require.NoError(t, w.Finish())
	require.Contains(t, rec.Body.String(), "visible")
	require.Contains(t, rec.Body.String(), "msg_1")
	require.Equal(t, 1, strings.Count(rec.Body.String(), `"type":"response.output_text.delta"`))
	require.Equal(t, 1, strings.Count(rec.Body.String(), `"type":"response.output_item.done"`))
}

func TestResponsesEmptyMessagesFastPathKeepsItemWhenTextNamesIndexField(t *testing.T) {
	visible := emptyMessageEvent(t, "response.output_text.delta", -1, map[string]any{
		"sequence_number": 0, "item_id": "msg_1", "delta": `the string "output_index" is part of this answer`,
	})
	blank := emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{
		"sequence_number": 1, "item": emptyMessageItem("msg_1", " "),
	})
	rec := httptest.NewRecorder()
	w := newOpenAIResponsesSSEMessageWriter(rec, 0)
	_, err := w.Write(emptyMessagesSSE([][]byte{visible, blank}))
	require.NoError(t, err)
	require.NoError(t, w.Finish())
	require.Contains(t, rec.Body.String(), "output_index")
	require.Equal(t, 1, strings.Count(rec.Body.String(), `"type":"response.output_text.delta"`))
	require.Equal(t, 1, strings.Count(rec.Body.String(), `"type":"response.output_item.done"`))
}

func TestResponsesEmptyMessagesSSEFastPathStagesWhitespaceDeltaWithoutAddedEvent(t *testing.T) {
	const frames = "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"output_index\":0,\"item_id\":\"msg_1\",\"delta\":\" \",\"sequence_number\":0}\n\n" +
		"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"output_index\":0,\"item_id\":\"msg_1\",\"delta\":\"\\n\\t\",\"sequence_number\":1}\n\n" +
		"event: response.output_item.done\ndata: {\"type\":\"response.output_item.done\",\"output_index\":0,\"item\":{\"type\":\"message\",\"id\":\"msg_1\",\"role\":\"assistant\",\"status\":\"completed\",\"content\":[{\"type\":\"output_text\",\"text\":\" \"}]},\"sequence_number\":2}\n\n"
	rec := httptest.NewRecorder()
	w := newOpenAIResponsesSSEMessageWriter(rec, 0)
	_, err := w.Write([]byte(frames))
	require.NoError(t, err)
	require.NoError(t, w.Finish())
	require.Empty(t, rec.Body.String())
}

func TestResponsesEmptyMessagesSSEPreservesFieldsAndEOF(t *testing.T) {
	fixture := emptyMessageFixture(t, " ")
	var input bytes.Buffer
	for _, e := range fixture {
		input.WriteString("id: vendor-id\r\nretry: 3000\r\nevent: ")
		input.WriteString(gjson.GetBytes(e, "type").Str)
		input.WriteString("\r\ndata: ")
		input.Write(e)
		input.WriteString("\r\n\r\n")
	}
	body := bytes.TrimSuffix(input.Bytes(), []byte("\r\n"))
	rec := httptest.NewRecorder()
	w := newOpenAIResponsesSSEMessageWriter(rec, 0)
	for _, b := range body {
		_, err := w.Write([]byte{b})
		require.NoError(t, err)
	}
	require.NoError(t, w.Finish())
	require.NotContains(t, rec.Body.String(), "msg_blank")
	require.Equal(t, 8, strings.Count(rec.Body.String(), "id: vendor-id\r\nretry: 3000\r\n"))
	require.False(t, strings.HasSuffix(rec.Body.String(), "\r\n\r\n"))
}

func TestResponsesEmptyMessagesOversizedSSEFramePreservesWire(t *testing.T) {
	for _, chunkSize := range []int{1, 31, 1024} {
		body := []byte("event: vendor.large\r\ndata: {\"type\":\"vendor.large\",\"value\":\"" + strings.Repeat("x", 256) + "\"}\r\n\r\n: heartbeat\r\n\r\n")
		rec := httptest.NewRecorder()
		w := newOpenAIResponsesSSEMessageWriter(rec, 0)
		w.maxFrame = 100
		for offset := 0; offset < len(body); offset += chunkSize {
			_, err := w.Write(body[offset:min(offset+chunkSize, len(body))])
			require.NoError(t, err)
		}
		require.NoError(t, w.Finish())
		require.Equal(t, body, rec.Body.Bytes())
		require.True(t, w.projection.disabled)
		require.LessOrEqual(t, cap(w.frame), 128)
	}
}

func TestResponsesEmptyMessagesOversizedSSEFrameFailsSafeAfterIndexProjection(t *testing.T) {
	rec := httptest.NewRecorder()
	w := newOpenAIResponsesSSEMessageWriter(rec, 0)
	w.maxFrame = 400
	blank := emptyMessageEvent(t, "response.output_item.done", 0, map[string]any{
		"sequence_number": 0,
		"item":            emptyMessageItem("msg_blank", " "),
	})
	_, err := w.Write(emptyMessagesSSE([][]byte{blank}))
	require.NoError(t, err)
	large := emptyMessageEvent(t, "response.output_text.delta", 1, map[string]any{
		"sequence_number": 1,
		"item_id":         "msg_visible",
		"delta":           "visible",
		"padding":         strings.Repeat("x", 512),
	})
	_, err = w.Write(emptyMessagesSSE([][]byte{large}))
	require.ErrorContains(t, err, "after client output projection")
	require.Empty(t, rec.Body.String())
}

func TestResponsesEmptyMessagesWSRelay(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	r := &openAIWSResponseRelay{
		openAIWSForwardAttempt: &openAIWSForwardAttempt{c: c, account: &domain.Account{ID: 1}},
		flusher:                c.Writer,
	}
	for _, event := range repeatedEmptyMessageFixture(t, 85) {
		r.emitStreamMessage(event, true)
	}
	require.True(t, r.wroteDownstream)
	require.NotContains(t, rec.Body.String(), "msg_blank")
	require.Contains(t, rec.Body.String(), "opaque-reasoning-preserved")
	require.Contains(t, rec.Body.String(), `"call_id":"call_1"`)
	require.Equal(t, 8, strings.Count(rec.Body.String(), "data: "))
}

func TestResponsesEmptyMessagesHTTPBridgePreservesReplay(t *testing.T) {
	fixture := emptyMessageFixture(t, " ")
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/event-stream"}},
		Body:       io.NopCloser(bytes.NewReader(emptyMessagesSSE(fixture))),
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, toolCorrector: NewCodexToolCorrector()}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
	payload := []byte(`{"type":"response.create","model":"gpt-5","input":"hi"}`)
	collector := &openAIWSToolCallReplayCollector{}
	var output [][]byte
	result, err := svc.proxyOpenAIWSHTTPBridgeTurnWithFingerprint(
		context.Background(), c, &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey},
		"sk-test", payload, len(payload), "gpt-5", "", "", "", "", 1, nil, collector,
		func(event []byte) error { output = append(output, bytes.Clone(event)); return nil },
	)
	require.NoError(t, err)
	require.Equal(t, 19, result.Usage.OutputTokens)
	require.Len(t, output, 8)
	require.NotContains(t, string(bytes.Join(output, nil)), "msg_blank")
	allItems := collector.AllItems()
	require.Len(t, allItems, 4)
	require.Equal(t, "msg_blank", gjson.GetBytes(allItems[0], "id").Str)
	require.Equal(t, " ", gjson.GetBytes(allItems[0], "content.0.text").Str)
	require.Equal(t, "opaque-reasoning-preserved", gjson.GetBytes(allItems[1], "encrypted_content").Str)
	require.Len(t, collector.Items(), 1)
	require.Equal(t, "call_1", gjson.GetBytes(collector.Items()[0], "call_id").Str)
}

func BenchmarkResponsesEmptyMessagesHTTP(b *testing.B) {
	text := strings.Repeat("ordinary text\n", 128)
	fixture := emptyMessageFixture(b, text)
	events := append([][]byte(nil), fixture[:3]...)
	for i := 0; i < 128; i++ {
		events = append(events, emptyMessageEvent(b, "response.output_text.delta", 0, map[string]any{"item_id": "msg_blank", "delta": "ordinary text\n"}))
	}
	events = append(events, fixture[4:]...)
	wire := emptyMessagesSSE(events)
	account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, toolCorrector: NewCodexToolCorrector()}
	for _, passthrough := range []bool{false, true} {
		name := "Native"
		if passthrough {
			name = "Passthrough"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(wire)))
			for b.Loop() {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(bytes.NewReader(wire))}
				var err error
				if passthrough {
					_, err = svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
				} else {
					_, err = svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
				}
				if err != nil || rec.Body.Len() == 0 {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkResponsesEmptyMessagesDeliveryBoundary(b *testing.B) {
	var wire bytes.Buffer
	for index := 0; index < 128; index++ {
		wire.WriteString("event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"output_index\":0,\"delta\":\"")
		wire.WriteString(strings.Repeat("ordinary text\n", 16))
		wire.WriteString("\"}\n\n")
	}
	input := wire.Bytes()
	var frames [][]byte
	for start := 0; start < len(input); {
		end := bytes.Index(input[start:], []byte("\n\n"))
		if end < 0 {
			break
		}
		end += start + 2
		frames = append(frames, input[start:end])
		start = end
	}
	for _, mode := range []string{"DirectSingleWrite", "DirectPerFrame", "Projection"} {
		mode := mode
		b.Run(mode, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(input)))
			for b.Loop() {
				rec := httptest.NewRecorder()
				if mode == "DirectSingleWrite" {
					if _, err := rec.Write(input); err != nil {
						b.Fatal(err)
					}
					continue
				}
				if mode == "DirectPerFrame" {
					for _, frame := range frames {
						if _, err := rec.Write(frame); err != nil {
							b.Fatal(err)
						}
					}
					continue
				}
				writer := newOpenAIResponsesSSEMessageWriter(rec, appbilling.DefaultMaxLineSize)
				if _, err := writer.Write(input); err != nil {
					b.Fatal(err)
				}
				if err := writer.Finish(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
