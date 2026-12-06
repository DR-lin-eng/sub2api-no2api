package protocol

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type OpenAIQuotaStatusChecker interface {
	QueryQuotaStatus(ctx context.Context, accountID int64) (limited bool, resetAt *time.Time, err error)
}

func IsOpenAIQuotaUsageLimitReached(usage *OpenAIQuotaUsage) bool {
	if usage == nil {
		return false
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
			return isOpenAIQuotaBucketLimitReached(&bucket)
		}
		if usage.RateLimit != nil && strings.EqualFold(strings.TrimSpace(usage.RateLimit.LimitID), "codex") {
			return isOpenAIRateLimitReached(usage.RateLimit)
		}
		return false
	}
	return isOpenAIRateLimitReached(usage.RateLimit)
}

func IsOpenAIQuotaUsageKnownAvailable(usage *OpenAIQuotaUsage) bool {
	if usage == nil || IsOpenAIQuotaUsageLimitReached(usage) {
		return false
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
			return bucket.Primary != nil || bucket.Secondary != nil ||
				bucket.WindowDurationMins > 0 || bucket.ResetsAt > 0 || bucket.UsedPercent > 0
		}
		if usage.RateLimit == nil || !strings.EqualFold(strings.TrimSpace(usage.RateLimit.LimitID), "codex") {
			return false
		}
	}
	return usage.RateLimit != nil && (usage.RateLimit.Allowed ||
		usage.RateLimit.PrimaryWindow != nil || usage.RateLimit.SecondaryWindow != nil)
}

func OpenAIQuotaUnixTime(unix int64) *time.Time {
	if unix <= 0 {
		return nil
	}
	resetAt := time.Unix(unix, 0)
	return &resetAt
}

func LatestOpenAIQuotaResetAt(now time.Time, candidates ...*time.Time) *time.Time {
	var latest *time.Time
	for _, candidate := range candidates {
		if candidate == nil || !candidate.After(now) {
			continue
		}
		if latest == nil || candidate.After(*latest) {
			copy := *candidate
			latest = &copy
		}
	}
	return latest
}

func OpenAIFailureCircuitResetAt(account *domain.Account, statusCode int, headers http.Header, responseBody []byte, now time.Time) *time.Time {
	candidates := make([]*time.Time, 0, 6)
	if statusCode == http.StatusTooManyRequests {
		if resetAt := CalculateOpenAI429ResetTime(headers); resetAt != nil {
			candidates = append(candidates, resetAt)
		}
	}
	if resetUnix := ParseOpenAIRateLimitResetTime(responseBody); resetUnix != nil {
		candidates = append(candidates, OpenAIQuotaUnixTime(*resetUnix))
	}
	if account == nil {
		return LatestOpenAIQuotaResetAt(now, candidates...)
	}
	if account.RateLimitResetAt != nil {
		candidates = append(candidates, account.RateLimitResetAt)
	}
	for _, window := range []string{"5h", "7d", "primary", "secondary"} {
		used, ok := ResolveAccountExtraNumber(account.Extra, "codex_"+window+"_used_percent")
		if !ok || !IsOpenAIQuotaPercentExhausted(used) {
			continue
		}
		value, ok := account.Extra["codex_"+window+"_reset_at"]
		if !ok {
			continue
		}
		if resetAt, err := ParseTime(strings.TrimSpace(valueString(value))); err == nil {
			candidates = append(candidates, &resetAt)
		}
	}
	return LatestOpenAIQuotaResetAt(now, candidates...)
}

func valueString(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func isOpenAIQuotaBucketLimitReached(bucket *OpenAIAppServerRateLimitBucket) bool {
	if bucket == nil {
		return false
	}
	if strings.TrimSpace(bucket.RateLimitReachedType) != "" {
		return true
	}
	if bucket.Primary != nil && IsOpenAIQuotaPercentExhausted(bucket.Primary.UsedPercent) {
		return true
	}
	if bucket.Secondary != nil && IsOpenAIQuotaPercentExhausted(bucket.Secondary.UsedPercent) {
		return true
	}
	return IsOpenAIQuotaPercentExhausted(bucket.UsedPercent)
}

func isOpenAIRateLimitReached(rateLimit *OpenAIRateLimit) bool {
	if rateLimit == nil {
		return false
	}
	if rateLimit.LimitReached {
		return true
	}
	if rateLimit.PrimaryWindow != nil && IsOpenAIQuotaPercentExhausted(rateLimit.PrimaryWindow.UsedPercent) {
		return true
	}
	return rateLimit.SecondaryWindow != nil && IsOpenAIQuotaPercentExhausted(rateLimit.SecondaryWindow.UsedPercent)
}

func IsOpenAIQuotaPercentExhausted(percent float64) bool {
	return !math.IsNaN(percent) && !math.IsInf(percent, 0) && percent >= 100
}
