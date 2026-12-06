//go:build unit

package gemini

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const geminiTransportTestNativeBody = `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`

type geminiTransportTempUnschedRepoStub struct {
	ports.AccountRepository
	calls     int
	lastID    int64
	lastUntil time.Time
}

func (r *geminiTransportTempUnschedRepoStub) SetTempUnschedulable(_ context.Context, id int64, until time.Time, _ string) error {
	r.calls++
	r.lastID = id
	r.lastUntil = until
	return nil
}

func geminiTransportTestAccount() *domain.Account {
	return &domain.Account{
		ID:          700,
		Platform:    domain.PlatformGemini,
		Type:        domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "test-key"},
	}
}

func newGeminiTransportErrorService(upstreamErr error) (*GeminiMessagesCompatService, *geminiCompatHTTPUpstreamStub, *geminiTransportTempUnschedRepoStub) {
	httpStub := &geminiCompatHTTPUpstreamStub{err: upstreamErr}
	repo := &geminiTransportTempUnschedRepoStub{}
	cfg := &config.Config{}
	cfg.Gateway.MaxSameAccountRetriesGemini = 2
	return &GeminiMessagesCompatService{accountRepo: repo, httpUpstream: httpStub, cfg: cfg}, httpStub, repo
}

func requireGeminiTransportFailover(t *testing.T, err error) {
	t.Helper()
	var failoverErr *domain.UpstreamFailoverError
	require.True(t, errors.As(err, &failoverErr), "got %T: %v", err, err)
	require.Equal(t, http.StatusBadGateway, failoverErr.StatusCode)
	require.Equal(t, string(geminiTransportFailoverBody), string(failoverErr.ResponseBody))
}

func TestGeminiForwardNativeTransientTransportErrorFailsOverWithoutRetry(t *testing.T) {
	svc, httpStub, repo := newGeminiTransportErrorService(errors.New(`Post "https://upstream/v1beta/models/gemini-2.5-flash:generateContent": EOF`))
	c, rec := newGeminiNativeTestContext(t)

	start := time.Now()
	result, err := svc.ForwardNative(context.Background(), c, geminiTransportTestAccount(),
		"gemini-2.5-flash", "generateContent", false, []byte(geminiTransportTestNativeBody))

	require.Nil(t, result)
	requireGeminiTransportFailover(t, err)
	require.Equal(t, 1, httpStub.calls)
	require.Less(t, time.Since(start), geminiRetryBaseDelay)
	require.Zero(t, repo.calls)
	require.False(t, c.Writer.Written())
	require.Zero(t, rec.Body.Len())

	raw, ok := c.Get(ops.OpsUpstreamErrorsKey)
	require.True(t, ok)
	events, ok := raw.([]*domain.OpsUpstreamErrorEvent)
	require.True(t, ok)
	require.Len(t, events, 1)
	require.Equal(t, "request_error", events[0].Kind)
}

func TestGeminiForwardNativePersistentTransportErrorUnschedulesAccount(t *testing.T) {
	svc, httpStub, repo := newGeminiTransportErrorService(errors.New(`dial tcp 1.2.3.4:443: connect: connection refused`))
	c, _ := newGeminiNativeTestContext(t)

	before := time.Now()
	_, err := svc.ForwardNative(context.Background(), c, geminiTransportTestAccount(),
		"gemini-2.5-flash", "streamGenerateContent", true, []byte(geminiTransportTestNativeBody))

	requireGeminiTransportFailover(t, err)
	require.Equal(t, 1, httpStub.calls)
	require.Equal(t, 1, repo.calls)
	require.Equal(t, int64(700), repo.lastID)
	require.WithinDuration(t, before.Add(gatewayprotocol.OpenAITransportReachabilityTempUnschedDuration), repo.lastUntil, 5*time.Second)
	require.False(t, c.Writer.Written())
}

func TestGeminiForwardNativeClientCanceledReturnsOriginalError(t *testing.T) {
	svc, httpStub, repo := newGeminiTransportErrorService(context.Canceled)
	c, _ := newGeminiNativeTestContext(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := svc.ForwardNative(ctx, c, geminiTransportTestAccount(),
		"gemini-2.5-flash", "generateContent", false, []byte(geminiTransportTestNativeBody))

	require.ErrorIs(t, err, context.Canceled)
	var failoverErr *domain.UpstreamFailoverError
	require.False(t, errors.As(err, &failoverErr))
	require.Equal(t, 1, httpStub.calls)
	require.Zero(t, repo.calls)
	require.False(t, c.Writer.Written())
}

func TestGeminiForwardNativeCountTokensTransportErrorFallsBackToEstimate(t *testing.T) {
	svc, httpStub, _ := newGeminiTransportErrorService(errors.New("EOF"))
	c, rec := newGeminiNativeTestContext(t)

	result, err := svc.ForwardNative(context.Background(), c, geminiTransportTestAccount(),
		"gemini-2.5-flash", "countTokens", false, []byte(geminiTransportTestNativeBody))

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, 1, httpStub.calls)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"totalTokens"`)
}

func TestGeminiForwardTransportErrorFailsOverWithoutRetry(t *testing.T) {
	svc, httpStub, repo := newGeminiTransportErrorService(errors.New("read tcp 10.0.0.1:1234->1.2.3.4:443: read: connection reset by peer"))
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	body := []byte(`{"model":"gemini-2.5-flash","max_tokens":16,"messages":[{"role":"user","content":"hello"}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))

	result, err := svc.Forward(context.Background(), c, geminiTransportTestAccount(), body)

	require.Nil(t, result)
	requireGeminiTransportFailover(t, err)
	require.Equal(t, 1, httpStub.calls)
	require.Zero(t, repo.calls)
	require.False(t, c.Writer.Written())
}

func TestGeminiForwardAsChatCompletionsTransportErrorFailsOverWithoutRetry(t *testing.T) {
	svc, httpStub, repo := newGeminiTransportErrorService(errors.New("EOF"))
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	body := []byte(`{"model":"gemini-2.5-flash","messages":[{"role":"user","content":"hi"}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, geminiTransportTestAccount(), body)

	require.Nil(t, result)
	requireGeminiTransportFailover(t, err)
	require.Equal(t, 1, httpStub.calls)
	require.Zero(t, repo.calls)
	require.False(t, c.Writer.Written())
}
