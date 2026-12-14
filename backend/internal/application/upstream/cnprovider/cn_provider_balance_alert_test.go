//go:build unit

package cnprovider

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type balanceAlertRecorder struct{ ids []int64 }

func (r *balanceAlertRecorder) BalanceAlertsEnabled() bool { return true }
func (r *balanceAlertRecorder) NotifyBalance(id int64)     { r.ids = append(r.ids, id) }

func TestBalanceAlertUsesCompleteWalletProbe(t *testing.T) {
	for _, tt := range []struct {
		provider, body string
		want           bool
	}{
		{domain.PlatformKimi, `{"code":0,"data":{"available_balance":0}}`, true},
		{domain.PlatformKimi, `{"code":0,"data":{}}`, false},
		{domain.PlatformKimi, `{"code":1,"data":{"available_balance":0}}`, false},
		{domain.PlatformDeepseek, `{"balance_infos":[{"total_balance":0},{"total_balance":"1"}]}`, false},
		{domain.PlatformDeepseek, `{"balance_infos":[{"total_balance":0},{"currency":"USD"}]}`, false},
		{domain.PlatformDeepseek, `{"balance_infos":[{"total_balance":"-0.50"},{"total_balance":0}]}`, true},
	} {
		alerts := &balanceAlertRecorder{}
		a := &domain.Account{ID: 42, Platform: tt.provider, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture", "account_mode": domain.AccountModePayG}}
		upstream := &modelRoutedBalanceUpstream{bodies: map[string]string{cnBalanceURL(a): tt.body}}
		svc := ProvideBalanceService(&cnProbeAccountRepo{}, nil, upstream, nil, alerts)
		_, err := svc.QueryBalanceForAccount(t.Context(), a)
		require.NoError(t, err)
		require.Equal(t, tt.want, len(alerts.ids) == 1, tt.body)
		require.Len(t, upstream.urls, 1)
	}
}
