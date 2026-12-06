//go:build unit

package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func runOpenAIUpstreamKeepaliveStream(t *testing.T, payload string) (*httptest.ResponseRecorder, *gin.Context, *openaiStreamingResult, error) {
	t.Helper()
	cfg := &config.Config{Gateway: config.GatewayConfig{OpenAIFirstOutputTimeoutSeconds: 30, MaxLineSize: appbilling.DefaultMaxLineSize}}
	svc := &OpenAIGatewayService{cfg: cfg, responseHeaderFilter: gatewayprotocol.CompileResponseHeaderFilter(cfg)}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"X-Request-Id": []string{"req-ka"}}, Body: io.NopCloser(strings.NewReader(payload))}
	result, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, &domain.Account{ID: 1, Platform: domain.PlatformOpenAI}, time.Now(), "model", "model")
	return rec, c, result, err
}

const upstreamKeepaliveFrame = "event: keepalive\ndata: {\"type\":\"keepalive\",\"sequence_number\":7,\"private\":\"attempt\"}\n\n"

func TestOpenAIStreamUpstreamKeepaliveBeforeFirstOutputUsesLocalFrame(t *testing.T) {
	payload := upstreamKeepaliveFrame + upstreamKeepaliveFrame +
		"event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_ka\"}}\n\n" +
		"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"hi\"}\n\n" +
		upstreamKeepaliveFrame +
		"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_ka\",\"usage\":{\"input_tokens\":3,\"output_tokens\":2}}}\n\n"

	rec, _, result, err := runOpenAIUpstreamKeepaliveStream(t, payload)
	require.NoError(t, err)
	require.Equal(t, 2, result.usage.OutputTokens)
	body := rec.Body.String()
	local := string(openAIStreamLocalKeepaliveEvent)
	require.True(t, strings.HasPrefix(body, local+local), "pre-output keepalives must be gateway frames: %q", body)
	before, _, ok := strings.Cut(body, "response.created")
	require.True(t, ok)
	require.NotContains(t, before, "private", "raw upstream keepalive must not bypass the stage")
	require.Contains(t, body, `"delta":"hi"`)
	require.Contains(t, body, `"sequence_number":7`, "after first output the stream is forwarded as before")
}

func TestOpenAIStreamUpstreamKeepaliveThenFailureStaysReplaySafe(t *testing.T) {
	payload := upstreamKeepaliveFrame +
		"event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_fail\"}}\n\n" +
		"event: response.failed\ndata: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_fail\",\"error\":{\"code\":\"server_error\",\"message\":\"boom\"}}}\n\n"

	rec, c, _, err := runOpenAIUpstreamKeepaliveStream(t, payload)
	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.Equal(t, string(openAIStreamLocalKeepaliveEvent), rec.Body.String())
	require.Equal(t, -1, OpenAICompactKeepaliveAdjustedWrittenSize(c), "keepalive bytes must remain replay-safe")
}

func TestOpenAIStreamKeepaliveNameWithOtherPayloadIsNotSwallowed(t *testing.T) {
	payload := "event: keepalive\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"x\"}\n\n" +
		"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"r\",\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n"
	rec, _, _, err := runOpenAIUpstreamKeepaliveStream(t, payload)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(rec.Body.String(), "event: keepalive\ndata: {\"type\":\"response.output_text.delta\""), rec.Body.String())
}

func BenchmarkOpenAIStreamUpstreamKeepaliveBeforeFirstOutput(b *testing.B) {

	payload := strings.Repeat(upstreamKeepaliveFrame, 64) +
		"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"hi\"}\n\n" +
		"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"r\",\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n"
	cfg := &config.Config{Gateway: config.GatewayConfig{OpenAIFirstOutputTimeoutSeconds: 30, MaxLineSize: appbilling.DefaultMaxLineSize}}
	svc := &OpenAIGatewayService{cfg: cfg, responseHeaderFilter: gatewayprotocol.CompileResponseHeaderFilter(cfg)}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(payload))}
		if _, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, &domain.Account{ID: 1, Platform: domain.PlatformOpenAI}, time.Now(), "model", "model"); err != nil {
			b.Fatal(err)
		}
	}
}
