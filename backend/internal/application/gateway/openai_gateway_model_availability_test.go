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

func TestAvailabilityTracksMappedTransientThroughWarmCache(t *testing.T) {
	group := int64(7)
	a := domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, GroupIDs: []int64{group}, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "target"}}}
	repo := &testutil.MockAccountRepoForPlatform{Accounts: []domain.Account{a}}
	svc := &OpenAIGatewayService{accountRepo: repo, cfg: testConfig()}
	get := func() ModelAvailabilityDiagnosis {
		return svc.DiagnoseModelAvailabilityForPlatform(t.Context(), &group, "alias", domain.PlatformOpenAI)
	}
	require.Nil(t, get().RecoveryRetryAt)
	repo.Accounts = nil
	now := time.Now()
	svc.blockOpenAIAccountModelTransient(&a, "target", 45*time.Second, now)
	result := get()
	require.False(t, result.AllModelSupportingAccountsRateLimited)
	require.NotNil(t, result.RecoveryRetryAt)
	require.WithinDuration(t, now.Add(45*time.Second), *result.RecoveryRetryAt, time.Second)
	svc.clearOpenAIAccountModelTransientState(1, "target")
	require.Nil(t, get().RecoveryRetryAt)
}
func TestAvailabilityDistinguishesModelCooldownFromRateLimit(t *testing.T) {
	for _, reason := range []string{"upstream_404_model_not_found", "upstream_401_model_not_found", "upstream_400_codex_plan_gated_model", "openai_image_capability_lost", "temp_unschedulable", "cline_pass_unavailable", domain.OpenAIModelRateLimitReason} {
		model := "rate_limited=3"
		group := int64(7)
		until := time.Now().Add(time.Minute)
		a := domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, GroupIDs: []int64{group}, Extra: map[string]any{domain.ModelRateLimitsKey: map[string]any{model: map[string]any{"reason": reason, "rate_limit_reset_at": until.Format(time.RFC3339)}}}}
		svc := &OpenAIGatewayService{accountRepo: &testutil.MockAccountRepoForPlatform{Accounts: []domain.Account{a}}, cfg: testConfig()}
		diag := svc.DiagnoseModelAvailabilityForPlatform(t.Context(), &group, model, domain.PlatformOpenAI)
		require.NotNil(t, diag.RecoveryRetryAt, reason)
		require.Equal(t, reason == domain.OpenAIModelRateLimitReason, diag.AllModelSupportingAccountsRateLimited, reason)
		expired := diag.resolveCooldown(until.Add(time.Second), nil)
		require.Nil(t, expired.RecoveryRetryAt)
		require.False(t, expired.AllModelSupportingAccountsRateLimited)
	}
}
