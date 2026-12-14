package scheduler

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type fakeAlertSink struct {
	enabled bool
	ids     []int64
}

func (a *fakeAlertSink) BalanceAlertsEnabled() bool { return a.enabled }
func (a *fakeAlertSink) NotifyBalance(id int64)     { a.ids = append(a.ids, id) }

func TestBalanceAlertIsIndependentOfAutoDisable(t *testing.T) {
	sink := &fakeAlertSink{enabled: true}
	svc := &RateLimitService{balanceAlerts: sink}
	account := &domain.Account{ID: 7, Type: domain.AccountTypeAPIKey, Platform: domain.PlatformOpenAI, Schedulable: true}
	check := func(code int, body string) {
		require.False(t, svc.HandleUpstreamInsufficientBalance(t.Context(), account, code, []byte(body)))
	}
	check(429, `{"error":{"code":"rate_limit_exceeded"}}`)
	check(402, `{"error":{"code":"deactivated_workspace"}}`)
	check(403, `{"error":{"message":"insufficient permissions"}}`)
	check(200, "insufficient balance")
	require.Empty(t, sink.ids)
	check(403, `{"error":{"code":"insufficient_balance"}}`)
	check(402, "payment needed")
	check(403, "账号已欠费")
	account.Credentials = map[string]any{"pool_mode": true}
	account.Extra = map[string]any{domain.AutoDisableOnUpstreamInsufficientBalanceExtraKey: true}
	check(400, "余额不足")
	sink.enabled = false
	check(402, "payment needed")
	require.Equal(t, []int64{7, 7, 7, 7}, sink.ids)
	require.True(t, account.Schedulable)
}
