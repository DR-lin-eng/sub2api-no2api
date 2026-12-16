//go:build unit

package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestParseZhipuQuotaResetTime(t *testing.T) {
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	reset := parseZhipuQuotaResetTime([]byte(`{"error":{"message":"您的限额将在 2026-12-17 08:30:00 重置。"}}`), now)
	require.NotNil(t, reset)
	require.True(t, reset.Equal(time.Date(2026, 12, 17, 0, 30, 0, 0, time.UTC)))
	require.Nil(t, parseZhipuQuotaResetTime([]byte(`{"error":{"message":"您的限额将在 2026-11-01 08:30:00 重置。"}}`), now))
	require.Nil(t, parseZhipuQuotaResetTime([]byte(`{"error":{"message":"您的限额将在 2027-02-01 08:30:00 重置。"}}`), now))
}

func TestCooldownZhipuCodingPlanToStatedReset(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{}
	service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	account := &domain.Account{ID: 24, Platform: domain.PlatformZhipu, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"account_mode": domain.AccountModeCoding,
		"base_url":     "https://open.bigmodel.cn/api/paas/v4",
	}}
	now := time.Now()
	reset := now.Add(3 * time.Hour).In(zhipuQuotaResetLocation).Format("2006-01-02 15:04:05")
	body := []byte(`{"error":{"message":"您的限额将在 ` + reset + ` 重置。"}}`)
	require.True(t, service.cooldownZhipuQuotaToStatedReset(context.Background(), account, body))
	require.Equal(t, 1, repo.RateLimitedCalls)
	require.True(t, repo.LastRateLimitedResetAt.After(now.Add(2*time.Hour)))
	require.False(t, service.cooldownZhipuQuotaToStatedReset(context.Background(), &domain.Account{Platform: domain.PlatformZhipu, Type: domain.AccountTypeAPIKey}, body))
}
