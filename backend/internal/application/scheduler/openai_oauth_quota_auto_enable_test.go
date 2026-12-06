//go:build unit

package scheduler

import (
	"context"
	"testing"
	"time"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func BoolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func TestAutoEnableOpenAIAccountsAfterQuotaResetHonorsSwitch(t *testing.T) {
	now := time.Now().UTC()
	repo := &testutil.OpenAIOAuthQuotaAutoEnableRepoStub{EnableBatchIDs: []int64{71, 72}}
	counter := &testutil.OpenAIFailureCounterStub{Count: 3}
	svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(openAIOAuthQuotaAutoEnableSettings(t, true, false))
	svc.SetOpenAIFailureCounterCache(counter)

	count, err := svc.AutoEnableOpenAIAccountsAfterQuotaReset(context.Background(), now)

	require.NoError(t, err)
	require.Equal(t, 2, count)
	require.Equal(t, 1, repo.BatchCalls)
	require.Equal(t, gatewayprotocol.OpenAIOAuthQuotaAutoEnableBatchSize, repo.LastBatchLimit)
	require.Equal(t, now, repo.LastBatchNow)
	require.Equal(t, 2, counter.ResetCalls)

	repo.BatchCalls = 0
	svc.SetSettingService(openAIOAuthQuotaAutoEnableSettings(t, false, false))
	svc.openAIFailurePolicyCache.Store((*cachedOpenAIFailurePolicySettings)(nil))
	count, err = svc.AutoEnableOpenAIAccountsAfterQuotaReset(context.Background(), now)
	require.NoError(t, err)
	require.Zero(t, count)
	require.Zero(t, repo.BatchCalls)
}

func openAIOAuthQuotaAutoEnableSettings(t *testing.T, afterReset, whenAvailable bool) *appsettings.SettingService {
	t.Helper()
	repo := testutil.NewSettingRepositoryStub()
	repo.Data[domain.SettingKeyRateLimit429CooldownSettings] = `{"enabled":true,"cooldown_seconds":5,"auto_disable_enabled":true,"auto_disable_threshold":3,"auto_enable_after_quota_reset_enabled":` +
		BoolText(afterReset) + `,"auto_enable_when_quota_available_enabled":` + BoolText(whenAvailable) + `}`
	return appsettings.NewSettingService(repo, &config.Config{})
}
