package openai

import (
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

func openAIQuotaUsageMainResetAt(usage *gatewayprotocol.OpenAIQuotaUsage, now time.Time) *time.Time {
	if usage == nil {
		return nil
	}
	if len(usage.RateLimitsByLimitID) > 0 {
		bucket, ok := usage.RateLimitsByLimitID["codex"]
		if !ok {
			for _, candidate := range usage.RateLimitsByLimitID {
				if strings.EqualFold(strings.TrimSpace(candidate.LimitID), "codex") {
					bucket = candidate
					ok = true
					break
				}
			}
		}
		if ok {
			candidates := exhaustedOpenAIAppServerWindowResetTimes(&bucket)
			if len(candidates) == 0 && strings.TrimSpace(bucket.RateLimitReachedType) != "" {
				candidates = []*time.Time{
					openAIAppServerWindowResetAt(bucket.Primary),
					openAIAppServerWindowResetAt(bucket.Secondary),
					gatewayprotocol.OpenAIQuotaUnixTime(bucket.ResetsAt),
				}
			}
			return gatewayprotocol.LatestOpenAIQuotaResetAt(now, candidates...)
		}
		if usage.RateLimit == nil || !strings.EqualFold(strings.TrimSpace(usage.RateLimit.LimitID), "codex") {
			return nil
		}
	}
	candidates := exhaustedOpenAILegacyWindowResetTimes(usage)
	if len(candidates) == 0 && usage.RateLimit != nil && usage.RateLimit.LimitReached {
		candidates = []*time.Time{
			openAILegacyWindowResetAt(usage, legacyOpenAIQuotaPrimaryWindow(usage)),
			openAILegacyWindowResetAt(usage, legacyOpenAIQuotaSecondaryWindow(usage)),
		}
	}
	return gatewayprotocol.LatestOpenAIQuotaResetAt(now, candidates...)
}

func exhaustedOpenAIAppServerWindowResetTimes(bucket *gatewayprotocol.OpenAIAppServerRateLimitBucket) []*time.Time {
	if bucket == nil {
		return nil
	}
	candidates := make([]*time.Time, 0, 3)
	if bucket.Primary != nil && gatewayprotocol.IsOpenAIQuotaPercentExhausted(bucket.Primary.UsedPercent) {
		candidates = append(candidates, openAIAppServerWindowResetAt(bucket.Primary))
	}
	if bucket.Secondary != nil && gatewayprotocol.IsOpenAIQuotaPercentExhausted(bucket.Secondary.UsedPercent) {
		candidates = append(candidates, openAIAppServerWindowResetAt(bucket.Secondary))
	}
	if bucket.Primary == nil && bucket.Secondary == nil && gatewayprotocol.IsOpenAIQuotaPercentExhausted(bucket.UsedPercent) {
		candidates = append(candidates, gatewayprotocol.OpenAIQuotaUnixTime(bucket.ResetsAt))
	}
	return candidates
}

func exhaustedOpenAILegacyWindowResetTimes(usage *gatewayprotocol.OpenAIQuotaUsage) []*time.Time {
	if usage == nil || usage.RateLimit == nil {
		return nil
	}
	candidates := make([]*time.Time, 0, 2)
	if window := usage.RateLimit.PrimaryWindow; window != nil && gatewayprotocol.IsOpenAIQuotaPercentExhausted(window.UsedPercent) {
		candidates = append(candidates, openAILegacyWindowResetAt(usage, window))
	}
	if window := usage.RateLimit.SecondaryWindow; window != nil && gatewayprotocol.IsOpenAIQuotaPercentExhausted(window.UsedPercent) {
		candidates = append(candidates, openAILegacyWindowResetAt(usage, window))
	}
	return candidates
}

func legacyOpenAIQuotaPrimaryWindow(usage *gatewayprotocol.OpenAIQuotaUsage) *gatewayprotocol.OpenAIRateLimitWindow {
	if usage == nil || usage.RateLimit == nil {
		return nil
	}
	return usage.RateLimit.PrimaryWindow
}

func legacyOpenAIQuotaSecondaryWindow(usage *gatewayprotocol.OpenAIQuotaUsage) *gatewayprotocol.OpenAIRateLimitWindow {
	if usage == nil || usage.RateLimit == nil {
		return nil
	}
	return usage.RateLimit.SecondaryWindow
}

func openAIAppServerWindowResetAt(window *gatewayprotocol.OpenAIAppServerRateLimitWindow) *time.Time {
	if window == nil {
		return nil
	}
	return gatewayprotocol.OpenAIQuotaUnixTime(window.ResetsAt)
}

func openAILegacyWindowResetAt(usage *gatewayprotocol.OpenAIQuotaUsage, window *gatewayprotocol.OpenAIRateLimitWindow) *time.Time {
	if window == nil {
		return nil
	}
	if resetAt := gatewayprotocol.OpenAIQuotaUnixTime(window.ResetAt); resetAt != nil {
		return resetAt
	}
	if window.ResetAfterSeconds <= 0 {
		return nil
	}
	base := time.Now()
	if usage != nil && usage.FetchedAt > 0 {
		base = time.Unix(usage.FetchedAt, 0)
	}
	resetAt := base.Add(time.Duration(window.ResetAfterSeconds) * time.Second)
	return &resetAt
}
