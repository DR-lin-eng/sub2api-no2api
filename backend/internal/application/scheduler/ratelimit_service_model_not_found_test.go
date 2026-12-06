//go:build unit

package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestRateLimitService_HandleUpstreamError_ModelNotFoundUsesModelRateLimit(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()

	handled := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusNotFound,
		http.Header{},
		[]byte(`{"error":{"code":"model_not_found","message":"model not found"}}`),
		"gpt-5.4",
	)

	require.True(t, handled)
	require.Zero(t, repo.TempCalls)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	call := repo.ModelRateLimitCalls[0]
	require.Equal(t, account.ID, call.AccountID)
	require.Equal(t, "gpt-5.4", call.Scope)
	require.Equal(t, domain.UpstreamModelNotFoundReason, call.Reason)
	require.WithinDuration(t, time.Now().Add(upstreamModelNotFoundCooldown), call.ResetAt, 5*time.Second)
}

func TestRateLimitService_HandleUpstreamError_ModelNotFoundWriteFailureDoesNotTempUnschedule(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{ModelRateLimitErr: errors.New("write failed")}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()

	handled := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusNotFound,
		http.Header{},
		[]byte(`{"error":{"code":"model_not_found","message":"model not found"}}`),
		"gpt-5.4",
	)

	require.True(t, handled)
	require.Zero(t, repo.TempCalls)
	require.Len(t, repo.ModelRateLimitCalls, 1)
}

func TestRateLimitService_HandleUpstreamError_Bare404UsesModelScopedTempUnschedulableWhenModelKnown(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()

	handled := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusNotFound,
		http.Header{},
		[]byte(`{"error":{"message":"endpoint not found"}}`),
		"gpt-5.4",
	)

	require.True(t, handled)
	require.Zero(t, repo.TempCalls)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	call := repo.ModelRateLimitCalls[0]
	require.Equal(t, account.ID, call.AccountID)
	require.Equal(t, "gpt-5.4", call.Scope)
	require.WithinDuration(t, time.Now().Add(10*time.Minute), call.ResetAt, 5*time.Second)

	var state domain.TempUnschedState
	require.NoError(t, json.Unmarshal([]byte(call.Reason), &state))
	require.Equal(t, http.StatusNotFound, state.StatusCode)
	require.Equal(t, "not found", state.MatchedKeyword)
}

func TestRateLimitService_HandleUpstreamError_Bare404WithoutModelKeepsAccountTempUnschedulable(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()

	handled := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusNotFound,
		http.Header{},
		[]byte(`{"error":{"message":"endpoint not found"}}`),
	)

	require.True(t, handled)
	require.Equal(t, 1, repo.TempCalls)
	require.Empty(t, repo.ModelRateLimitCalls)
}

func TestRateLimitService_HandleUpstreamError_ModelTempWriteFailureNeverWidensToAccount(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{ModelRateLimitErr: errors.New("write failed")}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()

	handled := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusNotFound,
		http.Header{},
		[]byte(`{"error":{"message":"endpoint not found"}}`),
		"gpt-5.4",
	)

	require.True(t, handled)
	require.Zero(t, repo.TempCalls)
	require.Len(t, repo.ModelRateLimitCalls, 1)
}

func TestRateLimitService_HandleTempUnschedulable_PoolModeWithoutCustomPolicySkipsState(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()
	account.Credentials["pool_mode"] = true

	handled := svc.HandleTempUnschedulable(
		context.Background(),
		account,
		http.StatusNotFound,
		[]byte(`{"error":{"message":"endpoint not found"}}`),
		"gpt-5.4",
	)

	require.False(t, handled)
	require.Zero(t, repo.TempCalls)
	require.Empty(t, repo.ModelRateLimitCalls)
}

