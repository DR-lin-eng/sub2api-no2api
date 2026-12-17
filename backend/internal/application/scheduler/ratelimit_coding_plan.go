package scheduler

import (
	"context"
	"log/slog"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/tidwall/gjson"
)

func isCodingPlanQuotaExhausted403(account *domain.Account, body []byte, message string) bool {
	if account == nil {
		return false
	}
	switch account.GetCodingPlanProvider() {
	case domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformMiniMax:
	default:
		return false
	}
	message = strings.ToLower(message)
	return strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, "error.type").String()), "access_terminated_error") ||
		strings.Contains(message, "usage limit") || strings.Contains(message, "quota will reset")
}

// A 429 without a usable provider reset time can precede a usage refresh.
// Retry at the earliest future window. The separate 403 policy below requires
// proven exhaustion and must not shorten an exhausted longer window.
func (s *RateLimitService) cooldownCodingPlan429ToSnapshot(ctx context.Context, account *domain.Account, provider string) bool {
	switch provider {
	case domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformMiniMax:
	default:
		return false
	}
	now := time.Now()
	var earliest time.Time
	for _, suffix := range [...]string{gatewayprotocol.CnExtraSuffix5hReset, gatewayprotocol.CnExtraSuffixWeeklyReset, gatewayprotocol.CnExtraSuffixMonthlyReset} {
		if suffix == gatewayprotocol.CnExtraSuffixMonthlyReset && provider == domain.PlatformKimi {
			continue
		}
		raw, _ := account.Extra[gatewayprotocol.CnExtraKey(provider, suffix)].(string)
		reset, err := time.Parse(time.RFC3339, raw)
		if err == nil && reset.After(now) && (earliest.IsZero() || reset.Before(earliest)) {
			earliest = reset
		}
	}
	if earliest.IsZero() {
		return false
	}
	if err := s.accountRepo.SetRateLimited(ctx, account.ID, earliest); err != nil {
		slog.Warn("coding_plan_429_cooldown_failed", "account_id", account.ID, "error", err)
		return false
	}
	s.notifyAccountSchedulingBlocked(account, earliest, "429")
	return true
}

// Reuse the already loaded quota snapshot. Only an exhausted future window
// proves a reset boundary; other windows must not shorten that cooldown.
func (s *RateLimitService) cooldownCodingPlanQuotaSnapshot(ctx context.Context, account *domain.Account) bool {
	provider := account.GetCodingPlanProvider()
	now := time.Now()
	var resetAt time.Time
	for _, window := range [...]struct{ used, reset string }{
		{gatewayprotocol.CnExtraSuffix5hUsed, gatewayprotocol.CnExtraSuffix5hReset},
		{gatewayprotocol.CnExtraSuffixWeeklyUsed, gatewayprotocol.CnExtraSuffixWeeklyReset},
		{gatewayprotocol.CnExtraSuffixMonthlyUsed, gatewayprotocol.CnExtraSuffixMonthlyReset},
	} {
		if domain.ParseExtraFloat64(account.Extra[gatewayprotocol.CnExtraKey(provider, window.used)]) < 100 {
			continue
		}
		raw, _ := account.Extra[gatewayprotocol.CnExtraKey(provider, window.reset)].(string)
		boundary, err := time.Parse(time.RFC3339, raw)
		if err == nil && boundary.After(now) && (resetAt.IsZero() || boundary.After(resetAt)) {
			resetAt = boundary
		}
	}
	if resetAt.IsZero() {
		return false
	}
	if err := s.accountRepo.SetRateLimited(ctx, account.ID, resetAt); err != nil {
		slog.Warn("coding_plan_quota_cooldown_failed", "account_id", account.ID, "error", err)
		return false
	}
	s.notifyAccountSchedulingBlocked(account, resetAt, "cn_quota_exhausted")
	return true
}
