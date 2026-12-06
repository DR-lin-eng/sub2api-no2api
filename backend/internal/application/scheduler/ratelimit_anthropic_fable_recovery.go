package scheduler

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// anthropicFableWindowRecoveredUtilization is the explicit upstream 7d_oi
// utilization below which an exhausted-window limit is considered recovered.
// The margin below 1.0 avoids flapping on samples hovering at the threshold.
const anthropicFableWindowRecoveredUtilization = 0.95

// modelRateLimitConditionalClearer is implemented by the account repository.
// It is optional so older test doubles keep compiling; without it recovery is
// skipped and the limit expires at its stored reset time as before.
type modelRateLimitConditionalClearer interface {
	ClearModelRateLimitIfUnchanged(ctx context.Context, id int64, expected domain.ModelRateLimitSnapshot) (bool, error)
}

// clearAccountModelRateLimitSnapshot removes scope from this request's account
// copy (copy-on-write: the Extra maps may be shared with a scheduler snapshot).
func clearAccountModelRateLimitSnapshot(account *domain.Account, scope string) {
	if account == nil || scope == "" {
		return
	}
	oldLimits, ok := account.Extra[domain.ModelRateLimitsKey].(map[string]any)
	if !ok {
		return
	}
	if _, exists := oldLimits[scope]; !exists {
		return
	}
	limits := make(map[string]any, len(oldLimits))
	for k, v := range oldLimits {
		if k != scope {
			limits[k] = v
		}
	}
	extra := make(map[string]any, len(account.Extra))
	for k, v := range account.Extra {
		extra[k] = v
	}
	extra[domain.ModelRateLimitsKey] = limits
	account.Extra = extra
}

// recoverAnthropicFableWindowLimit lifts the claude-fable-5 family limit early
// when upstream explicitly reports 7d_oi utilization back below the exhaustion
// line (for example after a quota reset card). Only limits written by window
// exhaustion are eligible; credits_required and other scopes are untouched.
// The repository clear is a compare-and-delete on the observed entry.
func RecoverAnthropicFableWindowLimit(ctx context.Context, repo ports.AccountRepository, account *domain.Account, utilization float64) bool {
	if repo == nil || account == nil || account.ID <= 0 || account.Platform != domain.PlatformAnthropic {
		return false
	}
	if utilization < 0 || utilization >= anthropicFableWindowRecoveredUtilization {
		return false
	}
	clearer, ok := repo.(modelRateLimitConditionalClearer)
	if !ok {
		return false
	}
	snapshot, ok := account.ModelRateLimitSnapshot(domain.AnthropicFableRateLimitKey)
	if !ok || strings.TrimSpace(snapshot.Reason) != domain.AnthropicFableWindowReason {
		return false
	}
	if resetAt, err := time.Parse(time.RFC3339, snapshot.RateLimitResetAt); err != nil || !time.Now().Before(resetAt) {
		return false
	}
	cleared, err := clearer.ClearModelRateLimitIfUnchanged(ctx, account.ID, snapshot)
	if err != nil {
		slog.Warn("anthropic_fable_window_recovery_clear_failed", "account_id", account.ID, "utilization", utilization, "error", err)
		return false
	}
	if !cleared {
		return false
	}
	clearAccountModelRateLimitSnapshot(account, domain.AnthropicFableRateLimitKey)
	slog.Info("anthropic_fable_window_recovered", "account_id", account.ID, "scope", domain.AnthropicFableRateLimitKey, "utilization", utilization)
	return true
}
