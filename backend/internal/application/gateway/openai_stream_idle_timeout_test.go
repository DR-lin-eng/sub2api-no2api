package gateway

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIResponsesNewlineHeartbeatsPreserveReadActivity(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		name := "native"
		if passthrough {
			name = "passthrough"
		}
		t.Run(name, func(t *testing.T) {
			svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{
				MaxLineSize: appbilling.DefaultMaxLineSize, StreamDataIntervalTimeout: 1, StreamKeepaliveInterval: 1,
			}}, toolCorrector: NewCodexToolCorrector()}
			pr, pw := io.Pipe()
			defer func() { _ = pr.Close() }()
			defer func() { _ = pw.Close() }()
			writerDone := make(chan struct{})
			go func() {
				defer close(writerDone)
				defer func() { _ = pw.Close() }()
				for i := 0; i < 6; i++ {
					if _, err := io.WriteString(pw, "\n"); err != nil {
						return
					}
					time.Sleep(250 * time.Millisecond)
				}
				_, _ = io.WriteString(pw, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\\n\\nworld\"}\n\n"+
					"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_active\",\"output\":[],\"usage\":{\"input_tokens\":7,\"output_tokens\":9}}}\n\n")
			}()
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: pr}
			account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
			var usage *domain.OpenAIUsage
			var firstTokenMs *int
			if passthrough {
				result, err := svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
				require.NoError(t, err)
				usage = result.usage
				firstTokenMs = result.firstTokenMs
			} else {
				result, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
				require.NoError(t, err)
				usage = result.usage
				firstTokenMs = result.firstTokenMs
			}
			<-writerDone
			require.Equal(t, 7, usage.InputTokens)
			require.Equal(t, 9, usage.OutputTokens)
			require.False(t, strings.HasPrefix(rec.Body.String(), "\n"))
			require.NotContains(t, rec.Body.String(), "\n\n\n")
			require.Contains(t, rec.Body.String(), `"delta":"hello\n\nworld"`)
			require.Contains(t, rec.Body.String(), ":\n\n", "downstream keepalive must continue while upstream no-op lines are filtered")
			require.NotNil(t, firstTokenMs)
			require.GreaterOrEqual(t, *firstTokenMs, 1000, "upstream heartbeat must not count as the first output token")
		})
	}
}

func TestRelayStallsIdleDeadlineTracksLastRead(t *testing.T) {

	svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{
		MaxLineSize: appbilling.DefaultMaxLineSize, StreamDataIntervalTimeout: 1,
	}}}
	pr, pw := io.Pipe()
	defer func() { _ = pr.Close() }()
	defer func() { _ = pw.Close() }()
	go func() {
		time.Sleep(250 * time.Millisecond)
		_, _ = io.WriteString(pw, "data: {\"type\":\"response.created\",\"response\":{\"id\":\"r\"}}\n\n")
	}()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: pr}
	account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	start := time.Now()
	_, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, account, start, "model", "model")
	elapsed := time.Since(start)
	t.Logf("idle timeout after %s (last upstream read at approximately 250ms)", elapsed)
	require.Error(t, err)
	require.GreaterOrEqual(t, elapsed, 1200*time.Millisecond, "do not shorten the configured idle interval")
	require.Less(t, elapsed, 1800*time.Millisecond, "do not wait for the next full polling interval")
	var failover *domain.UpstreamFailoverError
	require.True(t, errors.As(err, &failover), "an idle attempt with no model output should remain failover-safe")
	require.True(t, failover.SafeToFailoverAfterWrite)
	require.Empty(t, rec.Body.String())
}

func TestRelayStallsIdleFailoverBoundary(t *testing.T) {

	for _, output := range []bool{false, true} {
		name := "before_output"
		if output {
			name = "after_output"
		}
		t.Run(name, func(t *testing.T) {
			svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{
				MaxLineSize: appbilling.DefaultMaxLineSize, StreamDataIntervalTimeout: 1,
			}}}
			pr, pw := io.Pipe()
			defer func() { _ = pr.Close() }()
			defer func() { _ = pw.Close() }()
			go func() {
				frame := "data: {\"type\":\"response.created\",\"response\":{\"id\":\"r\"}}\n\n"
				if output {
					frame += "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n"
				}
				_, _ = io.WriteString(pw, frame)
			}()
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: pr}
			account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
			_, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
			require.Error(t, err)
			var failover *domain.UpstreamFailoverError
			if output {
				require.False(t, errors.As(err, &failover), "partial output must not be replayed")
				require.Contains(t, rec.Body.String(), "hello")
				require.Contains(t, rec.Body.String(), "stream_timeout")
			} else {
				require.ErrorAs(t, err, &failover)
				require.Empty(t, rec.Body.String())
			}
		})
	}
}
