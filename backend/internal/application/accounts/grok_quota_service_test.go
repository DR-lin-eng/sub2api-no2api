//go:build unit

package accounts

import (
	"context"
	"net/http"
	"testing"
	"time"

	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/usagestats"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func healthyGrokQuotaOAuthAccount(id int64) *domain.Account {
	return &domain.Account{
		ID:          id,
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: map[string]any{
			"access_token":  "access-token",
			"refresh_token": "refresh-token",
			"expires_at":    time.Now().Add(2 * grokupstream.GrokTokenRefreshSkew).UTC().Format(time.RFC3339),
		},
	}
}

func TestAccountUsageServiceGrokRefreshUsesBillingOnly(t *testing.T) {
	t.Parallel()

	account := healthyGrokQuotaOAuthAccount(54)
	repo := &testutil.GrokQuotaAccountRepo{MockAccountRepoForPlatform: &testutil.MockAccountRepoForPlatform{
		AccountsByID: map[int64]*domain.Account{account.ID: account},
	}}
	upstream := &testutil.GrokHybridUpstream{}
	usageRepo := &testutil.GrokQuotaUsageLogRepo{Stats: &usagestats.AccountStats{Tokens: 750_000}}
	quotaService := grokupstream.NewGrokQuotaService(repo, nil, grokupstream.NewGrokTokenProvider(repo, nil), upstream, nil, usageRepo)
	usageService := &AccountUsageService{
		grokQuotaFetcher: nilcontract.Normalize[AccountGrokQuotaReader](grokupstream.NewGrokQuotaFetcher()),
		grokQuotaService: nilcontract.Normalize[AccountGrokBillingReader](quotaService),
		usageLogRepo:     usageRepo,
		cache:            NewUsageCache(),
	}

	usage, err := usageService.getGrokUsage(context.Background(), account, false)
	require.NoError(t, err)
	require.NotNil(t, usage.GrokBilling)
	require.Nil(t, usage.GrokBilling.UsagePercent)
	require.NotNil(t, usage.GrokLocalUsage24h)
	require.EqualValues(t, 750_000, usage.GrokLocalUsage24h.Tokens)
	require.Equal(t, 1, usageRepo.Calls)
	require.Len(t, usageRepo.StartTimes, 1)
	require.WithinDuration(t, time.Now().UTC().Add(-24*time.Hour), usageRepo.StartTimes[0], time.Second)

	requests, _ := upstream.Snapshot()
	require.Len(t, requests, 2)
	for _, req := range requests {
		require.Equal(t, http.MethodGet, req.Method)
		require.Equal(t, "/v1/billing", req.URL.Path)
	}
}
