//go:build unit

package gateway

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type oauthPrincipalLookupRepo struct {
	refreshAPIAccountRepo
	cancel context.CancelFunc
}

func (r *oauthPrincipalLookupRepo) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	current, err := r.refreshAPIAccountRepo.GetByID(ctx, id)
	if r.cancel != nil {
		r.cancel()
	}
	return current, err
}

func TestOpenAITokenProviderDesktopCachedPrincipal(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reads  int
		reject bool
	}{
		{"identical", 0, false}, {"complete", 0, false}, {"opaque", 1, false},
		{"changed-user", 1, true}, {"changed-workspace", 1, true}, {"changed-mode", 1, true},
		{"mismatched-cache", 1, true}, {"changed-token-claims", 0, true}, {"wrong-owner", 1, true},
		{"canceled", 1, true}, {"unavailable", 1, true}, {"legacy-token", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			account := desktopAuthContextAccount("team", "old-opaque")
			current := domain.SnapshotOAuthRefreshAccount(account)
			repo := &oauthPrincipalLookupRepo{refreshAPIAccountRepo: refreshAPIAccountRepo{account: current}}
			cache := newOpenAITokenCacheStub()
			token := "rotated-opaque"
			switch tc.name {
			case "identical":
				token = account.GetOpenAIAccessToken()
			case "complete":
				token = desktopAuthContextToken(t, "business", time.Now().Add(time.Hour))
			case "changed-user":
				current.Credentials["chatgpt_user_id"] = "different-user"
			case "changed-workspace":
				current.Credentials["chatgpt_account_id"] = "different-workspace"
			case "changed-mode":
				current.Credentials["auth_mode"] = domain.OpenAIAuthModePersonalAccessToken
			case "wrong-owner":
				current.ID++
			case "changed-token-claims":
				token = workspaceRoutingToken("workspace-a", "user-b")
			case "legacy-token":
				delete(account.Credentials, "chatgpt_account_id")
				delete(account.Credentials, "chatgpt_user_id")
				account.Credentials["access_token"] = workspaceRoutingToken("workspace-a", "user-a")
				token = workspaceRoutingToken("workspace-b", "user-a")
			case "canceled":
				repo.cancel = cancel
			case "unavailable":
				repo.getByIDErr = errors.New("private-db-diagnostic")
			}
			if tc.name != "mismatched-cache" {
				current.Credentials["access_token"] = token
			}
			cache.tokens[domain.OpenAITokenCacheKey(account)] = token
			provider := openaiupstream.NewOpenAITokenProvider(repo, cache, nil)
			got, err := provider.GetAccessToken(ctx, account)
			require.Equal(t, tc.reads, repo.getByIDCalls)
			if tc.reject {
				require.Empty(t, got)
				require.Error(t, err)
				require.NotContains(t, err.Error(), token)
				require.NotContains(t, err.Error(), "private-db-diagnostic")
				switch tc.name {
				case "canceled":
					require.ErrorIs(t, err, context.Canceled)
				case "unavailable":
					require.ErrorIs(t, err, domain.ErrOAuthRefreshAccountRereadFailed)
				default:
					require.True(t, isOpenAIOAuthPrincipalChangedError(err))
				}
			} else {
				require.NoError(t, err)
				require.Equal(t, token, got)
			}
			require.Zero(t, cache.setCalled)
			require.Zero(t, cache.lockCalled)
		})
	}
}

func TestOpenAITokenProviderDesktopReauthorizationDuringRefreshLock(t *testing.T) {
	for _, forced := range []bool{false, true} {
		t.Run(fmt.Sprintf("forced=%t", forced), func(t *testing.T) {
			expected := desktopAuthContextAccount("team", "old-opaque")
			expected.Credentials["expires_at"] = time.Now().Add(time.Minute).Format(time.RFC3339)
			current := domain.SnapshotOAuthRefreshAccount(expected)
			current.Credentials["chatgpt_user_id"] = "changed-before-refresh"
			current.Credentials["refresh_token"] = "another-rt"
			repo := &refreshAPIAccountRepo{account: current}
			cache := newOpenAITokenCacheStub()
			client := &tokenExpiredRecoveryOAuthClient{}
			oauth := openaiupstream.NewOpenAIOAuthService(nil, client)
			t.Cleanup(oauth.Stop)
			provider := openaiupstream.NewOpenAITokenProvider(repo, cache, oauth)
			provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), openaiupstream.NewOpenAITokenRefresher(oauth, repo))
			var err error
			if forced {
				err = provider.RefreshAfterUnauthorized(t.Context(), expected)
			} else {
				var token string
				token, err = provider.GetAccessToken(t.Context(), expected)
				require.Empty(t, token)
			}
			require.True(t, isOpenAIOAuthPrincipalChangedError(err), "%v", err)
			require.Zero(t, atomic.LoadInt32(&client.refreshCalls))
			require.Empty(t, cache.tokens)
			require.Equal(t, "another-rt", current.GetOpenAIRefreshToken())
			require.NotEqual(t, current.GetOpenAIRefreshToken(), expected.GetOpenAIRefreshToken())
		})
	}
}

func TestOpenAITokenProviderDesktopVersionlessChangeOnCacheMiss(t *testing.T) {
	account := desktopAuthContextAccount("team", "opaque")
	repo := &refreshAPIAccountRepo{account: domain.SnapshotOAuthRefreshAccount(account)}
	repo.account.Credentials["chatgpt_user_id"] = "different-user"
	cache := newOpenAITokenCacheStub()
	provider := openaiupstream.NewOpenAITokenProvider(repo, cache, nil)
	got, err := provider.GetAccessToken(t.Context(), account)
	require.Empty(t, got)
	require.True(t, isOpenAIOAuthPrincipalChangedError(err))
	require.Empty(t, cache.tokens)
}

func TestOpenAIOAuthDesktopPrincipalUsesImportedUserClaim(t *testing.T) {
	auth := `{"https://api.openai.com/auth":{"chatgpt_user_id":"user-a","user_id":"separate-id","chatgpt_account_id":"workspace-a"}}`
	token := "header." + base64.RawURLEncoding.EncodeToString([]byte(auth)) + ".fixture"
	account := desktopAuthContextAccount("team", token)
	require.NoError(t, openaiupstream.ValidateOpenAIOAuthRequestPrincipal(account, token))
	account.Credentials["chatgpt_user_id"] = "separate-id"
	require.True(t, isOpenAIOAuthPrincipalChangedError(openaiupstream.ValidateOpenAIOAuthRequestPrincipal(account, token)))
}
