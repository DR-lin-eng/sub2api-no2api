package gateway

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// The cached keys refer to the account+model breaker only. No credentials,
// metadata maps, request contexts or upstream payloads enter this cache.
type availabilityCooldown struct {
	key   openAIAccountModelKey
	until time.Time
}

func persistedCooldown(ctx context.Context, a *domain.Account, model string, now time.Time) (until, rate time.Time) {
	if a.RateLimitResetAt != nil && a.RateLimitResetAt.After(now) && !a.BypassesLocalOpenAI429SchedulingBlocks() {
		rate = *a.RateLimitResetAt
		until = rate
	}
	for _, end := range []*time.Time{a.OverloadUntil, a.TempUnschedulableUntil} {
		if end != nil && end.After(now) && end.After(until) {
			until = *end
		}
	}
	if active, ok := a.ActiveModelRateLimitDiagnostic(ctx, model); ok {
		end := now.Add(active.Remaining)
		if end.After(until) {
			until = end
		}
		// Use the scheduler's structured reasons. Never parse an error message
		// containing a client-supplied model ID to infer a 429.
		switch active.Reason {
		case domain.OpenAIModelRateLimitReason, domain.OpenAIImageRateLimitReason, domain.BedrockThrottlingReason, domain.AnthropicFableWindowReason:
			if end.After(rate) {
				rate = end
			}
		}
	}
	return until, rate
}

func (d *ModelAvailabilityDiagnosis) addCooldown(until, rate time.Time) {
	if !d.HasModelSupport {
		d.HasModelSupport = true
		d.AllModelSupportingAccountsRateLimited = true
		if !until.IsZero() {
			d.RecoveryRetryAt = new(until)
		}
	} else if d.RecoveryRetryAt != nil {
		if until.IsZero() {
			d.RecoveryRetryAt = nil
		} else if until.Before(*d.RecoveryRetryAt) {
			*d.RecoveryRetryAt = until
		}
	}
	if rate.IsZero() {
		d.AllModelSupportingAccountsRateLimited = false
	} else if d.RateLimitResetAt == nil || rate.Before(*d.RateLimitResetAt) {
		d.RateLimitResetAt = new(rate)
	}
}

func (d ModelAvailabilityDiagnosis) resolveCooldown(now time.Time, state *openAIAccountModelTransientState) ModelAvailabilityDiagnosis {
	if d.RateLimitResetAt != nil && !d.RateLimitResetAt.After(now) {
		d.AllModelSupportingAccountsRateLimited = false
		d.RateLimitResetAt = nil
	}
	if d.RecoveryRetryAt != nil && !d.RecoveryRetryAt.After(now) {
		d.RecoveryRetryAt = nil
	}
	entries := d.cooldowns
	d.cooldowns = nil
	d.cooldownBytes = 0
	if state == nil || len(entries) == 0 || !state.nonempty.Load() {
		return d
	}
	// Avoid a lock and map lookup per account, and stop as soon as one peer
	// has no known cooldown. Success immediately removes a transient block.
	state.mu.Lock()
	defer state.mu.Unlock()
	var earliest time.Time
	for i, entry := range entries {
		// Limit contention with request scheduling even for unusually large pools.
		if i > 0 && i%128 == 0 {
			state.mu.Unlock()
			state.mu.Lock()
		}
		until := entry.until
		if block, ok := state.entries[entry.key]; ok && block.blockUntil.After(until) && now.Sub(block.lastFailure) <= openAIModelTransientStreakTTL {
			until = block.blockUntil
		}
		if !until.After(now) {
			d.RecoveryRetryAt = nil
			return d
		}
		if earliest.IsZero() || until.Before(earliest) {
			earliest = until
		}
	}
	d.RecoveryRetryAt = &earliest
	return d
}
