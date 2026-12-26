//go:build unit

package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRawChatNewlineKeepalivesPreserveContentAndUsage(t *testing.T) {
	const delta = `data: {"id":"chatcmpl_1","choices":[{"index":0,"delta":{"content":"hello\n\nworld"}}]}` + "\n\n"
	const usage = `data: {"id":"chatcmpl_1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":9,"total_tokens":16}}` + "\n\n"
	const expected = delta + usage + "data: [DONE]\n\n"
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{},
		Body: io.NopCloser(strings.NewReader("\n\n" + delta + "\n\n\n" + usage + "\n" + "data: [DONE]\n\n\n"))}
	svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig()}
	result, err := svc.streamRawChatCompletions(c, resp, rawChatCompletionsTestAccount(), "model", "model", "model", nil, nil, time.Now(), 0)
	require.NoError(t, err)
	require.Equal(t, 7, result.Usage.InputTokens)
	require.Equal(t, 9, result.Usage.OutputTokens)
	require.Equal(t, expected, rec.Body.String())
}

func TestImagesNewlineKeepalivesPreserveContentAndUsage(t *testing.T) {
	const completed = `data: {"type":"image_generation.completed","b64_json":"aW1hZ2U=","usage":{"input_tokens":7,"output_tokens":9}}` + "\n\n"
	const expected = completed + "data: [DONE]\n\n"
	for _, interval := range []int{0, 30} {
		name := "synchronous"
		if interval > 0 {
			name = "asynchronous"
		}
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader("\n\n" + completed + "\n\n" + "data: [DONE]\n\n\n"))}
			svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{ImageStreamDataIntervalTimeout: interval}}}
			usage, images, _, _, err := svc.handleOpenAIImagesStreamingResponse(resp, c, time.Now())
			require.NoError(t, err)
			require.Equal(t, 7, usage.InputTokens)
			require.Equal(t, 9, usage.OutputTokens)
			require.Equal(t, 1, images)
			require.Equal(t, expected, rec.Body.String())
		})
	}
}

func TestMultimodalNewlineKeepalivesPreserveFrames(t *testing.T) {
	const first = "event: image_generation.completed\r\n" + `data: {"b64_json":"aW1hZ2U="}` + "\r\n\r\n"
	const second = ": upstream ping\n\n"
	var frames []string
	err := ReadMultimodalSSEFrames(strings.NewReader("\n\n"+first+"\r\n\r\n"+second+"\n\n"), 1<<20, func(frame []byte) error {
		frames = append(frames, string(frame))
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, []string{first, second}, frames)
}

func TestGrokNewlineKeepalivesPreserveEvents(t *testing.T) {
	const first = "event: response.output_text.delta\r\n" + `data: {"type":"response.output_text.delta","delta":"hello\n\nworld"}` + "\r\n\r\n"
	const second = ": keepalive\n\n"
	require.Equal(t, first+second, filterGrokPingTestInput(t, "\n\n"+first+"\r\n"+second+"\n\n"))
}
