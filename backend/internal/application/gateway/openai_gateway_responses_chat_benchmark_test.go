//go:build unit

package gateway

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
)

// Forward one request through the Chat-only fallback, including the upstream
// request body read, response conversion and usage extraction. No network I/O.
func BenchmarkResponsesChatFallback(b *testing.B) {
	for _, tc := range []struct {
		name  string
		size  int
		tools string
	}{
		{"small", 512, ""},
		{"history", 256 << 10, ""},
		{"additional", 256 << 10, `,{"type":"additional_tools","tools":[{"type":"custom","name":"lookup"}]}`},
	} {
		b.Run(tc.name, func(b *testing.B) {
			body := []byte(`{"model":"gpt-5.4","input":[{"role":"user","content":"` + strings.Repeat("x", tc.size) + `"}` + tc.tools + `],"stream":false}`)
			const response = `{"id":"chatcmpl_test","model":"gpt-5.4","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`
			account := forceChatResponsesFallbackAccount()
			upstream := &testutil.HttpUpstreamRecorder{}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			b.SetBytes(int64(len(body)))
			b.ReportAllocs()
			for b.Loop() {
				*upstream = testutil.HttpUpstreamRecorder{Resp: &http.Response{
					StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
					Body: io.NopCloser(strings.NewReader(response)),
				}}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
				result, err := svc.forwardResponsesViaRawChatCompletions(b.Context(), c, account, body, time.Now())
				if err != nil || result == nil || result.Usage.InputTokens != 3 || result.Usage.OutputTokens != 2 || len(upstream.LastBody) < tc.size {
					b.Fatalf("unexpected fallback result: %v", err)
				}
			}
		})
	}
}