func TestRateLimitService_HandleTempUnschedulable_PoolModeCustomPolicyUsesModelScope(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()
	account.Credentials["pool_mode"] = true
	account.Credentials["custom_error_codes_enabled"] = true
	account.Credentials["custom_error_codes"] = []any{float64(http.StatusNotFound)}

	handled := svc.HandleTempUnschedulable(
		context.Background(),
		account,
		http.StatusNotFound,
		[]byte(`{"error":{"message":"endpoint not found"}}`),
		"gpt-5.4",
	)

	require.True(t, handled)
	require.Zero(t, repo.TempCalls)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	require.Equal(t, "gpt-5.4", repo.ModelRateLimitCalls[0].Scope)
}

func TestRateLimitService_TempUnschedulableContextPreservesModelForPoolDependency(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()
	account.Credentials["pool_mode"] = true
	ctx := withTempUnschedulableModel(context.Background(), []string{"gpt-5.4"})

	// #4496 calls tryTempUnschedulable from the pool-mode branch without an
	// explicit model argument. The request context must preserve the canonical
	// model so that combined behavior remains model-scoped after it lands.
	handled := svc.TryTempUnschedulable(
		ctx,
		account,
		http.StatusNotFound,
		[]byte(`{"error":{"message":"endpoint not found"}}`),
	)

	require.True(t, handled)
	require.Zero(t, repo.TempCalls)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	require.Equal(t, "gpt-5.4", repo.ModelRateLimitCalls[0].Scope)
}

func TestRateLimitService_HandleUpstreamError_CustomPolicyExclusionSkipsAllState(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()
	account.Credentials["custom_error_codes_enabled"] = true
	account.Credentials["custom_error_codes"] = []any{float64(http.StatusServiceUnavailable)}

	handled := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusNotFound,
		http.Header{},
		[]byte(`{"error":{"message":"endpoint not found"}}`),
		"gpt-5.4",
	)

	require.False(t, handled)
	require.Zero(t, repo.TempCalls)
	require.Empty(t, repo.ModelRateLimitCalls)
}

func TestRateLimitService_HandleTempUnschedulable_AuthenticationFailureStaysAccountScoped(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()
	account.TempUnschedulableReason = "legacy non-JSON reason"
	account.Credentials["temp_unschedulable_rules"] = []any{
		map[string]any{
			"error_code":       float64(http.StatusUnauthorized),
			"keywords":         []any{"unauthorized"},
			"duration_minutes": float64(10),
		},
	}

	handled := svc.HandleTempUnschedulable(
		context.Background(),
		account,
		http.StatusUnauthorized,
		[]byte(`{"error":{"message":"unauthorized"}}`),
		"gpt-5.4",
	)

	require.True(t, handled)
	require.Equal(t, 1, repo.TempCalls)
	require.Empty(t, repo.ModelRateLimitCalls)
}

func TestRateLimitService_ModelTempUnschedulableIsolatesSchedulerByModel(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAIModelNotFoundTempAccount()
	account.Credentials["model_mapping"] = map[string]any{
		"public-a":   "upstream-a",
		"upstream-a": "upstream-b",
	}

	handled := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusNotFound,
		http.Header{},
		[]byte(`{"error":{"message":"endpoint not found"}}`),
		"upstream-a",
	)

	require.True(t, handled)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	call := repo.ModelRateLimitCalls[0]
	require.Equal(t, "upstream-a", call.Scope, "canonical upstream model must not be mapped a second time")

	account.Extra = map[string]any{
		domain.ModelRateLimitsKey: map[string]any{
			call.Scope: map[string]any{
				"rate_limit_reset_at": call.ResetAt.UTC().Format(time.RFC3339),
			},
		},
	}

	require.False(t, account.IsSchedulableForModelWithContext(context.Background(), "public-a"))
	require.True(t, account.IsSchedulableForModelWithContext(context.Background(), "gpt-5.6-sol"))
}

