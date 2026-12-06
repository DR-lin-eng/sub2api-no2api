package protocol

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/usagestats"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
)

const (
	ApiCacheTTL         = 3 * time.Minute
	ApiErrorCacheTTL    = 1 * time.Minute        // 负缓存 TTL：429 等错误缓存 1 分钟
	AntigravityErrorTTL = 1 * time.Minute        // Antigravity 错误缓存 TTL（可恢复错误）
	ApiQueryMaxJitter   = 800 * time.Millisecond // 用量查询最大随机延迟
	WindowStatsCacheTTL = 1 * time.Minute
	// 7d 窗口聚合跨度大，使用更长的缓存以限制管理端列表带来的数据库负载。
	SevenDayWindowStatsCacheTTL = 5 * time.Minute
	OpenAIProbeCacheTTL         = 10 * time.Minute
	GrokProbeRetryTTL           = 1 * time.Minute
	UsageCacheCleanupInterval   = time.Minute
	UsageCacheMaxEntries        = 10000
	grokFreeQuotaWindow         = 24 * time.Hour
	CodexCLIVersion             = appsettings.CodexCLIVersion
)

func GrokLocalUsage24h(ctx context.Context, repo ports.UsageLogRepository, accountID int64, now time.Time) *domain.WindowStats {
	if repo == nil || accountID <= 0 {
		return nil
	}
	start := now.UTC().Add(-grokFreeQuotaWindow)
	stats, err := repo.GetAccountWindowStats(ctx, accountID, start)
	if err != nil {
		slog.Warn("grok_rolling_24h_usage_query_failed", "account_id", accountID, "window_start", start, "error", err)
		return nil
	}
	return WindowStatsFromAccountStats(stats)
}

func GrokLocalUsageForBilling(
	ctx context.Context,
	repo ports.UsageLogRepository,
	accountID int64,
	billing *xai.BillingSummary,
	now time.Time,
) (*domain.WindowStats, *domain.WindowStats) {
	var weekly *domain.WindowStats
	var monthly *domain.WindowStats
	if repo == nil || accountID <= 0 {
		return weekly, monthly
	}
	if start, ok := currentGrokBillingWindow(billing, true, now); ok {
		if stats, err := repo.GetAccountWindowStats(ctx, accountID, start); err == nil {
			weekly = WindowStatsFromAccountStats(stats)
		} else {
			slog.Warn("grok_window_usage_query_failed", "account_id", accountID, "window_start", start, "error", err)
		}
	}
	if start, ok := currentGrokBillingWindow(billing, false, now); ok {
		if stats, err := repo.GetAccountWindowStats(ctx, accountID, start); err == nil {
			monthly = WindowStatsFromAccountStats(stats)
		} else {
			slog.Warn("grok_monthly_usage_query_failed", "account_id", accountID, "window_start", start, "error", err)
		}
	}
	return weekly, monthly
}

func currentGrokBillingWindow(billing *xai.BillingSummary, weekly bool, now time.Time) (time.Time, bool) {
	if billing == nil {
		return time.Time{}, false
	}
	startRaw, endRaw := billing.BillingPeriodStart, billing.BillingPeriodEnd
	if weekly {
		if billing.PeriodType != "weekly" {
			return time.Time{}, false
		}
		startRaw, endRaw = billing.PeriodStart, billing.PeriodEnd
	}
	start, startErr := ParseTime(strings.TrimSpace(startRaw))
	end, endErr := ParseTime(strings.TrimSpace(endRaw))
	if startErr != nil || endErr != nil || now.Before(start) || !now.Before(end) {
		return time.Time{}, false
	}
	return start, true
}

func WindowStatsFromAccountStats(stats *usagestats.AccountStats) *domain.WindowStats {
	if stats == nil {
		return &domain.WindowStats{}
	}
	return &domain.WindowStats{
		Requests:       stats.Requests,
		Tokens:         stats.Tokens,
		Cost:           stats.Cost,
		StandardCost:   stats.StandardCost,
		UserCost:       stats.UserCost,
		UpstreamErrors: stats.UpstreamErrors,
	}
}

// parseTime 尝试多种格式解析时间
func ParseTime(s string) (time.Time, error) {
	formats := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z",
		"2006-01-02T15:04:05.000Z",
	}
	for _, format := range formats {
		if t, err := time.Parse(format, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unable to parse time: %s", s)
}
