//go:build unit

package scheduler

import (
	"context"
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestBedrockThrottlingWithoutModelFallsBackToAccountCooldown(t *testing.T) {
	repo := &testutil.BedrockErrorRepoStub{}
	svc := &RateLimitService{accountRepo: repo}

	shouldDisable := svc.HandleUpstreamError(context.Background(), testutil.NewBedrockErrorTestAccount(), http.StatusTooManyRequests, http.Header{}, []byte(`{"message":"Too many requests, please wait before trying again."}`))

	require.False(t, shouldDisable)
	require.Empty(t, repo.ModelRateLimitCalls)
	require.Len(t, repo.RateLimitedAt, 1)
}
