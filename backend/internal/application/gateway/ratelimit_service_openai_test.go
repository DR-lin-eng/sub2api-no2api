//go:build unit

package gateway

import (
	"context"
	"net/http"
	"testing"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestCodexPrewarmContinuation429KeepsObservationWithoutSchedulingBlocks(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{}
	rateSvc := appscheduler.NewRateLimitService(repo, nil, nil, nil, nil)
	gateway := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](rateSvc)}
	account := &domain.Account{
		ID:          126,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{
			"plan_type":                  "plus",
			"temp_unschedulable_enabled": true,
			"temp_unschedulable_rules": []any{
				map[string]any{
					"error_code":       float64(http.StatusTooManyRequests),
					"keywords":         []any{"limit reached"},
					"duration_minutes": float64(30),
				},
			},
		},
		Extra: map[string]any{domain.CodexPrewarmContinuationExtraKey: true},
	}
	headers := http.Header{}
	headers.Set("x-codex-primary-used-percent", "100")
	headers.Set("x-codex-primary-reset-after-seconds", "7200")
	headers.Set("x-codex-primary-window-minutes", "10080")
	body := []byte(`{"error":{"type":"usage_limit_reached","message":"limit reached","plan_type":"free"}}`)

	shouldDisable := gateway.handleOpenAIAccountUpstreamError(
		context.Background(), account, http.StatusTooManyRequests, headers, body, "gpt-5.5",
	)

	require.False(t, shouldDisable)
	require.Zero(t, repo.RateLimitedCalls)
	require.Zero(t, repo.ModelRateLimitCalls)
	require.Zero(t, repo.TempCalls)
	require.Zero(t, repo.SetErrorCalls)
	require.False(t, gateway.IsOpenAIAccountRuntimeBlocked(account))
	require.Equal(t, 1, repo.UpdateExtraCalls, "Codex usage headers remain observational")
	require.Equal(t, "free", account.Credentials["plan_type"])
}
