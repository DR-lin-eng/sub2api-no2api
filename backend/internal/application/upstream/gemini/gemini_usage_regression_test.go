//go:build unit

package gemini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGeminiStreamsRetainUsageAfterPartialMetadata(t *testing.T) {
	const measured = `data: {"candidates":[{"content":{"parts":[{"text":"ok"}]}}],"usageMetadata":{"promptTokenCount":13,"cachedContentTokenCount":3,"candidatesTokenCount":4,"thoughtsTokenCount":1,"candidatesTokensDetails":[{"modality":"IMAGE","tokenCount":3}]}}` + "\n\n"
	const update = `data: {"usage_metadata":{"candidates_token_count":9,"prompt_token_count":null}}` + "\n\n"
	const corrected = `data: {"candidates":[{"finishReason":"STOP"}],"usageMetadata":{"cachedContentTokenCount":0,"thoughtsTokenCount":0}}` + "\n\n"
	stream := measured + update + update + corrected + "data: [DONE]\n\n"
	zero := 0
	want := domain.ClaudeUsage{ReasoningTokens: &zero, InputTokens: 13, OutputTokens: 9, ImageOutputTokens: 3}
	assertGeminiStreamUsage(t, stream, want)
}
func assertGeminiStreamUsage(t *testing.T, stream string, want domain.ClaudeUsage) {
	t.Helper()
	const model = "gemini-2.5-flash"
	newResponse := func() *http.Response {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(stream))}
	}
	newContext := func(rec *httptest.ResponseRecorder) *gin.Context {
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
		return c
	}
	svc := &GeminiMessagesCompatService{}

	t.Run("Chat Completions", func(t *testing.T) {
		rec := httptest.NewRecorder()
		result, err := svc.handleChatCompletionsStreamingResponseFromGemini(newContext(rec), newResponse(), time.Now(), model, false, true)
		require.NoError(t, err)
		require.Equal(t, &want, result.usage)
		require.Contains(t, rec.Body.String(), "data: [DONE]")
	})
	t.Run("Messages", func(t *testing.T) {
		result, err := svc.handleStreamingResponse(newContext(httptest.NewRecorder()), newResponse(), time.Now(), model)
		require.NoError(t, err)
		require.Equal(t, &want, result.usage)
	})
	t.Run("Gemini native", func(t *testing.T) {
		rec := httptest.NewRecorder()
		result, err := svc.handleNativeStreamingResponse(newContext(rec), newResponse(), time.Now(), false)
		require.NoError(t, err)
		require.Equal(t, &want, result.usage)
		require.Equal(t, stream, rec.Body.String())
	})
	t.Run("collected stream", func(t *testing.T) {
		_, usage, err := collectGeminiSSE(strings.NewReader(stream), false)
		require.NoError(t, err)
		require.Equal(t, &want, usage)
	})
}
