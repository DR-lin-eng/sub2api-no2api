//go:build unit

package gateway

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type openAIImagesBalanceRepoStub struct {
	ports.AccountRepository
	scope  string
	reason string
	until  time.Time
}

func (r *openAIImagesBalanceRepoStub) SetModelRateLimit(_ context.Context, _ int64, scope string, resetAt time.Time, reason ...string) error {
	r.scope = scope
	r.until = resetAt
	if len(reason) > 0 {
		r.reason = reason[0]
	}
	return nil
}

func TestForwardOpenAIImagesAPIKeyInsufficientBalanceFailsOverWithImageCooldown(t *testing.T) {

	body := []byte(`{"model":"gpt-image-1","prompt":"cat"}`)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewReader(body))
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusBadRequest,
		Header:     http.Header{"Content-Type": []string{"application/json"}, "Retry-After": []string{"23"}},
		Body:       io.NopCloser(strings.NewReader(`{"error":{"code":"insufficient_balance","message":"Insufficient balance"}}`)),
	}}
	svc := newOpenAIImagesService(upstream)
	repo := &openAIImagesBalanceRepoStub{}
	svc.accountRepo = repo
	parsed, err := svc.ParseOpenAIImagesRequest(c, body)
	require.NoError(t, err)

	_, err = svc.ForwardImages(context.Background(), c, newOpenAIImagesAPIKeyAccount(), body, parsed, "")

	var failoverErr *domain.UpstreamFailoverError
	require.True(t, errors.As(err, &failoverErr), "got %T: %v", err, err)
	require.Equal(t, domain.OpenAIImagesInsufficientBalanceReason, failoverErr.Reason)
	require.Equal(t, http.StatusPaymentRequired, failoverErr.ClientStatusCode)
	require.True(t, failoverErr.ShouldRetryNextAccount())
	require.Equal(t, "23", failoverErr.ResponseHeaders.Get("Retry-After"))
	require.Equal(t, domain.OpenAIImageGenerationRateLimitKey, repo.scope)
	require.Equal(t, domain.OpenAIImagesBalanceRateLimitReason, repo.reason)
	require.WithinDuration(t, time.Now().Add(domain.OpenAIImagesBalanceCooldown), repo.until, 2*time.Second)
	require.False(t, c.Writer.Written())
}
