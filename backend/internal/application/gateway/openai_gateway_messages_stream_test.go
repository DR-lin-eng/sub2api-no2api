package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenAIMessagesAnthropicStreamContextLengthBeforeVisibleOutputReturnsClientError(t *testing.T) {

	svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}}}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"X-Request-Id": []string{"rid-context-window"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			"event: response.created",
			`data: {"type":"response.created","response":{"id":"resp_context","model":"gpt-5.5","status":"in_progress"}}`,
			"",
			"event: response.in_progress",
			`data: {"type":"response.in_progress","response":{"id":"resp_context","status":"in_progress"}}`,
			"",
			"event: response.failed",
			`data: {"type":"response.failed","response":{"id":"resp_context","status":"failed","usage":{"input_tokens":271533,"output_tokens":0,"total_tokens":271533},"error":{"code":"context_length_exceeded","message":"Your input exceeds the context window of this model. Please adjust your input and try again."}}}`,
			"",
		}, "\n"))),
	}

	result, err := svc.handleAnthropicStreamingResponse(resp, c, &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Name: "acc"}, "gpt-5.5[400k]", "gpt-5.5", "gpt-5.5", time.Now(), 272051)

	require.Error(t, err)
	require.NotNil(t, result)
	assert.False(t, result.ClientOutputStarted)

	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	assert.Equal(t, http.StatusBadRequest, failoverErr.StatusCode)
	assert.False(t, failoverErr.RetryableOnSameAccount)
	assert.Contains(t, string(failoverErr.ResponseBody), "invalid_request_error")
	assert.Contains(t, string(failoverErr.ResponseBody), "context window")
	assert.False(t, c.Writer.Written())
	assert.Empty(t, rec.Body.String())
}

func TestEstimateOpenAIAnthropicStreamInputTokensExcludesInlineImagePayload(t *testing.T) {
	payload := []byte(`{"model":"gpt-5.6","input":[{"type":"input_image","image_url":"data:image/png;base64,` + strings.Repeat("A", 1<<20) + `"}]}`)

	estimated := estimateOpenAIAnthropicStreamInputTokens(payload, "gpt-5.6")

	require.Positive(t, estimated)
	require.Less(t, estimated, 100, "inline base64 bytes must not masquerade as text tokens")
}

func TestOpenAIMessagesAnthropicStreamBuffersStartUntilVisibleOutput(t *testing.T) {

	svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}}}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"X-Request-Id": []string{"rid-visible-output"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			"event: response.created",
			`data: {"type":"response.created","response":{"id":"resp_ok","model":"gpt-5.5","status":"in_progress"}}`,
			"",
			"event: response.output_item.added",
			`data: {"type":"response.output_item.added","output_index":0,"item":{"id":"msg_1","type":"message","role":"assistant","content":[]}}`,
			"",
			"event: response.output_text.delta",
			`data: {"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"Hello"}`,
			"",
			"event: response.output_text.done",
			`data: {"type":"response.output_text.done","output_index":0,"content_index":0}`,
			"",
			"event: response.completed",
			`data: {"type":"response.completed","response":{"id":"resp_ok","status":"completed","usage":{"input_tokens":12345,"output_tokens":3,"total_tokens":12348},"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Hello"}]}]}}`,
			"",
		}, "\n"))),
	}

	result, err := svc.handleAnthropicStreamingResponse(resp, c, &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Name: "acc"}, "gpt-5.5[400k]", "gpt-5.5", "gpt-5.5", time.Now(), 12345)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.ClientOutputStarted)

	body := rec.Body.String()
	require.Contains(t, body, "event: message_start")
	require.Contains(t, body, `"input_tokens":12345`)
	require.Contains(t, body, "event: content_block_delta")
	assert.Less(t, strings.Index(body, "event: message_start"), strings.Index(body, "event: content_block_delta"))
}

