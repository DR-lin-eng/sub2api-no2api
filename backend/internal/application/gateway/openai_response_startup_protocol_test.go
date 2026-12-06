package gateway

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIResponsesStartupKeepaliveTerminalErrorAndReuse(t *testing.T) {
	c, rec := newOpenAIPassthroughResilienceContext(nil)
	original := c.Writer
	stop := StartOpenAIResponsesSSEKeepalive(c, keepaliveTestInterval)
	defer stop()
	wrapped := c.Writer
	nestedStop := StartOpenAIResponsesSSEKeepalive(c, keepaliveTestInterval)
	nestedStop()
	require.Same(t, wrapped, c.Writer, "Forward must reuse its handler's heartbeat")
	require.Eventually(t, c.Writer.Written, time.Second, time.Millisecond)
	require.True(t, StopOpenAICompactSSEKeepaliveCommitted(c))
	require.Equal(t, -1, OpenAICompactKeepaliveAdjustedWrittenSize(c))
	require.False(t, openAIStreamClientOutputStarted(c, false))
	require.True(t, writeOpenAIResponsesErrorAfterKeepalive(c, http.StatusBadGateway, "upstream_error", "fixture error"))
	require.Contains(t, rec.Body.String(), `"type":"response.failed"`)
	require.Equal(t, 1, strings.Count(rec.Body.String(), `"type":"response.failed"`))
	_, marked := ops.GetOpsStreamError(c)
	require.True(t, marked, "a failure after heartbeat must still reach Ops")
	stop()
	require.Same(t, original, c.Writer)
}

func TestOpenAIResponsesStartupKeepalivePreservesFastHTTPError(t *testing.T) {
	c, rec := newOpenAIPassthroughResilienceContext(nil)
	stop := StartOpenAIResponsesSSEKeepalive(c, time.Hour)
	defer stop()
	require.False(t, StopOpenAICompactSSEKeepaliveCommitted(c))
	c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"message": "fixture limit"}})
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.NotContains(t, rec.Body.String(), ": keepalive")
	require.Contains(t, rec.Header().Get("Content-Type"), "application/json")
}
