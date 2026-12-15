//go:build integration

package repository

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestOpenAIOAuthDesktopRotationAcrossProviders(t *testing.T) {
	ctx := t.Context()
	tx := testEntTx(t)
	repo := newAccountRepositoryWithSQL(tx.Client(), tx, nil)
	cache := NewGeminiTokenCache(testRedis(t))
	created := mustCreateAccount(t, tx.Client(), &domain.Account{
		Name: "oauth-rotation-fixture", Platform: domain.PlatformOpenAI,
		Credentials: map[string]any{"chatgpt_account_id": "fixture-ws", "chatgpt_user_id": "fixture-user", "plan_type": "team",
			"access_token": "first-at", "refresh_token": "first-rt", "expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)},
	})
	var requests atomic.Int32
	server := newLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if err := r.ParseForm(); err != nil || r.PostForm.Get("refresh_token") != "first-rt" || r.PostForm.Get("grant_type") != "refresh_token" {
			t.Error("unexpected grant")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"access_token":"second-at","refresh_token":"second-rt","expires_in":3600}`)
	}))
	t.Cleanup(server.Close)
	oauth := openaiupstream.NewOpenAIOAuthService(nil, &openaiOAuthService{tokenURL: server.URL})
	t.Cleanup(oauth.Stop)
	provider := func() *openaiupstream.OpenAITokenProvider {
		return openaiupstream.ProvideOpenAITokenProvider(repo, cache, oauth, refresh.NewOAuthRefreshAPI(repo, cache))
	}
	first, second := provider(), provider()
	account, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	old := domain.SnapshotOAuthRefreshAccount(account)
	require.NoError(t, first.RefreshAfterUnauthorized(ctx, account))
	require.EqualValues(t, 1, requests.Load())
	current, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, "second-rt", current.GetOpenAIRefreshToken())
	require.Positive(t, current.GetCredentialAsInt64("_token_version"))
	got, err := second.GetAccessToken(ctx, old)
	require.NoError(t, err)
	require.Equal(t, "second-at", got)
	require.Equal(t, "first-at", old.GetOpenAIAccessToken())
	updated := domain.SnapshotOAuthRefreshAccount(current)
	updated.Credentials["chatgpt_user_id"] = "other-user"
	updated.Credentials["access_token"] = "third-at"
	updated.Credentials["refresh_token"] = "third-rt"
	applied, err := repo.UpdateOpenAIOAuthCredentialsIfUnchanged(ctx, account.ID, current.Credentials, current.ProxyID, updated.Credentials)
	require.NoError(t, err)
	require.True(t, applied)
	require.NoError(t, cache.SetAccessToken(ctx, domain.OpenAITokenCacheKey(updated), "third-at", time.Minute))
	got, err = second.GetAccessToken(ctx, old)
	require.Empty(t, got)
	var changed *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &changed)
	require.Equal(t, domain.GatewayFailureReason("openai_oauth_account_changed"), changed.Reason)
	require.ErrorAs(t, first.RefreshAfterUnauthorized(ctx, account), &changed)
	require.EqualValues(t, 1, requests.Load(), "do not send a refresh for the replacement user")
	row, err := repo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	require.Equal(t, "third-rt", row.GetOpenAIRefreshToken())
	locked, err := cache.AcquireRefreshLock(ctx, domain.OpenAITokenCacheKey(account), time.Minute)
	require.NoError(t, err)
	require.True(t, locked, "refresh lock must be released after a rejected attempt")
}

func TestOpenAIOAuthDesktopSettingsUpgrade(t *testing.T) {
	ctx := context.Background()
	repo := NewSettingRepository(testEntTx(t).Client())
	key := domain.SettingKeyCodexSimulationSettings
	require.NoError(t, repo.Delete(ctx, key))
	read := func() *settings.CodexSimulationSettings {
		svc := settings.NewSettingService(repo, &config.Config{})
		snapshot, err := svc.GetCodexSimulationSettings(ctx)
		require.NoError(t, err)
		return snapshot
	}
	require.True(t, read().CodexPrewarmRoleRewriteDisabled)
	legacy := `{"state_ttl_seconds":3600,"continuation_mode":"off"}`
	require.NoError(t, repo.Set(ctx, key, legacy))
	require.False(t, read().CodexPrewarmRoleRewriteDisabled)
	raw, err := repo.GetValue(ctx, key)
	require.NoError(t, err)
	require.Equal(t, legacy, raw, "reading a legacy row must not migrate it implicitly")
	svc := settings.NewSettingService(repo, &config.Config{})
	for _, disabled := range []bool{true, false} {
		current := read()
		current.CodexPrewarmRoleRewriteDisabled = disabled
		_, err := svc.SetCodexSimulationSettings(ctx, current)
		require.NoError(t, err)
		require.Equal(t, disabled, read().CodexPrewarmRoleRewriteDisabled)
	}
	_, err = svc.ForceDisableCodexSimulationSettings(ctx)
	require.NoError(t, err)
	require.True(t, read().CodexPrewarmRoleRewriteDisabled)
}
