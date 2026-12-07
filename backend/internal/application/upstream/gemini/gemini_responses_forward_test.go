package gemini

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGeminiResponsesForwardPreservesTextUsageAndGrounding(t *testing.T) {
	response := `{"candidates":[{"content":{"parts":[{"text":"hello world"}]},"finishReason":"STOP","groundingMetadata":{"webSearchQueries":["query"],"groundingChunks":[{"web":{"uri":"https://example.com/source","title":"Source"}}],"groundingSupports":[{"segment":{"startIndex":0,"endIndex":5,"text":"hello"},"groundingChunkIndices":[0]}]}}],"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":4,"cachedContentTokenCount":3}}`
	for _, stream := range []bool{false, true} {
		t.Run(map[bool]string{false: "json", true: "stream"}[stream], func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			upstream := &geminiCompatHTTPUpstreamStub{response: &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response))}}
			cfg := &config.Config{}
			cfg.Security.URLAllowlist.Enabled = false
			svc := &GeminiMessagesCompatService{httpUpstream: upstream, cfg: cfg}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			c.Set("api_key", &domain.APIKey{ID: 7, UserID: 1})
			account := &domain.Account{ID: 3, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key", "base_url": "https://generativelanguage.googleapis.com"}}
			body := `{"model":"gemini-3-flash","input":"hi","stream":false}`
			if stream {
				body = `{"model":"gemini-3-flash","input":"hi","stream":true}`
				upstream.response.Body = io.NopCloser(strings.NewReader("data: " + response + "\n\n"))
			}
			result, err := svc.ForwardAsResponses(context.Background(), c, account, []byte(body))
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Contains(t, upstream.lastReq.URL.Path, "models/gemini-3-flash:")
			require.Equal(t, 3, result.Usage.CacheReadInputTokens)
			require.Contains(t, rec.Body.String(), "hello world")
			require.Contains(t, rec.Body.String(), "url_citation")
			require.Contains(t, rec.Body.String(), "web_search_call")
			if !stream {
				require.Equal(t, "response", gjson.GetBytes(rec.Body.Bytes(), "object").String())
			} else {
				require.Contains(t, rec.Body.String(), "response.completed")
			}
		})
	}
}
