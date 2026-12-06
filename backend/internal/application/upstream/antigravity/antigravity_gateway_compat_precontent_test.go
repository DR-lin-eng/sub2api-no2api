//go:build unit

package antigravity

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const antigravityPreContentTextLine = `data: {"response":{"responseId":"resp_7643","candidates":[{"content":{"parts":[{"text":"hello"}]}}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":1}}}` + "\n\n"

func runAntigravityPreContentStream(
	t *testing.T,
	cfg config.GatewayConfig,
	adapter antigravityCompatStreamAdapter,
	interval, maxWait time.Duration,
	feed func(w *io.PipeWriter),
) (*gatewayprotocol.AntigravityStreamResult, error, string, *gin.Context) {
	t.Helper()
	svc := newAntigravityCompatService(cfg, nil)
	c, recorder := testutil.NewAntigravityCompatContext(http.MethodPost, "/", nil)
	reader, writer := io.Pipe()
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: reader}
	type outcome struct {
		result *gatewayprotocol.AntigravityStreamResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := svc.handleAntigravityCompatStreamWithKeepaliveInterval(c, resp, time.Now(), "gemini-3.1-pro", adapter, "test", interval, maxWait)
		done <- outcome{result, err}
	}()
	feedDone := make(chan struct{})
	go func() {
		defer close(feedDone)
		feed(writer)
	}()
	got := <-done
	_ = reader.Close()
	_ = writer.Close()
	<-feedDone
	return got.result, got.err, recorder.Body.String(), c
}

func TestAntigravityCompatPreContentKeepaliveThenContent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name    string
		adapter func() antigravityCompatStreamAdapter
		want    string
	}{
		{"chat completions", func() antigravityCompatStreamAdapter { return newAntigravityChatStreamAdapter("gemini-3.1-pro", false) }, "data: "},
		{"responses", func() antigravityCompatStreamAdapter { return newAntigravityResponsesStreamAdapter("gemini-3.1-pro") }, "event: "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				result, err, body, _ := runAntigravityPreContentStream(t,
					config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}, tt.adapter(), 15*time.Second, 2*time.Minute,
					func(w *io.PipeWriter) {
						time.Sleep(31 * time.Second)
						_, writeErr := io.WriteString(w, antigravityPreContentTextLine)
						if writeErr == nil {
							_ = w.Close()
						}
					})
				require.NoError(t, err)
				require.NotNil(t, result)
				require.NotNil(t, result.FirstTokenMs)
				require.GreaterOrEqual(t, *result.FirstTokenMs, 31000)
				require.Equal(t, 2, strings.Count(body, ": ping\n\n"))
				require.True(t, strings.HasPrefix(body, ": ping\n\n"), body)
				require.Greater(t, strings.Index(body, tt.want), strings.LastIndex(body, ": ping"))
			})
		})
	}
}

func TestAntigravityCompatPreContentKeepaliveCommitsTerminalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name string
		feed func(w *io.PipeWriter)
	}{
		{"silent stream closes", func(w *io.PipeWriter) {
			time.Sleep(16 * time.Second)
			_ = w.Close()
		}},
		{"read error", func(w *io.PipeWriter) {
			time.Sleep(16 * time.Second)
			_ = w.CloseWithError(io.ErrUnexpectedEOF)
		}},
		{"comment-only stream hits deadline", func(w *io.PipeWriter) {
			for range 10 {
				time.Sleep(10 * time.Second)
				if _, err := io.WriteString(w, ": upstream-ping\n\n"); err != nil {
					return
				}
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, err, body, c := runAntigravityPreContentStream(t,
					config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize, StreamDataIntervalTimeout: 30},
					newAntigravityResponsesStreamAdapter("gemini-3.1-pro"), 15*time.Second, 50*time.Second, tt.feed)
				require.Error(t, err)
				var failoverErr *domain.UpstreamFailoverError
				require.NotErrorAs(t, err, &failoverErr)
				require.True(t, strings.HasPrefix(body, ": ping\n\n"))
				require.Equal(t, 1, strings.Count(body, "event: error"))
				require.True(t, ops.IsResponseCommitted(c))
			})
		})
	}
}

func TestAntigravityCompatPreContentFailureBeforeKeepaliveStillFailsOver(t *testing.T) {
	gin.SetMode(gin.TestMode)
	synctest.Test(t, func(t *testing.T) {
		result, err, body, c := runAntigravityPreContentStream(t,
			config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}, newAntigravityResponsesStreamAdapter("gemini-3.1-pro"),
			15*time.Second, 2*time.Minute,
			func(w *io.PipeWriter) {
				time.Sleep(5 * time.Second)
				_ = w.Close()
			})
		require.Nil(t, result)
		var failoverErr *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failoverErr)
		require.Empty(t, body)
		require.False(t, ops.IsResponseCommitted(c))
	})
}

func TestAntigravityCompatPreContentKeepaliveFollowsGlobalSwitch(t *testing.T) {
	enabled := newAntigravityCompatService(config.GatewayConfig{StreamKeepaliveInterval: 10}, nil)
	require.Equal(t, 10*time.Second, enabled.antigravityCompatKeepaliveInterval())
	disabled := newAntigravityCompatService(config.GatewayConfig{}, nil)
	require.Zero(t, disabled.antigravityCompatKeepaliveInterval())
}

func TestAntigravityCompatPreContentWindowStartsAtBodyNotRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	synctest.Test(t, func(t *testing.T) {
		svc := newAntigravityCompatService(config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}, nil)
		c, recorder := testutil.NewAntigravityCompatContext(http.MethodPost, "/", nil)
		resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(antigravityPreContentTextLine))}
		slowHeadersStart := time.Now().Add(-3 * time.Minute)

		result, err := svc.handleAntigravityCompatStreamWithKeepaliveInterval(c, resp, slowHeadersStart, "gemini-3.1-pro",
			newAntigravityChatStreamAdapter("gemini-3.1-pro", false), "test", 15*time.Second, 2*time.Minute)

		require.NoError(t, err)
		require.NotNil(t, result)
		require.NotContains(t, recorder.Body.String(), ": ping")
		require.Contains(t, recorder.Body.String(), "hello")
	})
}
