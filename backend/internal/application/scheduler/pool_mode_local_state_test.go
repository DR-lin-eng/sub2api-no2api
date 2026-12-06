//go:build unit

package scheduler

import (
	"context"
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

var poolModeModelNotFoundBody = []byte(`{"error":{"code":"model_not_found","message":"model not found"}}`)

func TestRateLimitService_HandleUpstreamModelNotFound_PoolModeFailsOverWithoutModelRateLimit(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()
	account.Credentials = map[string]any{"pool_mode": true}

	require.True(t, svc.HandleUpstreamModelNotFound(context.Background(), account, "gpt-5.4", http.StatusNotFound, poolModeModelNotFoundBody))
	require.Zero(t, repo.TempCalls)
	require.Empty(t, repo.ModelRateLimitCalls)
}

func TestRateLimitService_HandleUpstreamModelNotFound_PoolModeHonorsExplicitTempUnschedRule(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()
	account.Credentials["pool_mode"] = true

	require.True(t, svc.HandleUpstreamModelNotFound(context.Background(), account, "gpt-5.4", http.StatusNotFound, poolModeModelNotFoundBody))
	for _, call := range repo.ModelRateLimitCalls {
		require.NotEqual(t, domain.UpstreamModelNotFoundReason, call.Reason, "the default cooldown must not be written")
	}
	require.NotZero(t, repo.TempCalls+len(repo.ModelRateLimitCalls), "an admin-configured rule still applies in pool mode")
}

func TestRateLimitService_HandleUpstreamModelNotFound_PoolModeCustomCodesUseModelRateLimit(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()
	account.Credentials["pool_mode"] = true
	account.Credentials["custom_error_codes_enabled"] = true
	account.Credentials["custom_error_codes"] = []any{float64(http.StatusNotFound)}

	require.True(t, svc.HandleUpstreamModelNotFound(context.Background(), account, "gpt-5.4", http.StatusNotFound, poolModeModelNotFoundBody))
	require.Len(t, repo.ModelRateLimitCalls, 1)
	require.Equal(t, domain.UpstreamModelNotFoundReason, repo.ModelRateLimitCalls[0].Reason)
}
