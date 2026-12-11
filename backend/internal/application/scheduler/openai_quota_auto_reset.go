package scheduler

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"sync"
	"time"
)

type OpenAIAutoResetNotifier interface{ Notify(int64) }

var autoResetNotifier struct {
	sync.RWMutex
	notifier OpenAIAutoResetNotifier
}

func SetOpenAIAutoResetNotifier(notifier OpenAIAutoResetNotifier) {
	autoResetNotifier.Lock()
	autoResetNotifier.notifier = notifier
	autoResetNotifier.Unlock()
}
func ClearOpenAIAutoResetNotifier(notifier OpenAIAutoResetNotifier) {
	autoResetNotifier.Lock()
	if autoResetNotifier.notifier == notifier {
		autoResetNotifier.notifier = nil
	}
	autoResetNotifier.Unlock()
}
func NotifyOpenAIAutoReset(accountID int64) {
	autoResetNotifier.RLock()
	notifier := autoResetNotifier.notifier
	autoResetNotifier.RUnlock()
	if notifier != nil {
		notifier.Notify(accountID)
	}
}
func shouldAutoPauseOpenAIAutoReset(ctx context.Context, account *domain.Account, config domain.OpenAIAutoResetCreditConfig) (bool, OpenAIQuotaAutoPauseDecision) {
	now := time.Now()
	u5, h5 := ResolveOpenAIQuotaUtilization(account.Extra, "5h", now)
	u7, h7 := ResolveOpenAIQuotaUtilization(account.Extra, "7d", now)
	if !config.Disabled5h && h5 && u5 >= config.Threshold5h {
		NotifyOpenAIAutoReset(account.ID)
		return true, OpenAIQuotaAutoPauseDecision{Window: "5h", Threshold: config.Threshold5h, Utilization: u5, Reason: "quota_auto_reset_pending_5h"}
	}
	if !config.Disabled7d && h7 && u7 >= config.Threshold7d {
		NotifyOpenAIAutoReset(account.ID)
		return true, OpenAIQuotaAutoPauseDecision{Window: "7d", Threshold: config.Threshold7d, Utilization: u7, Reason: "quota_auto_reset_pending_7d"}
	}
	p5, p7 := ResolveOpenAIQuotaAutoPauseThresholds(ctx, account)
	reached5 := !ResolveAccountExtraBool(account.Extra, "auto_pause_5h_disabled") && p5 > 0 && h5 && u5 >= p5
	reached7 := !ResolveAccountExtraBool(account.Extra, "auto_pause_7d_disabled") && p7 > 0 && h7 && u7 >= p7
	if reached5 && config.Disabled5h {
		return true, OpenAIQuotaAutoPauseDecision{Window: "5h", Threshold: p5, Utilization: u5}
	}
	if reached7 && config.Disabled7d {
		return true, OpenAIQuotaAutoPauseDecision{Window: "7d", Threshold: p7, Utilization: u7}
	}
	if reached5 || reached7 {
		state := domain.OpenAIAutoResetStateFromExtra(account.Extra)
		if state != nil && state.Status == domain.OpenAIAutoResetStatusAvailable && state.AvailableCount > 0 && !domain.OpenAIAutoResetStateStale(state, now) {
			return false, OpenAIQuotaAutoPauseDecision{}
		}
		NotifyOpenAIAutoReset(account.ID)
		if reached5 {
			return true, OpenAIQuotaAutoPauseDecision{Window: "5h", Threshold: p5, Utilization: u5, Reason: "quota_auto_reset_credit_check_5h"}
		}
		return true, OpenAIQuotaAutoPauseDecision{Window: "7d", Threshold: p7, Utilization: u7, Reason: "quota_auto_reset_credit_check_7d"}
	}
	return false, OpenAIQuotaAutoPauseDecision{}
}
