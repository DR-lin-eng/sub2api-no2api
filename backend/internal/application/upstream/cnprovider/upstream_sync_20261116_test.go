//go:build unit

package cnprovider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type syncQuotaRepo struct {
	ports.AccountRepository
	updates int
}

func (r *syncQuotaRepo) UpdateExtra(context.Context, int64, map[string]any) error {
	r.updates++
	return nil
}

func TestSyncKimiMonthlyAndMalformedSnapshot(t *testing.T) {
	tiers := parseKimiUsageTiers([]byte(`{"usages":{"limit_5h":{"used_ratio":0.2},"limit_month_total":{"used_ratio":0.8,"reset_time":"2026-12-10T00:00:00Z"},"limit_month_code":{"used_ratio":1,"reset_time":"2026-12-01T00:00:00Z"}}}`))
	require.Len(t, tiers, 2)
	require.Equal(t, "monthly", tiers[1].Window)
	require.Equal(t, 100.0, tiers[1].UsedPercent)
	require.Equal(t, "2026-12-10T00:00:00Z", tiers[1].ResetAt)
	updates := CnQuotaExtraUpdates(domain.PlatformKimi, tiers, time.Now())
	clearAbsentCNQuotaWindows(domain.PlatformKimi, tiers, updates)
	require.Contains(t, updates, "kimi_weekly_used_percent")
	require.Nil(t, updates["kimi_weekly_used_percent"])
	for _, raw := range []string{`{}`, `{"limits":[{"detail":{}}]}`, `{"usages":{"limit_month_total":{"used_ratio":"NaN"}}}`, `{"usages":{"limit_5h":{"used_ratio":65}}}`} {
		require.Empty(t, parseKimiUsageTiers([]byte(raw)))
		repo := &syncQuotaRepo{}
		upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw))}}
		svc := &CNProviderQuotaService{accountRepo: repo, httpUpstream: upstream, cfg: &config.Config{}}
		result, err := svc.queryUsageForAccount(context.Background(), &domain.Account{ID: 1, Platform: domain.PlatformKimi, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture", "account_mode": domain.AccountModeCoding}})
		require.NoError(t, err)
		require.False(t, result.Success)
		require.Zero(t, repo.updates, "unrecognized schema must preserve the old exhausted snapshot")
	}
}
