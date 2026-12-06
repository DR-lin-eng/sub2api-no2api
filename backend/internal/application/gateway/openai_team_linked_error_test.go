//go:build unit

package gateway

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type teamLinkedErrorRepo struct {
	testutil.RateLimitAccountRepoStub
	workspaceIDs []string
	revokedIDs   []int64
	revokeErr    error
	order        []string
}

func (r *teamLinkedErrorRepo) RevokeOpenAIWorkspaceAccounts(_ context.Context, workspaceID, _ string) ([]int64, error) {
	r.workspaceIDs = append(r.workspaceIDs, workspaceID)
	r.order = append(r.order, "revoke")
	return r.revokedIDs, r.revokeErr
}

func (r *teamLinkedErrorRepo) DeleteOAuthAccountIfCredentialsUnchanged(ctx context.Context, id int64, credentials map[string]any) ([]int64, bool, error) {
	r.order = append(r.order, "delete")
	return r.RateLimitAccountRepoStub.DeleteOAuthAccountIfCredentialsUnchanged(ctx, id, credentials)
}

type teamLinkedBlocker struct{ blocked []int64 }

func (b *teamLinkedBlocker) BlockAccountScheduling(account *domain.Account, _ time.Time, _ string) {
	b.blocked = append(b.blocked, account.ID)
}

func (*teamLinkedBlocker) ClearAccountSchedulingBlock(int64) {}

func workspaceRevocationSettings(t *testing.T, cleanup, revoke bool) *appsettings.SettingService {
	t.Helper()
	settings := oauth401AutoDeleteSettingService(t, cleanup)
	require.NoError(t, settings.SetOAuth401CleanupSettings(t.Context(), &domain.OAuth401CleanupSettings{Enabled: cleanup, RevokeSameWorkspace: revoke}))
	return settings
}

func TestOpenAITeamLinkedErrorFansOutOncePerTeam(t *testing.T) {
	for _, body := range []string{
		`{"detail":{"code":"deactivated_workspace"}}`,
		`{"error":{"code":"deactivated_workspace","message":"Payment Required"}}`,
		`{"response":{"error":{"code":"deactivated_workspace"}}}`,
	} {
		t.Run(body, func(t *testing.T) {
			repo := &teamLinkedErrorRepo{revokedIDs: []int64{1, 2, 4}}
			blocker := &teamLinkedBlocker{}
			limits := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			limits.SetSettingService(workspaceRevocationSettings(t, false, true))
			limits.SetAccountRuntimeBlocker(blocker)
			trigger := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": " team-1 "}}
			limits.MaybeHandleOpenAITeamLinkedError(t.Context(), trigger, 402, []byte(body))
			limits.MaybeHandleOpenAITeamLinkedError(t.Context(), trigger, 402, []byte(body))
			require.Equal(t, []string{"team-1"}, repo.workspaceIDs)
			require.Equal(t, []int64{1, 2, 4}, blocker.blocked, "every mutated owner and shadow must be blocked immediately")
		})
	}
}

func TestOpenAITeamLinkedErrorRequiresEnabledPolicyAndConfirmedWorkspace(t *testing.T) {
	for _, tt := range []struct {
		name, platform, accountType, workspace, body string
		status                                       int
		enabled                                      bool
	}{
		{"disabled", domain.PlatformOpenAI, domain.AccountTypeOAuth, "team-1", workspaceDeactivatedTestBody, 402, false},
		{"missing_workspace", domain.PlatformOpenAI, domain.AccountTypeOAuth, "", workspaceDeactivatedTestBody, 402, true},
		{"api_key", domain.PlatformOpenAI, domain.AccountTypeAPIKey, "team-1", workspaceDeactivatedTestBody, 402, true},
		{"other_platform", domain.PlatformAnthropic, domain.AccountTypeOAuth, "team-1", workspaceDeactivatedTestBody, 402, true},
		{"token_401", domain.PlatformOpenAI, domain.AccountTypeOAuth, "team-1", `{"error":{"code":"token_expired"}}`, 401, true},
		{"ordinary_402", domain.PlatformOpenAI, domain.AccountTypeOAuth, "team-1", `{"error":{"message":"Payment Required"}}`, 402, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &teamLinkedErrorRepo{}
			limits := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			limits.SetSettingService(workspaceRevocationSettings(t, false, tt.enabled))
			account := &domain.Account{ID: 1, Platform: tt.platform, Type: tt.accountType, Credentials: map[string]any{"chatgpt_account_id": tt.workspace}}
			limits.MaybeHandleOpenAITeamLinkedError(t.Context(), account, tt.status, []byte(tt.body))
			require.Empty(t, repo.workspaceIDs)
		})
	}
	repo := testutil.NewSettingRepositoryStub()
	repo.Data[domain.SettingKeyOAuth401CleanupSettings] = `{"enabled":true}`
	value, err := appsettings.NewSettingService(repo, &config.Config{}).GetOAuth401CleanupSettings(t.Context())
	require.NoError(t, err)
	require.False(t, value.RevokeSameWorkspace, "old settings must keep bulk revocation disabled")
}

func TestOpenAITeamLinkedErrorFailureCanRetry(t *testing.T) {
	repo := &teamLinkedErrorRepo{revokeErr: errors.New("database unavailable"), revokedIDs: []int64{2}}
	limits := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	limits.SetSettingService(workspaceRevocationSettings(t, false, true))
	blocker := &teamLinkedBlocker{}
	limits.SetAccountRuntimeBlocker(blocker)
	account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "team-1"}}
	limits.MaybeHandleOpenAITeamLinkedError(t.Context(), account, 402, []byte(workspaceDeactivatedTestBody))
	require.Empty(t, blocker.blocked, "a failed atomic mutation must not block unmodified accounts")
	repo.revokeErr = nil
	limits.MaybeHandleOpenAITeamLinkedError(t.Context(), account, 402, []byte(workspaceDeactivatedTestBody))
	require.Len(t, repo.workspaceIDs, 2, "database failures must not poison the success deduplication window")
	require.Equal(t, []int64{2}, blocker.blocked)
}

func TestOpenAITeamLinkedErrorRunsBeforeOAuthCleanup(t *testing.T) {
	for _, entry := range []string{"gateway", "ratelimit"} {
		t.Run(entry, func(t *testing.T) {
			repo := &teamLinkedErrorRepo{revokedIDs: []int64{1, 2, 4}}
			repo.DeleteApplied, repo.DeleteIDs = true, []int64{1}
			limits := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			limits.SetSettingService(workspaceRevocationSettings(t, true, true))
			gateway := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](limits)}
			limits.SetAccountRuntimeBlocker(gateway)
			account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Credentials: map[string]any{"chatgpt_account_id": "team-1", "refresh_token": "rt-1"}}
			var disabled bool
			if entry == "gateway" {
				disabled = gateway.handleOpenAIAccountUpstreamError(t.Context(), account, http.StatusPaymentRequired, http.Header{}, []byte(workspaceDeactivatedTestBody))
			} else {
				disabled = limits.HandleUpstreamError(t.Context(), account, http.StatusPaymentRequired, http.Header{}, []byte(workspaceDeactivatedTestBody))
			}
			require.True(t, disabled)
			require.Equal(t, []string{"revoke", "delete"}, repo.order)
			require.Equal(t, 1, repo.DeleteCalls)
			for _, id := range []int64{2, 4} {
				require.True(t, gateway.IsOpenAIAccountRuntimeBlocked(&domain.Account{ID: id, Platform: domain.PlatformOpenAI}))
			}
		})
	}
}
