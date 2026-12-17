//go:build unit

package scheduler

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type codingPlanCooldownRepo struct {
	testutil.RateLimitAccountRepoStub
	failFirst bool
	attempts  []time.Time
}

func (r *codingPlanCooldownRepo) SetRateLimited(ctx context.Context, id int64, reset time.Time) error {
	r.attempts = append(r.attempts, reset)
	if r.failFirst && len(r.attempts) == 1 {
		return errors.New("failed first write")
	}
	return r.RateLimitAccountRepoStub.SetRateLimited(ctx, id, reset)
}

func TestCodingPlan429CooldownFromUpstreamError(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	short := now.Add(DefaultRateLimit429CooldownSeconds * time.Second)
	fiveHour, weekly := now.Add(2*time.Hour), now.Add(4*24*time.Hour)
	stated := now.Add(30 * time.Hour)
	message := "您的限额将在 " + stated.In(zhipuQuotaResetLocation).Format("2006-01-02 15:04:05") + " 重置。"
	overload := `{"error":{"message":"The engine is currently overloaded","type":"engine_overloaded_error"}}`
	for _, tc := range []struct {
		name, provider, body string
		percent              float64
		expected             time.Time
		failFirst, payg      bool
	}{
		{"Kimi burst", domain.PlatformKimi, overload, 20, short, false, false},
		{"Kimi guard", domain.PlatformKimi, overload, 90, fiveHour, false, false},
		{"Kimi exhausted", domain.PlatformKimi, overload, 100, fiveHour, false, false},
		{"Kimi ignores Zhipu time", domain.PlatformKimi, message, 100, fiveHour, false, false},
		{"Kimi usage missing", domain.PlatformKimi, overload, -1, fiveHour, false, false},
		{"Zhipu stated", domain.PlatformZhipu, message, 100, stated, false, false},
		{"Zhipu invalid", domain.PlatformZhipu, `{"error":{"code":"1310","message":"您的限额将在 2026-13-45 99:00:00 重置"}}`, 100, fiveHour, false, false},
		{"Zhipu failed write", domain.PlatformZhipu, message, 100, fiveHour, true, false},
		{"Zhipu payg ignores snapshot", domain.PlatformZhipu, message, 100, short, false, true},
		{"Zhipu burst", domain.PlatformZhipu, "该模型当前访问量过大", 20, short, false, false},
		{"Zhipu 1305", domain.PlatformZhipu, `{"error":{"code":"1305","message":"当前API请求过多，请稍后重试。"}}`, 35, short, false, false},
		{"Zhipu quota wins", domain.PlatformZhipu, "已达到速率限制，但本月额度已用尽", 20, fiveHour, false, false},
		{"expired window", domain.PlatformKimi, overload, 100, weekly, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mode := domain.AccountModeCoding
			if tc.payg {
				mode = domain.AccountModePayG
			}
			key := func(s string) string { return protocol.CnExtraKey(tc.provider, s) }
			account := &domain.Account{ID: 702, Platform: tc.provider, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"account_mode": mode}, Extra: map[string]any{
				key(protocol.CnExtraSuffix5hReset):     fiveHour.UTC().Format(time.RFC3339),
				key(protocol.CnExtraSuffixWeeklyReset): weekly.UTC().Format(time.RFC3339),
			}}
			if tc.percent >= 0 {
				account.Extra[key(protocol.CnExtraSuffix5hUsed)] = tc.percent
			}
			if tc.name == "expired window" {
				account.Extra[key(protocol.CnExtraSuffix5hReset)] = now.Add(-time.Hour).Format(time.RFC3339)
			}
			repo := &codingPlanCooldownRepo{failFirst: tc.failFirst}
			service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			service.HandleUpstreamError(context.Background(), account, http.StatusTooManyRequests, nil, []byte(tc.body))
			require.Zero(t, repo.SetErrorCalls)
			require.Equal(t, 1, repo.RateLimitedCalls)
			if tc.failFirst {
				require.Len(t, repo.attempts, 2)
				require.True(t, stated.Equal(repo.attempts[0]))
			}
			require.WithinDuration(t, tc.expected, repo.LastRateLimitedResetAt, 3*time.Second)
		})
	}
}
