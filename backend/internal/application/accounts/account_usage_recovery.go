package accounts

import (
	"context"
	"log/slog"
	"math"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

type apiUsageFetchResult struct {
	response *ClaudeUsageResponse
	fresh    bool
}

type anthropicOAuthAccountRateLimitRecoveryRepository interface {
	ClearAnthropicOAuthRateLimitIfObserved(context.Context, int64, time.Time, time.Time) (bool, error)
}

func recoverAnthropicOAuthAccountRateLimit(ctx context.Context, repo ports.AccountRepository, account *domain.Account, response *ClaudeUsageResponse) bool {
	if repo == nil || account == nil || response == nil || account.Platform != domain.PlatformAnthropic || account.Type != domain.AccountTypeOAuth ||
		account.RateLimitedAt == nil || account.RateLimitResetAt == nil || !response.fiveHourPresent || !response.sevenDayPresent ||
		!response.fiveHourUtilizationPresent || !response.sevenDayUtilizationPresent {
		return false
	}
	if !validRecoveredAnthropicUtilization(response.FiveHour.Utilization) || !validRecoveredAnthropicUtilization(response.SevenDay.Utilization) {
		return false
	}
	recoveryRepo, ok := repo.(anthropicOAuthAccountRateLimitRecoveryRepository)
	if !ok {
		return false
	}
	cleared, err := recoveryRepo.ClearAnthropicOAuthRateLimitIfObserved(ctx, account.ID, *account.RateLimitedAt, *account.RateLimitResetAt)
	if err != nil {
		slog.Warn("anthropic_account_rate_limit_recovery_clear_failed", "account_id", account.ID, "error", err)
		return false
	}
	return cleared
}

func validRecoveredAnthropicUtilization(utilization float64) bool {
	return !math.IsNaN(utilization) && !math.IsInf(utilization, 0) && utilization >= 0 && utilization < 100
}
