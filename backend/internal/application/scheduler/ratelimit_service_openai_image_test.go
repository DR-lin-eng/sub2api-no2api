//go:build unit

package scheduler

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestIsOpenAIImageRateLimitError(t *testing.T) {
	imageBody := []byte(`{"error":{"message":"Rate limit reached for gpt-image-2-codex (for limit gpt-image) in organization org on input-images per min: Limit 4000, Used 4000. Please try again in 467ms."}}`)
	textBody := []byte(`{"error":{"message":"Rate limit reached for gpt-5.4 in organization org on tokens per min: Limit 30000, Used 30000. Please try again in 1s."}}`)

	require.True(t, IsOpenAIImageRateLimitError(http.StatusTooManyRequests, imageBody))
	require.False(t, IsOpenAIImageRateLimitError(http.StatusTooManyRequests, textBody))
	require.False(t, IsOpenAIImageRateLimitError(http.StatusBadRequest, imageBody))
}

func TestRateLimitService_HandleOpenAIImageRateLimit_ParsesTryAgainCooldown(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := &domain.Account{ID: 201, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	body := []byte(`{"error":{"type":"rate_limit_exceeded","message":"Rate limit reached for gpt-image-2-codex (for limit gpt-image) on input-images per min. Please try again in 2s."}}`)

	before := time.Now()
	handled := svc.HandleOpenAIImageRateLimit(context.Background(), account, http.StatusTooManyRequests, http.Header{}, body)

	require.True(t, handled)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	call := repo.ModelRateLimitCalls[0]
	require.Equal(t, account.ID, call.AccountID)
	require.Equal(t, domain.OpenAIImageGenerationRateLimitKey, call.Scope)
	require.Equal(t, domain.OpenAIImageRateLimitReason, call.Reason)
	require.WithinDuration(t, before.Add(2*time.Second), call.ResetAt, time.Second)
}

func TestRateLimitService_HandleOpenAIImageRateLimit_DefaultsToOneMinute(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := &domain.Account{ID: 202, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	body := []byte(`{"error":{"type":"rate_limit_exceeded","message":"Rate limit reached for gpt-image-2-codex (for limit gpt-image) on input-images per min."}}`)

	before := time.Now()
	handled := svc.HandleOpenAIImageRateLimit(context.Background(), account, http.StatusTooManyRequests, http.Header{}, body)

	require.True(t, handled)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	call := repo.ModelRateLimitCalls[0]
	require.Equal(t, domain.OpenAIImageGenerationRateLimitKey, call.Scope)
	require.Equal(t, domain.OpenAIImageRateLimitReason, call.Reason)
	require.WithinDuration(t, before.Add(time.Minute), call.ResetAt, time.Second)
}
