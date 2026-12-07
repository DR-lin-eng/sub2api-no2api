package scheduler

import (
	"context"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"time"
)

func ShouldAutoPauseOllamaAccountByQuota(ctx context.Context, account *domain.Account) bool {
	if account == nil || account.GetOllamaCloudAccountMode() != domain.AccountModeOllamaLegacy {
		return false
	}
	snapshot := gatewayprotocol.DecodeOllamaCloudUsageSnapshot(account.Extra)
	if snapshot == nil || snapshot.Status != domain.OllamaCloudUsageStatusOK || snapshot.Data == nil {
		return false
	}
	five, seven := resolveOpenAIQuotaAutoPauseThresholds(ctx, account)
	if five <= 0 {
		five = 1
	}
	if seven <= 0 {
		seven = 1
	}
	now := time.Now()
	for _, value := range []struct {
		window    *domain.OllamaCloudUsageWindow
		threshold float64
		disabled  string
	}{
		{snapshot.Data.FiveHour, five, "auto_pause_5h_disabled"}, {snapshot.Data.SevenDay, seven, "auto_pause_7d_disabled"},
	} {
		if value.window != nil && !resolveAccountExtraBool(account.Extra, value.disabled) && value.window.ResetAt != nil && value.window.ResetAt.After(now) && value.window.UsedPercent >= value.threshold*100 {
			return true
		}
	}
	return false
}
