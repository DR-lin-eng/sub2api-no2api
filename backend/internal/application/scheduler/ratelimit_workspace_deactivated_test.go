//go:build unit

package scheduler

import (
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestRateLimitService_WorkspaceDeactivatedCleanup(t *testing.T) {
	for _, tt := range []struct {
		name, platform, accountType, body string
		status                            int
		wantDelete                        bool
	}{
		{"error_code", domain.PlatformOpenAI, domain.AccountTypeOAuth, `{"error":{"code":"deactivated_workspace","message":"Payment Required","type":"upstream_error"}}`, 402, true},
		{"detail_code", domain.PlatformOpenAI, domain.AccountTypeOAuth, `{"detail":{"code":"deactivated_workspace"}}`, 402, true},
		{"response_error_code", domain.PlatformOpenAI, domain.AccountTypeOAuth, `{"response":{"error":{"code":"deactivated_workspace"}}}`, 402, true},
		{"wrapped_error", domain.PlatformOpenAI, domain.AccountTypeOAuth, `{"error":{"message":"{\"error\":{\"code\":\"deactivated_workspace\"}}"}}`, 402, true},
		{"ordinary_payment", domain.PlatformOpenAI, domain.AccountTypeOAuth, `{"error":{"message":"Payment Required"}}`, 402, false},
		{"insufficient_quota", domain.PlatformOpenAI, domain.AccountTypeOAuth, `{"error":{"code":"insufficient_quota"}}`, 402, false},
		{"message_only", domain.PlatformOpenAI, domain.AccountTypeOAuth, `{"error":{"message":"deactivated_workspace"}}`, 402, false},
		{"api_key", domain.PlatformOpenAI, domain.AccountTypeAPIKey, `{"error":{"code":"deactivated_workspace"}}`, 402, false},
		{"other_platform", domain.PlatformAnthropic, domain.AccountTypeOAuth, `{"error":{"code":"deactivated_workspace"}}`, 402, false},
		{"server_error", domain.PlatformOpenAI, domain.AccountTypeOAuth, `{"error":{"code":"deactivated_workspace"}}`, 502, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testutil.RateLimitAccountRepoStub{DeleteIDs: []int64{910}, DeleteApplied: true}
			svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			svc.SetSettingService(oauth401AutoDeleteSettingService(t, true))
			account := &domain.Account{ID: 910, Platform: tt.platform, Type: tt.accountType, Status: domain.StatusActive, Schedulable: true, Credentials: map[string]any{"refresh_token": "rt-910"}}

			disabled := svc.HandleUpstreamError(t.Context(), account, tt.status, http.Header{}, []byte(tt.body))

			if tt.wantDelete {
				require.True(t, disabled)
				require.Equal(t, 1, repo.DeleteCalls)
				require.Equal(t, account.Credentials, repo.DeleteExpected)
				require.Zero(t, repo.SetErrorCalls)
				require.False(t, account.Schedulable)
			} else {
				require.Zero(t, repo.DeleteCalls)
			}
		})
	}
}
