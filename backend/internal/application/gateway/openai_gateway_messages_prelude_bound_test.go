//go:build unit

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

func runMessagesPreludeStream(t *testing.T) (*httptest.ResponseRecorder, *domain.OpenAIForwardResult, error) {
	t.Helper()

	svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}}}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(strings.Join([]string{
		"event: response.created",
		`data: {"type":"response.created","response":{"id":"resp_prelude","model":"gpt-5.5","status":"in_progress"}}`,
		"",
		"event: response.failed",
		`data: {"type":"response.failed","response":{"id":"resp_prelude","status":"failed","error":{"code":"server_error","message":"upstream exploded"}}}`,
		"",
	}, "\n")))}
	result, err := svc.handleAnthropicStreamingResponse(resp, c, &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Name: "acc"}, "gpt-5.5", "gpt-5.5", "gpt-5.5", time.Now(), 10)
	return rec, result, err
}

func TestOpenAIMessagesPreludeHeldBeforeVisibleOutputFailsOver(t *testing.T) {
	rec, result, err := runMessagesPreludeStream(t)
	var failoverErr *domain.UpstreamFailoverError
	require.True(t, errors.As(err, &failoverErr), "got %v", err)
	require.False(t, result.ClientOutputStarted)
	require.Empty(t, rec.Body.String())
}

func TestOpenAIMessagesPreludeOverCapCommitsInsteadOfGrowing(t *testing.T) {
	previous := openAIMessagesPreludeMaxBytes
	openAIMessagesPreludeMaxBytes = 16
	t.Cleanup(func() { openAIMessagesPreludeMaxBytes = previous })

	rec, result, _ := runMessagesPreludeStream(t)
	require.True(t, result.ClientOutputStarted, "prelude over the cap must be committed")
	require.Contains(t, rec.Body.String(), "message_start")
}
