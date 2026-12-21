package openai

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/stretchr/testify/require"
)

type unavailableRefreshCoordinator struct {
	OpenAIRefreshCoordinator
	err error
}

func (c unavailableRefreshCoordinator) RefreshIfNeeded(context.Context, *domain.Account, ports.OAuthRefreshExecutor, time.Duration) (*domain.OAuthRefreshResult, error) {
	return nil, c.err
}

func TestOpenAIUsagePreservesRefreshDenial(t *testing.T) {
	for _, status := range []int{401, 429, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			svc, repo := newUsageTestService(t, func(http.ResponseWriter, *http.Request) {
				t.Error("quota request must stop after denied refresh or expired bearer")
			})
			account := repo.accounts[41]
			account.Credentials["refresh_token"] = "fixture-rt"
			expiry := time.Now().Add(-time.Minute)
			if status == 401 {
				expiry = time.Now().Add(time.Minute)
			}
			account.Credentials["expires_at"] = expiry.UTC().Format(time.RFC3339)
			failure := gatewayprotocol.OpenAIAuthenticatedError(502, "OPENAI_OAUTH_TOKEN_REFRESH_FAILED", "refresh failed", status,
				http.Header{"Retry-After": {"32"}}, []byte(`{"error":{"code":"ip_not_authorized","message":"private-fixture"}}`))
			svc.tokenProvider.SetRefreshAPI(unavailableRefreshCoordinator{err: failure}, &OpenAITokenRefresher{})
			_, err := svc.QueryUsage(t.Context(), 41)
			require.Error(t, err)
			require.Equal(t, "OPENAI_QUOTA_TOKEN_UNAVAILABLE", infraerrors.Reason(err))
			require.Equal(t, fmt.Sprint(status), infraerrors.FromError(err).Metadata["upstream_status"])
			require.Equal(t, 32*time.Second, gatewayprotocol.OpenAIAuthRetryAfter(err))
			require.NotContains(t, err.Error(), "private-fixture")
		})
	}
}

func TestOpenAIUsageAuthenticatedErrors(t *testing.T) {
	for _, resource := range []string{"query", "reset", "daily", "threads", "balance_history"} {
		t.Run(resource, func(t *testing.T) {
			var calls atomic.Int32
			svc, repo := newUsageTestService(t, func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 && resource == "balance_history" {
					_, _ = fmt.Fprint(w, `{"points":[],"next_cursor":"next"}`)
					return
				}
				w.Header().Set("Retry-After", "125")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = fmt.Fprint(w, `{"error":{"code":"rate_limit_exceeded","message":"private diagnostics"}}`)
			})
			var err error
			switch resource {
			case "query":
				_, err = svc.QueryUsage(t.Context(), 41)
			case "reset":
				repo.accounts[41].Schedulable = true
				repo.accounts[41].Extra = map[string]any{domain.OpenAIAutoResetCreditEnabledExtraKey: true}
				_, err = svc.ResetCreditTargeted(t.Context(), 41, "fixture-credit", "fixture-redeem")
			default:
				_, err = svc.QueryUsageDetails(t.Context(), 41, OpenAIUsageDetailsRequest{
					Kind: resource, StartDate: "2026-12-01", EndDate: "2026-12-02", ThreadIDs: []string{"thread"}, WindowMinutes: 300,
				})
			}
			require.Error(t, err)
			require.Equal(t, "429", infraerrors.FromError(err).Metadata["upstream_status"])
			require.Equal(t, 125*time.Second, gatewayprotocol.OpenAIAuthRetryAfter(err))
			require.NotContains(t, err.Error(), "private diagnostics")
			if resource == "balance_history" {
				require.EqualValues(t, 2, calls.Load())
			} else {
				require.EqualValues(t, 1, calls.Load())
			}
		})
	}
}

func TestOpenAIUsageThreadsRetryAfterPreventsSplit(t *testing.T) {
	var calls atomic.Int32
	svc, _ := newUsageTestService(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "145")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = fmt.Fprint(w, `{"detail":"Thread usage is incomplete."}`)
	})
	query := OpenAIUsageDetailsRequest{Kind: "threads", ThreadIDs: []string{"a", "b", "c"}}
	for range 2 {
		response, err := svc.QueryUsageDetails(t.Context(), 41, query)
		require.NoError(t, err)
		require.True(t, response.Unavailable)
		require.Equal(t, 503, response.UpstreamStatus)
		require.Equal(t, 145, response.RefreshAfterSeconds)
	}
	require.EqualValues(t, 1, calls.Load())
}

type reauthorizingQuotaRepo struct {
	*usageTestRepository
	switched atomic.Bool
}

func (r *reauthorizingQuotaRepo) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	original, err := r.usageTestRepository.GetByID(ctx, id)
	if err != nil || !r.switched.Load() {
		return original, err
	}
	changed := domain.SnapshotOAuthRefreshAccount(original)
	changed.Credentials["chatgpt_user_id"] = "fixture-other-user"
	return changed, nil
}

func TestOpenAIUsageReauthorizationBeforePublish(t *testing.T) {
	for _, kind := range []string{"monthly", "balance_history"} {
		t.Run(kind, func(t *testing.T) {
			var calls atomic.Int32
			changing := &reauthorizingQuotaRepo{}
			svc, repo := newUsageTestService(t, func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				changing.switched.Store(true)
				_, _ = fmt.Fprint(w, `{"points":[{"value":"old-account"}],"next_cursor":"next"}`)
			})
			changing.usageTestRepository = repo
			svc.accountRepo = changing
			result, err := svc.QueryUsageDetails(t.Context(), 41, OpenAIUsageDetailsRequest{Kind: kind, WindowMinutes: 300})
			require.Nil(t, result)
			require.Equal(t, "OPENAI_USAGE_ACCOUNT_CHANGED", infraerrors.Reason(err))
			require.EqualValues(t, 1, calls.Load())
			require.Empty(t, svc.usageDetailsCache)
		})
	}
}
