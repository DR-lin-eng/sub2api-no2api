package domain

// ModelRateLimitSnapshot is one model_rate_limits entry exactly as observed.
// Conditional clears compare every field, so a newer limit written by another
// request (new rate_limited_at or reset) is never removed by a stale signal.
type ModelRateLimitSnapshot struct {
	Scope            string
	Reason           string
	RateLimitedAt    string
	RateLimitResetAt string
}

func (a *Account) ModelRateLimitSnapshot(scope string) (ModelRateLimitSnapshot, bool) {
	if a == nil || a.Extra == nil || scope == "" {
		return ModelRateLimitSnapshot{}, false
	}
	limits, ok := a.Extra[ModelRateLimitsKey].(map[string]any)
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
