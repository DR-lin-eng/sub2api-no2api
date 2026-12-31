//go:build unit

package gemini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const geminiTestPNG = "iVBORw0KGgoAAAANSUhEUg=="

func newGeminiImageTestContext(t *testing.T) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost,
		"/v1beta/models/nana-banana-2:generateContent", strings.NewReader("{}"))
	return c
}

func geminiImageResponse(parts string) string {
	return `{"candidates":[{"content":{"role":"model","parts":[` + parts + `]},"finishReason":"STOP"}]}`
}

func TestCountGeminiImageOutputs(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		want    int
	}{
		{name: "camelCase", payload: geminiImageResponse(`{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}}`), want: 1},
		{name: "snake_case", payload: geminiImageResponse(`{"inline_data":{"mime_type":"image/png","data":"` + geminiTestPNG + `"}}`), want: 1},
		{name: "multiple", payload: geminiImageResponse(`{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},{"inlineData":{"mimeType":"image/webp","data":"` + geminiTestPNG + `"}}`), want: 2},
		{name: "non_image", payload: geminiImageResponse(`{"inlineData":{"mimeType":"audio/mpeg","data":"` + geminiTestPNG + `"}}`), want: 0},
		{name: "empty_data", payload: geminiImageResponse(`{"inlineData":{"mimeType":"image/png","data":""}}`), want: 0},
		{
			name: "mirrored inlineData and fileData same mime counts as one",
			payload: geminiImageResponse(
				`{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},` +
					`{"fileData":{"mimeType":"image/png","fileUri":"https://example.test/image.png"}}`),
			want: 1,
		},
		{
			name: "mirrored snake_case and uppercase mime counts as one",
			payload: geminiImageResponse(
				`{"inline_data":{"mime_type":"IMAGE/PNG","data":"` + geminiTestPNG + `"}},` +
					`{"file_data":{"mime_type":"image/png","file_uri":"https://example.test/image.png"}}`),
			want: 1,
		},
		{
			name: "multiple mirrored images 2 inline and 2 file counts as two",
			payload: geminiImageResponse(
				`{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},` +
					`{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},` +
					`{"fileData":{"mimeType":"image/png","fileUri":"https://example.test/1.png"}},` +
					`{"fileData":{"mimeType":"image/png","fileUri":"https://example.test/2.png"}}`),
			want: 2,
		},
		{
			name: "multiple mirrored images 2 inline and 1 file counts as two",
			payload: geminiImageResponse(
				`{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},` +
					`{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},` +
					`{"fileData":{"mimeType":"image/png","fileUri":"https://example.test/1.png"}}`),
			want: 2,
		},
		{
			name: "multiple mirrored images 1 inline and 2 file counts as two",
			payload: geminiImageResponse(
				`{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},` +
					`{"fileData":{"mimeType":"image/png","fileUri":"https://example.test/1.png"}},` +
					`{"fileData":{"mimeType":"image/png","fileUri":"https://example.test/2.png"}}`),
			want: 2,
		},
		{
			name: "mirrored svg inlineData and fileData counts as one",
			payload: geminiImageResponse(
				`{"inlineData":{"mimeType":"image/svg+xml","data":"PHN2Zz48L3N2Zz4="}},` +
					`{"fileData":{"mimeType":"image/svg+xml","fileUri":"https://example.test/image.svg"}}`),
			want: 1,
		},
		{
			name: "thought inlineData and non-thought fileData same mime counts as one",
			payload: geminiImageResponse(
				`{"thought":true,"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},` +
					`{"fileData":{"mimeType":"image/png","fileUri":"https://example.test/image.png"}}`),
			want: 1,
		},
		{
			name: "multiple candidates each with mirrored inlineData and fileData",
			payload: `{"candidates":[` +
				`{"content":{"role":"model","parts":[{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},{"fileData":{"mimeType":"image/png","fileUri":"https://example.test/1.png"}}]},"finishReason":"STOP"},` +
				`{"content":{"role":"model","parts":[{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},{"fileData":{"mimeType":"image/png","fileUri":"https://example.test/2.png"}}]},"finishReason":"STOP"}` +
				`]}`,
			want: 2,
		},
		{name: "mixed MIME", payload: geminiImageResponse(`{"inlineData":{"mimeType":"image/png","data":"aa"}},{"fileData":{"mimeType":"image/jpeg","fileUri":"url"}}`), want: 2},
		{name: "invalid_json", payload: "not-json", want: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, countGeminiImageOutputs([]byte(tc.payload)))
		})
	}
}

func TestObserveGeminiImageOutputsUsesLargestPayload(t *testing.T) {
	c := newGeminiImageTestContext(t)
	beginGeminiImageOutputObservation(c)
	oneImage := []byte(geminiImageResponse(`{"inlineData":{"mimeType":"image/png","data":"aa"}},{"fileData":{"mimeType":"image/png","fileUri":"url"}}`))
	for range 4 {
		observeGeminiImageOutputs(c, oneImage)
	}
	require.Equal(t, 1, observedGeminiImageOutputs(c), "cumulative SSE chunks must not be double counted")

	observeGeminiImageOutputs(c, []byte(geminiImageResponse(`{"inlineData":{"mimeType":"image/png","data":"`+geminiTestPNG+`"}},{"inlineData":{"mimeType":"image/png","data":"`+geminiTestPNG+`"}}`)))
	observeGeminiImageOutputs(c, []byte(`{"usageMetadata":{"promptTokenCount":9}}`))
	require.Equal(t, 2, observedGeminiImageOutputs(c))
}

func TestBeginGeminiImageOutputObservationResetsPerForward(t *testing.T) {
	c := newGeminiImageTestContext(t)
	beginGeminiImageOutputObservation(c)
	observeGeminiImageOutputs(c, []byte(geminiImageResponse(`{"inlineData":{"mimeType":"image/png","data":"`+geminiTestPNG+`"}}`)))
	require.Equal(t, 1, observedGeminiImageOutputs(c))

	beginGeminiImageOutputObservation(c)
	require.Zero(t, observedGeminiImageOutputs(c))
}

func TestResolveGeminiImageCount(t *testing.T) {
	t.Run("observed custom model", func(t *testing.T) {
		c := newGeminiImageTestContext(t)
		beginGeminiImageOutputObservation(c)
		observeGeminiImageOutputs(c, []byte(geminiImageResponse(`{"inlineData":{"mimeType":"image/png","data":"`+geminiTestPNG+`"}}`)))
		require.False(t, gatewayprotocol.IsImageGenerationModel("nana-banana-2"))
		require.Equal(t, 1, resolveGeminiImageCount(c, "nana-banana-2", "nana-banana-2"))
	})

	t.Run("mapped model fallback", func(t *testing.T) {
		c := newGeminiImageTestContext(t)
		beginGeminiImageOutputObservation(c)
		require.Equal(t, 1, resolveGeminiImageCount(c, "my-image-alias", "gemini-2.5-flash-image"))
	})
}

func TestHandleNativeNonStreamingResponseFeedsImageCounter(t *testing.T) {
	c := newGeminiImageTestContext(t)
	beginGeminiImageOutputObservation(c)
	body := geminiImageResponse(`{"inlineData":{"mimeType":"image/png","data":"` + geminiTestPNG + `"}},{"fileData":{"mimeType":"image/png","fileUri":"url"}}`)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	usage, err := (&GeminiMessagesCompatService{}).handleNativeNonStreamingResponse(c, resp, false)
	require.NoError(t, err)
	require.NotNil(t, usage)
	require.Equal(t, 1, observedGeminiImageOutputs(c))
}
