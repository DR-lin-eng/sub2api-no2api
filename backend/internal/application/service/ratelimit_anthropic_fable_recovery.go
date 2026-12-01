package service

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

// anthropicFableWindowRecoveredUtilization is the explicit upstream 7d_oi
// utilization below which an exhausted-window limit is considered recovered.
// The margin below 1.0 avoids flapping on samples hovering at the threshold.
const anthropicFableWindowRecoveredUtilization = 0.95

// ModelRateLimitSnapshot is one model_rate_limits entry exactly as observed.
// Conditional clears compare every field, so a newer limit written by another
// request (new rate_limited_at or reset) is never removed by a stale signal.
type ModelRateLimitSnapshot struct {
	Scope            string
	Reason           string
	RateLimitedAt    string
	RateLimitResetAt string
}

// modelRateLimitConditionalClearer is implemented by the account repository.
// It is optional so older test doubles keep compiling; without it recovery is
// skipped and the limit expires at its stored reset time as before.
type modelRateLimitConditionalClearer interface {
	ClearModelRateLimitIfUnchanged(ctx context.Context, id int64, expected ModelRateLimitSnapshot) (bool, error)
}

func (a *Account) modelRateLimitSnapshot(scope string) (ModelRateLimitSnapshot, bool) {
	if a == nil || a.Extra == nil || scope == "" {
		return ModelRateLimitSnapshot{}, false
	}
	limits, ok := a.Extra[modelRateLimitsKey].(map[string]any)
	if !ok {
		return ModelRateLimitSnapshot{}, false
	}
	entry, ok := limits[scope].(map[string]any)
	if !ok {
		return ModelRateLimitSnapshot{}, false
	}
	snapshot := ModelRateLimitSnapshot{Scope: scope}
	snapshot.Reason, _ = entry["reason"].(string)
	snapshot.RateLimitedAt, _ = entry["rate_limited_at"].(string)
	snapshot.RateLimitResetAt, _ = entry["rate_limit_reset_at"].(string)
	if snapshot.Reason == "" || snapshot.RateLimitedAt == "" || snapshot.RateLimitResetAt == "" {
		return ModelRateLimitSnapshot{}, false
	}
	return snapshot, true
}

// clearAccountModelRateLimitSnapshot removes scope from this request's account
// copy (copy-on-write: the Extra maps may be shared with a scheduler snapshot).
func clearAccountModelRateLimitSnapshot(account *Account, scope string) {
	if account == nil || scope == "" {
		return
	}
	oldLimits, ok := account.Extra[modelRateLimitsKey].(map[string]any)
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
	extra[modelRateLimitsKey] = limits
	account.Extra = extra
}

// recoverAnthropicFableWindowLimit lifts the claude-fable-5 family limit early
// when upstream explicitly reports 7d_oi utilization back below the exhaustion
// line (for example after a quota reset card). Only limits written by window
// exhaustion are eligible; credits_required and other scopes are untouched.
// The repository clear is a compare-and-delete on the observed entry.
func recoverAnthropicFableWindowLimit(ctx context.Context, repo AccountRepository, account *Account, utilization float64) bool {
	if repo == nil || account == nil || account.ID <= 0 || account.Platform != PlatformAnthropic {
		return false
	}
	if utilization < 0 || utilization >= anthropicFableWindowRecoveredUtilization {
		return false
	}
	clearer, ok := repo.(modelRateLimitConditionalClearer)
	if !ok {
		return false
	}
	snapshot, ok := account.modelRateLimitSnapshot(anthropicFableRateLimitKey)
	if !ok || strings.TrimSpace(snapshot.Reason) != anthropicFableWindowReason {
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
	clearAccountModelRateLimitSnapshot(account, anthropicFableRateLimitKey)
	slog.Info("anthropic_fable_window_recovered", "account_id", account.ID, "scope", anthropicFableRateLimitKey, "utilization", utilization)
	return true
}
