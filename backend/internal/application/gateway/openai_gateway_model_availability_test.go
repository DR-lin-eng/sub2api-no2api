//go:build unit

package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestOpenAIDiagnoseModelAvailability_AllSupportingAccountsRateLimited(t *testing.T) {
	resetSoon := time.Now().Add(30 * time.Minute).UTC()
	resetLater := time.Now().Add(90 * time.Minute).UTC()
	repo := &testutil.MockAccountRepoForPlatform{
		Accounts: []domain.Account{
			{
				ID:               1,
				Platform:         domain.PlatformOpenAI,
				Status:           domain.StatusActive,
				Schedulable:      true,
				GroupIDs:         []int64{7},
				RateLimitResetAt: &resetLater,
				Credentials:      map[string]any{"model_mapping": map[string]any{"gpt-5.5": "gpt-5.5"}},
			},
			{
				ID:               2,
				Platform:         domain.PlatformOpenAI,
				Status:           domain.StatusActive,
				Schedulable:      true,
				GroupIDs:         []int64{7},
				RateLimitResetAt: &resetSoon,
				Credentials:      map[string]any{"model_mapping": map[string]any{"gpt-5.5": "gpt-5.5"}},
			},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	svc := &OpenAIGatewayService{accountRepo: repo, cfg: testConfig()}
	groupID := int64(7)

	diag := svc.DiagnoseModelAvailabilityForPlatform(context.Background(), &groupID, "gpt-5.5", domain.PlatformOpenAI)

	require.True(t, diag.HasAccountsInPool)
	require.True(t, diag.HasModelSupport)
	require.True(t, diag.AllModelSupportingAccountsRateLimited)
	require.NotNil(t, diag.RateLimitResetAt)
	require.WithinDuration(t, resetSoon, *diag.RateLimitResetAt, time.Second)
}

func TestOpenAIDiagnoseModelAvailability_MixedRateLimitedAndUsableDoesNotReturnRateLimit(t *testing.T) {
	resetAt := time.Now().Add(30 * time.Minute).UTC()
	repo := &testutil.MockAccountRepoForPlatform{
		Accounts: []domain.Account{
			{
				ID:               1,
				Platform:         domain.PlatformOpenAI,
				Status:           domain.StatusActive,
				Schedulable:      true,
				GroupIDs:         []int64{7},
				RateLimitResetAt: &resetAt,
				Credentials:      map[string]any{"model_mapping": map[string]any{"gpt-5.5": "gpt-5.5"}},
			},
			{
				ID:          2,
				Platform:    domain.PlatformOpenAI,
				Status:      domain.StatusActive,
				Schedulable: true,
				GroupIDs:    []int64{7},
				Credentials: map[string]any{"model_mapping": map[string]any{"gpt-5.5": "gpt-5.5"}},
			},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	svc := &OpenAIGatewayService{accountRepo: repo, cfg: testConfig()}
	groupID := int64(7)

	diag := svc.DiagnoseModelAvailabilityForPlatform(context.Background(), &groupID, "gpt-5.5", domain.PlatformOpenAI)

	require.True(t, diag.HasAccountsInPool)
	require.True(t, diag.HasModelSupport)
	require.False(t, diag.AllModelSupportingAccountsRateLimited)
	require.NotNil(t, diag.RateLimitResetAt)
}
