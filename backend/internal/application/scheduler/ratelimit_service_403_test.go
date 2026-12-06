//go:build unit

package scheduler

import (
	"context"
	"net/http"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestRateLimitService_HandleUpstreamError_OpenAI403FirstHitTempUnschedulable(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{}
	counter := &openAI403CounterCacheStub{counts: []int64{1}}
	blocker := &testutil.RuntimeBlockRecorder{}
	service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	service.SetOpenAI403CounterCache(counter)
	service.SetAccountRuntimeBlocker(blocker)
	account := &domain.Account{
		ID:       301,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
	}

	shouldDisable := service.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusForbidden,
		http.Header{},
		[]byte(`{"error":{"message":"temporary edge rejection"}}`),
	)

	require.True(t, shouldDisable)
	require.Equal(t, 0, repo.SetErrorCalls)
	require.Equal(t, 1, repo.TempCalls)
	require.Contains(t, repo.LastTempReason, "temporary edge rejection")
	require.Contains(t, repo.LastTempReason, "(1/3)")
	require.Len(t, blocker.Accounts, 1)
	require.Equal(t, account.ID, blocker.Accounts[0].ID)
	require.Equal(t, "openai_403_temp", blocker.Reasons[0])
	require.True(t, blocker.Until[0].After(time.Now()))
}

func TestRateLimitService_HandleUpstreamError_OpenAI403ThresholdStaysTemporaryForOAuth(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{}
	counter := &openAI403CounterCacheStub{counts: []int64{3}}
	service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	service.SetOpenAI403CounterCache(counter)
	account := &domain.Account{
		ID:       302,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
	}

	shouldDisable := service.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusForbidden,
		http.Header{},
		[]byte(`{"error":{"message":"workspace forbidden by policy"}}`),
	)

	require.True(t, shouldDisable)
	require.Equal(t, 0, repo.SetErrorCalls)
	require.Equal(t, 1, repo.TempCalls)
	require.Equal(t, account.ID, repo.LastTempID)
	require.Contains(t, repo.LastTempReason, "workspace forbidden by policy")
	require.Contains(t, repo.LastTempReason, "threshold reached")
	require.Contains(t, repo.LastTempReason, "consecutive_403=3/3")
}

func TestRateLimitService_HandleUpstreamError_OpenAIHTML403DoesNotPenalizeAccount(t *testing.T) {
	for _, accountType := range []string{domain.AccountTypeOAuth, domain.AccountTypeAPIKey} {
		t.Run(accountType, func(t *testing.T) {
			repo := &testutil.RateLimitAccountRepoStub{}
			counter := &openAI403CounterCacheStub{counts: []int64{3}}
			blocker := &testutil.RuntimeBlockRecorder{}
			service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			service.SetOpenAI403CounterCache(counter)
			service.SetAccountRuntimeBlocker(blocker)
			account := &domain.Account{ID: 303, Platform: domain.PlatformOpenAI, Type: accountType}

			for _, body := range [][]byte{
				[]byte(`<html>Access denied</html>`),
				[]byte("\n\t<!DOCTYPE HTML><html><body>Forbidden</body></html>"),
			} {
				shouldDisable := service.HandleUpstreamError(
					context.Background(), account, http.StatusForbidden, http.Header{}, body,
				)

				require.False(t, shouldDisable)
			}
			require.Equal(t, 0, repo.SetErrorCalls)
			require.Equal(t, 0, repo.TempCalls)
			require.Equal(t, 0, counter.increments)
			require.Empty(t, blocker.Accounts)
		})
	}
}

func TestIsHTMLResponse(t *testing.T) {
	for _, tc := range []struct {
		body string
		want bool
	}{
		{body: "<!doctype html><html></html>", want: true},
		{body: "\n  <!DOCTYPE HTML>", want: true},
		{body: "<HTML lang=\"en\">", want: true},
		{body: `{"error":{"message":"forbidden"}}`, want: false},
		{body: "Forbidden", want: false},
		{body: `<?xml version="1.0"?><error/>`, want: false},
	} {
		require.Equal(t, tc.want, gatewayprotocol.IsHTMLResponse([]byte(tc.body)), tc.body)
	}
}

func BenchmarkIsHTMLResponseLargeBody(b *testing.B) {
	body := append([]byte("  <!DOCTYPE HTML>"), make([]byte, 1<<20)...)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = gatewayprotocol.IsHTMLResponse(body)
	}
}

func TestRateLimitService_HandleUpstreamError_OpenAI403NonOAuthStillDisables(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{}
	service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	account := &domain.Account{
		ID:       304,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
	}

	shouldDisable := service.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusForbidden,
		http.Header{},
		[]byte(`{"error":{"message":"api key forbidden"}}`),
	)

	require.True(t, shouldDisable)
	require.Equal(t, 1, repo.SetErrorCalls)
	require.Equal(t, 0, repo.TempCalls)
	require.Contains(t, repo.LastErrorMsg, "api key forbidden")
}
