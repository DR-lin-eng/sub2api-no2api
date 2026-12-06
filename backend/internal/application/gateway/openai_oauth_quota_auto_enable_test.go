//go:build unit

package gateway

import (
	"context"
	"strconv"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func openAIOAuthQuotaAutoEnableSettings(t *testing.T, afterReset, whenAvailable bool) *appsettings.SettingService {
	t.Helper()
	repo := testutil.NewSettingRepositoryStub()
	repo.Data[domain.SettingKeyRateLimit429CooldownSettings] = `{"enabled":true,"cooldown_seconds":5,"auto_disable_enabled":true,"auto_disable_threshold":3,"auto_enable_after_quota_reset_enabled":` +
		strconv.FormatBool(afterReset) + `,"auto_enable_when_quota_available_enabled":` + strconv.FormatBool(whenAvailable) + `}`
	return appsettings.NewSettingService(repo, &config.Config{})
}

func autoDisabledOpenAIOAuthAccount() *domain.Account {
	return &domain.Account{
		ID:          71,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: false,
		Extra: map[string]any{
			domain.AccountSchedulingDisabledReasonExtraKey:  "failure threshold reached",
			gatewayprotocol.AccountAutoEnableSourceExtraKey: gatewayprotocol.AccountAutoEnableSourceOpenAIOAuthFailure,
			gatewayprotocol.AccountAutoEnableAtExtraKey:     time.Now().Add(-time.Minute).Format(time.RFC3339),
		},
	}
}

func availableOpenAIQuotaUsage() *gatewayprotocol.OpenAIQuotaUsage {
	return &gatewayprotocol.OpenAIQuotaUsage{RateLimitsByLimitID: map[string]gatewayprotocol.OpenAIAppServerRateLimitBucket{
		"codex": {
			LimitID: "codex",
			Primary: &gatewayprotocol.OpenAIAppServerRateLimitWindow{UsedPercent: 42, WindowDurationMins: 10080},
		},
	}}
}

func TestMaybeAutoEnableOpenAIAccountAfterQuotaQuery(t *testing.T) {
	t.Run("known available quota restores only marked OAuth account", func(t *testing.T) {
		account := autoDisabledOpenAIOAuthAccount()
		repo := &testutil.OpenAIOAuthQuotaAutoEnableRepoStub{Account: account, EnableSingle: true}
		counter := &testutil.OpenAIFailureCounterStub{Count: 3}
		svc := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		svc.SetSettingService(openAIOAuthQuotaAutoEnableSettings(t, false, true))
		svc.SetOpenAIFailureCounterCache(counter)

		updated, enabled, err := svc.MaybeAutoEnableOpenAIAccountAfterQuotaQuery(context.Background(), account.ID, availableOpenAIQuotaUsage())

		require.NoError(t, err)
		require.True(t, enabled)
		require.True(t, updated.Schedulable)
		require.Equal(t, 1, repo.SingleCalls)
		require.Equal(t, 1, counter.ResetCalls)
		require.Empty(t, updated.Extra[gatewayprotocol.AccountAutoEnableSourceExtraKey])
	})

	for _, tc := range []struct {
		name    string
		account *domain.Account
		usage   *gatewayprotocol.OpenAIQuotaUsage
	}{
		{name: "manual pause stays paused", account: func() *domain.Account {
			account := autoDisabledOpenAIOAuthAccount()
			delete(account.Extra, gatewayprotocol.AccountAutoEnableSourceExtraKey)
			return account
		}(), usage: availableOpenAIQuotaUsage()},
		{name: "API key stays paused", account: func() *domain.Account {
			account := autoDisabledOpenAIOAuthAccount()
			account.Type = domain.AccountTypeAPIKey
			return account
		}(), usage: availableOpenAIQuotaUsage()},
		{name: "unknown quota stays paused", account: autoDisabledOpenAIOAuthAccount(), usage: &gatewayprotocol.OpenAIQuotaUsage{}},
		{name: "exhausted quota stays paused", account: autoDisabledOpenAIOAuthAccount(), usage: &gatewayprotocol.OpenAIQuotaUsage{
			RateLimit: &gatewayprotocol.OpenAIRateLimit{LimitReached: true},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &testutil.OpenAIOAuthQuotaAutoEnableRepoStub{Account: tc.account, EnableSingle: true}
			svc := appscheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			svc.SetSettingService(openAIOAuthQuotaAutoEnableSettings(t, false, true))

			_, enabled, err := svc.MaybeAutoEnableOpenAIAccountAfterQuotaQuery(context.Background(), tc.account.ID, tc.usage)

			require.NoError(t, err)
			require.False(t, enabled)
			require.Zero(t, repo.SingleCalls)
		})
	}
}
