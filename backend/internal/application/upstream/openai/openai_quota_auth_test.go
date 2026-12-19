//go:build unit

package openai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/adminaccess"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type quotaAuthRepo struct {
	*stubQuotaAccountRepo
	attempted   []int64
	beforeWrite func()
	writeErr    error
}

func (r *quotaAuthRepo) SetOpenAIOAuthErrorIfCredentialsUnchanged(_ context.Context, id int64, credentials map[string]any, proxyID *int64, message string) (bool, error) {
	r.attempted = append(r.attempted, id)
	if r.writeErr != nil {
		return false, r.writeErr
	}
	if r.beforeWrite != nil {
		r.beforeWrite()
	}
	a := r.accounts[id]
	if !reflect.DeepEqual(a.Credentials, credentials) || !reflect.DeepEqual(a.ProxyID, proxyID) {
		return false, nil
	}
	a.Status, a.Schedulable, a.ErrorMessage = domain.StatusError, false, message
	return true, nil
}

func TestOpenAIQuotaRefreshRevokedToken(t *testing.T) {
	const revoked = `{"error":{"message":"Encountered invalidated oauth token for user private-id","code":"token_revoked"}}`
	for _, tc := range []struct {
		name         string
		body         string
		status       int
		shadow       bool
		readOnly     bool
		stale        bool
		reauthorized bool
		failWrite    bool
		wantError    bool
	}{
		{name: "revoked", body: revoked, status: 401, wantError: true},
		{name: "shadow uses parent", body: revoked, status: 401, shadow: true, wantError: true},
		{name: "code beyond display truncation", body: `{"error":{"message":"` + strings.Repeat("x", 300) + `","code":"token_invalidated"}}`, status: 401, wantError: true},
		{name: "explicit message without code", body: `{"error":{"message":"Encountered invalidated OAuth token for user private-id"}}`, status: 401, wantError: true},
		{name: "refreshable expiry", body: `{"error":{"code":"token_expired"}}`, status: 401},
		{name: "generic 401", body: `{"error":{"message":"Unauthorized"}}`, status: 401},
		{name: "rate limit", body: revoked, status: 429},
		{name: "restricted", body: revoked, status: 401},
		{name: "read only", body: revoked, status: 401, readOnly: true},
		{name: "old cached token", body: revoked, status: 401, stale: true},
		{name: "reauthorized during request", body: revoked, status: 401, reauthorized: true},
		{name: "failed write", body: revoked, status: 401, failWrite: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner := &domain.Account{ID: 42, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true,
				Credentials: map[string]any{"access_token": "test-token", "chatgpt_account_id": "test-workspace", "refresh_token": "test-refresh"}}
			shadow := &domain.Account{ID: 43, ParentAccountID: &owner.ID, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
			repo := &quotaAuthRepo{stubQuotaAccountRepo: &stubQuotaAccountRepo{accounts: map[int64]*domain.Account{42: owner, 43: shadow}}}
			if tc.failWrite {
				repo.writeErr = errors.New("write failed")
			}
			if tc.reauthorized {
				repo.beforeWrite = func() {
					replacement := domain.SnapshotOAuthRefreshAccount(owner)
					replacement.Credentials["access_token"] = "reauthorized"
					repo.accounts[owner.ID] = replacement
				}
			}
			cache := newOpenAITokenCacheStub()
			key := domain.OpenAITokenCacheKey(owner)
			cache.tokens[key] = "test-token"
			if tc.stale {
				owner.Credentials["access_token"] = "replacement"
			}
			provider := NewOpenAITokenProvider(repo, cache, nil)
			blocker := &testutil.RuntimeBlockRecorder{}
			provider.SetAccountRuntimeBlocker(blocker)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			svc := NewOpenAIQuotaService(repo, nil, provider, newQuotaRedirectingFactory(srv), nil)
			query := svc.RefreshUsage
			if tc.readOnly {
				query = svc.QueryUsage
			}
			id := owner.ID
			if tc.shadow {
				id = shadow.ID
			}
			ctx := context.Background()
			if tc.name == "restricted" {
				ctx = adminaccess.WithPolicy(ctx, &adminaccess.Policy{Rules: []adminaccess.Rule{{AllGroups: true}}})
			}
			usage, err := query(ctx, id)
			require.Nil(t, usage)
			if tc.stale {
				// The local token provider rejects mismatched opaque tokens before any HTTP request.
				require.Equal(t, http.StatusBadGateway, infraerrors.Code(err))
				require.Equal(t, "OPENAI_QUOTA_TOKEN_UNAVAILABLE", infraerrors.Reason(err))
			} else {
				require.Equal(t, tc.status, infraerrors.Code(err))
				require.Equal(t, "OPENAI_QUOTA_UPSTREAM_ERROR", infraerrors.Reason(err))
			}
			require.Equal(t, domain.StatusActive, shadow.Status)
			require.True(t, shadow.Schedulable)

			if tc.wantError || tc.failWrite || tc.reauthorized {
				require.Equal(t, []int64{42}, repo.attempted)
			} else {
				require.Empty(t, repo.attempted)
			}
			owner = repo.accounts[owner.ID]
			if tc.wantError {
				require.Equal(t, "42", infraerrors.FromError(err).Metadata["account_error_id"])
				require.Equal(t, domain.StatusError, owner.Status)
				require.False(t, owner.Schedulable)
				require.Contains(t, owner.ErrorMessage, "401")
				require.NotContains(t, owner.ErrorMessage, "private-id")
				require.Equal(t, []*domain.Account{owner}, blocker.Accounts)
				require.NotContains(t, cache.tokens, key)
			} else {
				require.NotContains(t, infraerrors.FromError(err).Metadata, "account_error_id")
				require.Equal(t, domain.StatusActive, owner.Status)
				require.True(t, owner.Schedulable)
				require.Empty(t, blocker.Accounts)
				require.Contains(t, cache.tokens, key)
			}
		})
	}
}