func TestOpenAIMessagesAnthropicStreamLocalTTFTUsesCodexFirstEvent(t *testing.T) {

	svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}}}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"X-Request-Id": []string{"rid-first-event"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			"event: codex.rate_limits",
			`data: {"type":"codex.rate_limits","rate_limits":{"allowed":true}}`,
			"",
			"event: response.created",
			`data: {"type":"response.created","response":{"id":"resp_first_event","model":"gpt-5.5","status":"in_progress"}}`,
			"",
			"event: response.output_text.delta",
			`data: {"type":"response.output_text.delta","delta":"Hello"}`,
			"",
			"event: response.completed",
			`data: {"type":"response.completed","response":{"id":"resp_first_event","status":"completed","usage":{"input_tokens":1,"output_tokens":1}}}`,
			"",
		}, "\n"))),
	}

	result, err := svc.handleAnthropicStreamingResponse(
		resp,
		c,
		&domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Name: "first-event"},
		"gpt-5.5",
		"gpt-5.5",
		"gpt-5.5",
		time.Now(),
		1,
	)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.FirstTokenMs)
	require.Less(t, *result.FirstTokenMs, 100,
		"local TTFT should use the first Codex control event while client output stays staged")
}

func TestMessagesPreOutputReadFailureAndImages(t *testing.T) {
	for _, stream := range []bool{false, true} {
		for _, broken := range []bool{true, false} {
			s := &OpenAIGatewayService{cfg: &config.Config{}}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			payload := "data: " + `{"type":"response.completed","response":{"id":"resp_1","status":"completed","model":"gpt-5.4","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]},{"type":"image_generation_call","id":"img","result":"AAA","size":"1024x1024"}],"usage":{"input_tokens":10,"output_tokens":3}}}` + "\n\n"
			resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(payload))}
			if broken {
				resp.Body = io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))
			}
			account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI}
			var result *domain.OpenAIForwardResult
			var err error
			if stream {
				result, err = s.handleAnthropicStreamingResponse(resp, c, account, "gpt-5.4", "gpt-5.4", "gpt-5.4", time.Now(), 0)
			} else {
				result, err = s.handleAnthropicBufferedStreamingResponse(resp, c, account, "gpt-5.4", "gpt-5.4", "gpt-5.4", time.Now())
			}
			if broken {
				var failure *domain.UpstreamFailoverError
				require.ErrorAs(t, err, &failure)
				require.Equal(t, OpenAIUpstreamStreamReadErrorCode, failure.StreamReadErrorCode)
				require.Empty(t, rec.Body.String())
			} else {
				require.NoError(t, err)
				require.Equal(t, 1, result.ImageCount)
				require.Equal(t, []string{"1024x1024"}, result.ImageOutputSizes)
			}
		}
	}
}

func TestChatBackedImageSettlement(t *testing.T) {
	for _, stream := range []bool{true, false} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		body := "data: " + `{"type":"response.output_item.done","item":{"type":"image_generation_call","id":"i1","result":"img"}}` + "\n\ndata: " + `{"type":"response.completed","response":{"model":"gpt-5.4","id":"r1","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]},{"id":"i1","type":"image_generation_call","size":"1024x1024","result":"img"}],"usage":{"input_tokens":1,"output_tokens":4}}}` + "\n\n"
		resp := &http.Response{Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
		s := &OpenAIGatewayService{cfg: &config.Config{}}
		account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI}
		var result *domain.OpenAIForwardResult
		var err error
		if stream {
			result, err = s.HandleChatStreamingResponse(resp, c, account, "gpt-5.4", "gpt-5.4", "gpt-5.4", time.Now(), 0)
		} else {
			result, err = s.handleChatBufferedStreamingResponse(resp, c, account, "gpt-5.4", "gpt-5.4", "gpt-5.4", time.Now())
		}
		require.NoError(t, err)
		require.Equal(t, 1, result.ImageCount)
		require.Equal(t, []string{"1024x1024"}, result.ImageOutputSizes)
	}
}
