//go:build unit

package gateway

import (
	"context"
	"errors"
	"net/http"
	"testing"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestOpenAIGatewayService_WorkspaceDeactivatedCleanupPolicy(t *testing.T) {
	for _, tt := range []struct {
		name                  string
		enabled, deleted      bool
		deleteErr             error
		wantDelete, wantError int
	}{
		{name: "enabled", enabled: true, deleted: true, wantDelete: 1},
		{name: "disabled", wantError: 1},
		{name: "reauthorized", enabled: true, wantDelete: 1},
		{name: "delete_failed", enabled: true, deleteErr: errors.New("delete unavailable"), wantDelete: 1, wantError: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testutil.RateLimitAccountRepoStub{DeleteIDs: []int64{911}, DeleteApplied: tt.deleted, DeleteErr: tt.deleteErr}
			invalidator := &testutil.TokenCacheInvalidatorRecorder{}
			cleaner := &testutil.Oauth401RuntimeCleanerRecorder{}
			rateLimits := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			rateLimits.SetSettingService(oauth401AutoDeleteSettingService(t, tt.enabled))
			rateLimits.SetTokenCacheInvalidator(invalidator)
			rateLimits.SetAccountRuntimeStateCleaner(cleaner)
			gateway := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](rateLimits)}
			rateLimits.SetAccountRuntimeBlocker(gateway)
			account := &domain.Account{ID: 911, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Credentials: map[string]any{"refresh_token": "rt-911"}}

			disabled := gateway.handleOpenAIAccountUpstreamError(context.Background(), account, 402, http.Header{}, []byte(`{"error":{"code":"deactivated_workspace","message":"Payment Required"}}`), "gpt-image-2.6-sunburst")

			require.True(t, disabled)
			require.Equal(t, tt.wantDelete, repo.DeleteCalls, "the gateway and generic policy must attempt deletion at most once")
			require.Equal(t, tt.wantError, repo.SetErrorCalls)
			require.Zero(t, repo.TempCalls, "workspace deactivation cannot recover by refreshing a token")
			if tt.deleted {
				require.Len(t, invalidator.Accounts, 1)
				require.Equal(t, []int64{911}, cleaner.DeletedIDs)
				reason, ok := gateway.openaiAccountRuntimeBlockReason.Load(account.ID)
				require.True(t, ok)
				require.Equal(t, "oauth_401_deleted", reason)
			} else if tt.wantError == 0 {
				require.False(t, gateway.IsOpenAIAccountRuntimeBlocked(account), "a stale request must not block a reauthorized account")
				require.True(t, account.Schedulable)
				require.Empty(t, cleaner.DeletedIDs)
				require.Empty(t, invalidator.Accounts)
			} else {
				require.Contains(t, repo.LastErrorMsg, "Workspace deactivated (402)")
				require.True(t, gateway.IsOpenAIAccountRuntimeBlocked(account))
			}
		})
	}
}
