package gateway

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"time"
)

func modelAvailabilityRecoveryAt(ctx context.Context, accounts []domain.Account, model string, supports func(*domain.Account) bool) *time.Time {
	now := time.Now()
	var earliest time.Time
	found := false
	for i := range accounts {
		account := &accounts[i]
		if !supports(account) {
			continue
		}
		found = true
		var latest time.Time
		for _, until := range []*time.Time{account.RateLimitResetAt, account.OverloadUntil, account.TempUnschedulableUntil} {
			if until != nil && until.After(latest) {
				latest = *until
			}
		}
		if remaining := account.GetModelRateLimitRemainingTimeWithContext(ctx, model); remaining > 0 {
			if until := now.Add(remaining); until.After(latest) {
				latest = until
			}
		}
		// An uncooled supporting account may be full by RPM/quota/concurrency; its
		// unknown recovery must not inherit another account's unrelated reset.
		if !latest.After(now) {
			return nil
		}
		if earliest.IsZero() || latest.Before(earliest) {
			earliest = latest
		}
	}
	if !found || earliest.IsZero() {
		return nil
	}
	return &earliest
}
