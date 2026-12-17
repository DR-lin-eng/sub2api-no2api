package scheduler

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const cnFrequencyLimitQuotaGuardPercent = 90

var cnFrequencyLimitMarkers = []string{
	"速率限制",
	"请求频率",
	"访问频率",
	"请求过于频繁",
	"请求太频繁",
	"请求过多",
	"too many requests",
	"rate limit exceeded",
	"rate_limit_exceeded",
	"ratelimit exceeded",
	"访问量过大",
	"overloaded",
}

var cnQuotaExhaustionMarkers = []string{
	"额度",
	"已用尽",
	"用完",
	"quota",
	"usage limit",
	"insufficient",
	"balance",
}

func cnProviderResponseIndicatesFrequencyLimit(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	message := strings.ToLower(string(body))
	matched := false
	for _, marker := range cnFrequencyLimitMarkers {
		if strings.Contains(message, marker) {
			matched = true
			break
		}
	}
	if !matched {
		return false
	}
	for _, marker := range cnQuotaExhaustionMarkers {
		if strings.Contains(message, marker) {
			return false
		}
	}
	return true
}

// Missing snapshots conservatively retain the ordinary quota cooldown.
func cnProviderQuotaSnapshotNearExhausted(account *domain.Account, percent float64) bool {
	if account == nil || len(account.Extra) == 0 {
		return true
	}
	provider := account.GetCodingPlanProvider()
	if provider == "" {
		return true
	}
	suffixes := []string{protocol.CnExtraSuffix5hUsed, protocol.CnExtraSuffixWeeklyUsed}
	if provider == domain.PlatformZhipu || provider == domain.PlatformMiniMax {
		suffixes = append(suffixes, protocol.CnExtraSuffixMonthlyUsed)
	}
	seen := false
	for _, suffix := range suffixes {
		raw, ok := account.Extra[protocol.CnExtraKey(provider, suffix)]
		if !ok {
			continue
		}
		seen = true
		if domain.ParseExtraFloat64(raw) >= percent {
			return true
		}
	}
	return !seen
}