func TestRateLimitService_HandleUpstreamError_CodexPlanGatedModelUsesModelRateLimit(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAICodexPlanGatedOAuthAccount()

	handled := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusBadRequest,
		http.Header{},
		[]byte(`{"detail":"The 'gpt-5.6-sol' model is not supported when using Codex with a ChatGPT account."}`),
		"gpt-5.6-sol",
	)

	require.True(t, handled)
	require.Zero(t, repo.TempCalls)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	call := repo.ModelRateLimitCalls[0]
	require.Equal(t, account.ID, call.AccountID)
	require.Equal(t, "gpt-5.6-sol", call.Scope)
	require.Equal(t, domain.UpstreamCodexPlanGatedModelReason, call.Reason)
	require.WithinDuration(t, time.Now().Add(upstreamCodexPlanGatedModelCooldown), call.ResetAt, 5*time.Second)
}

func TestRateLimitService_HandleUpstreamError_CodexPlanGatedModelRespectsModelMapping(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAICodexPlanGatedOAuthAccount()
	account.Credentials["model_mapping"] = map[string]any{"gpt-5.6-sol": "gpt-5.6-sol-upstream"}

	handled := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusBadRequest,
		http.Header{},
		[]byte(`{"detail":"The 'gpt-5.6-sol-upstream' model is not supported when using Codex with a ChatGPT account."}`),
		"gpt-5.6-sol",
	)

	require.True(t, handled)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	require.Equal(t, "gpt-5.6-sol-upstream", repo.ModelRateLimitCalls[0].Scope)
}

func TestRateLimitService_HandleUpstreamError_CodexPlanGatedModelIgnoresAPIKeyAccount(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAICodexPlanGatedOAuthAccount()
	account.Type = domain.AccountTypeAPIKey

	handled := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusBadRequest,
		http.Header{},
		[]byte(`{"detail":"The 'gpt-5.6-sol' model is not supported when using Codex with a ChatGPT account."}`),
		"gpt-5.6-sol",
	)

	require.False(t, handled)
	require.Empty(t, repo.ModelRateLimitCalls)
}

func TestRateLimitService_CodexPlanGatedImageModelSkipsCooldownOnTextEndpoint(t *testing.T) {
	for _, model := range []string{"gpt-image-1", "gpt-image-1.5", "gpt-image-2"} {
		t.Run(model, func(t *testing.T) {
			repo := &testutil.ModelNotFoundAccountRepoStub{}
			svc := &RateLimitService{accountRepo: repo}
			handled := svc.HandleUpstreamError(
				context.Background(), testutil.OpenAICodexPlanGatedOAuthAccount(), http.StatusBadRequest, http.Header{},
				[]byte(`{"detail":"The '`+model+`' model is not supported when using Codex with a ChatGPT account."}`), model,
			)
			require.True(t, handled)
			require.Empty(t, repo.ModelRateLimitCalls)
		})
	}
}

func TestRateLimitService_CodexPlanGatedImageModelUsesMappedCooldownKeyForGuard(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := testutil.OpenAICodexPlanGatedOAuthAccount()
	account.Credentials["model_mapping"] = map[string]any{"draw-alias": "gpt-image-2"}

	handled := svc.HandleUpstreamError(
		context.Background(), account, http.StatusBadRequest, http.Header{},
		[]byte(`{"detail":"The 'gpt-image-2' model is not supported when using Codex with a ChatGPT account."}`), "draw-alias",
	)
	require.True(t, handled)
	require.Empty(t, repo.ModelRateLimitCalls)
}

func TestRateLimitService_ModelNotFoundImageModelStillCoolsDown(t *testing.T) {
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	handled := svc.HandleUpstreamError(
		context.Background(), testutil.OpenAICodexPlanGatedOAuthAccount(), http.StatusNotFound, http.Header{},
		[]byte(`{"error":{"message":"The model 'gpt-image-2' does not exist","code":"model_not_found"}}`), "gpt-image-2",
	)
	require.True(t, handled)
	require.Len(t, repo.ModelRateLimitCalls, 1)
	require.Equal(t, domain.UpstreamModelNotFoundReason, repo.ModelRateLimitCalls[0].Reason)
}
