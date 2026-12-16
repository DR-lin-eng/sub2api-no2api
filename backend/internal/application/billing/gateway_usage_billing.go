package billing

import (
	"context"
	"github.com/shopspring/decimal"
	"log/slog"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
)

type usageLogBestEffortWriter interface {
	CreateBestEffort(ctx context.Context, log *domain.UsageLog) error
}

func DetachedBillingContext(ctx context.Context) (context.Context, context.CancelFunc) {
	base := context.Background()
	if ctx != nil {
		base = context.WithoutCancel(ctx)
	}
	return context.WithTimeout(base, postUsageBillingTimeout)
}

func WriteUsageLogBestEffort(ctx context.Context, repo ports.UsageLogRepository, usageLog *domain.UsageLog, logKey string) {
	if repo == nil || usageLog == nil {
		return
	}
	usageCtx, cancel := DetachedBillingContext(ctx)
	defer cancel()

	if writer, ok := repo.(usageLogBestEffortWriter); ok {
		if err := writer.CreateBestEffort(usageCtx, usageLog); err != nil {
			logger.LegacyPrintf(logKey, "Create usage log failed: %v", err)
			// 计费已在此前完成，日志必须落库：dropped（批处理队列超时）同样走同步兜底，
			// 否则会出现“已扣费但无 usage_log”的对账缺口（issue #3656）。
			// 重复写入由 usage_logs 的 ON CONFLICT (request_id, api_key_id) DO NOTHING 防护。
			fallbackCtx := usageCtx
			if usageCtx.Err() != nil {
				// usageCtx 已耗尽（best-effort 入队阻塞到期限）：换新的 detached 窗口，避免兜底必然失败。
				var fallbackCancel context.CancelFunc
				fallbackCtx, fallbackCancel = DetachedBillingContext(context.Background())
				defer fallbackCancel()
			}
			if _, syncErr := repo.Create(fallbackCtx, usageLog); syncErr != nil {
				logger.LegacyPrintf(logKey, "Create usage log sync fallback failed: %v", syncErr)
			}
		}
		return
	}

	if _, err := repo.Create(usageCtx, usageLog); err != nil {
		logger.LegacyPrintf(logKey, "Create usage log failed: %v", err)
	}
}

// APIKeyQuotaUpdater defines the interface for updating API Key quota and rate limit usage
type APIKeyQuotaUpdater interface {
	UpdateQuotaUsed(ctx context.Context, apiKeyID int64, cost float64) error
	UpdateRateLimitUsage(ctx context.Context, apiKeyID int64, cost float64) error
}

// postUsageBillingParams 统一扣费所需的参数
type PostUsageBillingParams struct {
	Cost               *CostBreakdown
	AccountStatsCost   *float64
	User               *domain.User
	APIKey             *domain.APIKey
	Account            *domain.Account
	Subscription       *domain.UserSubscription
	RequestPayloadHash string
	// DeductionKey is set only after the reliable billing command is applied.
	DeductionKey          string
	IsSubscriptionBill    bool
	AccountRateMultiplier float64
	APIKeyService         APIKeyQuotaUpdater
	Platform              string // 来自 APIKey 关联 Group 的平台标识
	DurablePlatformQuota  bool
	// SimpleModeKeyRateLimitOnly records only API-key 5h/1d/7d window usage;
	// balance, subscription, key/account/platform quotas are untouched.
	SimpleModeKeyRateLimitOnly bool
}

func (p *PostUsageBillingParams) SetDeductionIdentity(apiKeyID int64, requestID string) {
	if requestID = strings.TrimSpace(requestID); requestID != "" {
		p.DeductionKey = strconv.FormatInt(apiKeyID, 10) + ":" + requestID
	}
}

func checkBalanceAfterDeduction(ctx context.Context, notifier UsageBillingNotifier, p *PostUsageBillingParams, oldBalance float64) {
	if keyed, ok := notifier.(interface {
		CheckBalanceAfterDeductionWithKey(context.Context, *domain.User, float64, float64, string)
	}); ok {
		keyed.CheckBalanceAfterDeductionWithKey(ctx, p.User, oldBalance, p.Cost.ActualCost, p.DeductionKey)
		return
	}
	notifier.CheckBalanceAfterDeduction(ctx, p.User, oldBalance, p.Cost.ActualCost)
}

func SimpleModeKeyRateLimitOnly(cfg *config.Config, apiKey *domain.APIKey) bool {
	return cfg != nil && cfg.RunMode == config.RunModeSimple && cfg.SimpleMode.KeyRateLimitEnabled &&
		apiKey != nil && apiKey.HasRateLimits()
}

func (p *PostUsageBillingParams) ShouldDeductAPIKeyQuota() bool {
	return p.Cost.ActualCost > 0 && p.APIKey.Quota > 0 && p.APIKeyService != nil
}

func (p *PostUsageBillingParams) ShouldUpdateRateLimits() bool {
	return p.Cost.ActualCost > 0 && p.APIKey.HasRateLimits() && p.APIKeyService != nil
}

func (p *PostUsageBillingParams) ShouldUpdateAccountQuota() bool {
	return p.AccountQuotaCost() > 0 && p.Account.SupportsAccountQuota() && p.Account.HasAnyQuotaLimit()
}

func notifyDeferredBalanceLow(parent context.Context, p *PostUsageBillingParams, deps *BillingDeps) {
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("panic in deferred balance notification", "recover", recovered)
		}
	}()
	if p == nil || p.IsSubscriptionBill || p.Cost == nil || p.Cost.ActualCost <= 0 ||
		p.User == nil || deps == nil || deps.BillingCacheService == nil || deps.BalanceNotifyService == nil {
		return
	}
	ctx, cancel := context.WithTimeout(parent, balanceLoadTimeout)
	defer cancel()
	newBalance, err := deps.BillingCacheService.GetUserBalance(ctx, p.User.ID)
	if err != nil {
		slog.Warn("load effective balance for deferred notification failed", "user_id", p.User.ID, "error", err)
		return
	}
	checkBalanceAfterDeduction(ctx, deps.BalanceNotifyService, p, newBalance+p.Cost.ActualCost)
}

// notifyBalanceLow sends balance low notification after deduction.
// When result.NewBalance is available (from DB transaction RETURNING), it is used directly
// to reconstruct oldBalance, avoiding stale Redis reads and concurrent-deduction races.
func notifyBalanceLow(ctx context.Context, p *PostUsageBillingParams, deps *BillingDeps, result *domain.UsageBillingApplyResult) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("panic in notifyBalanceLow", "recover", r)
		}
	}()
	if p.IsSubscriptionBill || p.Cost.ActualCost <= 0 || p.User == nil || deps.BalanceNotifyService == nil {
		slog.Debug("notifyBalanceLow: skipped",
			"is_subscription", p.IsSubscriptionBill,
			"actual_cost", p.Cost.ActualCost,
			"user_nil", p.User == nil,
			"service_nil", deps.BalanceNotifyService == nil,
		)
		return
	}

	oldBalance, newBalance := resolveBalanceTransition(p, result)
	slog.Debug("notifyBalanceLow: calling CheckBalanceAfterDeduction",
		"user_id", p.User.ID,
		"old_balance", oldBalance,
		"cost", p.Cost.ActualCost,
		"notify_enabled", p.User.BalanceNotifyEnabled,
		"threshold", p.User.BalanceNotifyThreshold,
		"result_has_new_balance", result != nil && result.NewBalance != nil,
	)
	checkBalanceTransition(ctx, deps.BalanceNotifyService, p, oldBalance, newBalance)
}

// resolveOldBalance returns the pre-deduction balance.
// Prefers the DB transaction result (newBalance + cost) over snapshot.
func resolveOldBalance(p *PostUsageBillingParams, result *domain.UsageBillingApplyResult) float64 {
	oldBalance, _ := resolveBalanceTransition(p, result)
	return oldBalance
}

// notifyAccountQuota sends account quota threshold notification after increment.
// When result.QuotaState is available (from DB transaction RETURNING), it is passed directly
// to avoid a separate DB read that may see stale or concurrently-modified data.
func NotifyAccountQuota(ctx context.Context, p *PostUsageBillingParams, deps *BillingDeps, result *domain.UsageBillingApplyResult) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("panic in notifyAccountQuota", "recover", r)
		}
	}()
	accountCost := p.AccountQuotaCost()
	if accountCost <= 0 || p.Account == nil || !p.Account.SupportsAccountQuota() || !p.Account.HasAnyQuotaLimit() || deps.BalanceNotifyService == nil {
		slog.Debug("notifyAccountQuota: skipped",
			"account_cost", accountCost,
			"account_nil", p.Account == nil,
			"is_apikey_or_bedrock", p.Account != nil && p.Account.SupportsAccountQuota(),
			"service_nil", deps.BalanceNotifyService == nil,
		)
		return
	}
	var quotaState *domain.AccountQuotaState
	if result != nil {
		quotaState = result.QuotaState
		if quotaState == nil && p.ShouldUpdateAccountQuota() {
			return
		}
	}
	slog.Debug("notifyAccountQuota: calling CheckAccountQuotaAfterIncrement",
		"account_id", p.Account.ID,
		"account_cost", accountCost,
		"has_quota_state", quotaState != nil,
	)
	deps.BalanceNotifyService.CheckAccountQuotaAfterIncrement(ctx, p.Account, accountCost, quotaState)
}

// billingDeps 扣费逻辑依赖的服务（由各 gateway service 提供）
type UsageLastUsedScheduler interface {
	ScheduleLastUsedUpdate(int64)
}

type BillingDeps struct {
	AccountRepo           ports.AccountRepository           `json:"-" yaml:"-"`
	UserRepo              ports.UserRepository              `json:"-" yaml:"-"`
	UserSubRepo           ports.UserSubscriptionRepository  `json:"-" yaml:"-"`
	BillingCacheService   UsageBillingCache                 `json:"-" yaml:"-"`
	DeferredService       UsageLastUsedScheduler            `json:"-" yaml:"-"`
	BalanceNotifyService  UsageBillingNotifier              `json:"-" yaml:"-"`
	UserPlatformQuotaRepo ports.UserPlatformQuotaRepository `json:"-" yaml:"-"`
	Cfg                   *config.Config                    `json:"-" yaml:"-"`
}

type UsageBillingCache interface {
	InvalidateUserBalance(context.Context, int64) error
	HasUserPlatformQuotaLimit(context.Context, int64, string) bool
	IncrementUserPlatformQuotaUsage(int64, string, float64)
	IncrementDurableUserPlatformQuotaUsage(int64, string, float64)
	QueueUpdateSubscriptionUsage(int64, int64, float64)
	QueueUpdateAPIKeyRateLimitUsage(int64, float64)
	BalanceBelowEligibilityThreshold(float64) bool
	QueueDeductBalance(int64, float64)
	GetUserBalance(context.Context, int64) (float64, error)
}
type UsageBillingNotifier interface {
	SubmitUsageNotifications(*PostUsageBillingParams, *BillingDeps, *domain.UsageBillingApplyResult)
	CheckBalanceAfterDeduction(context.Context, *domain.User, float64, float64)
	CheckAccountQuotaAfterIncrement(context.Context, *domain.Account, float64, *domain.AccountQuotaState)
}

func resolveBalanceTransition(p *PostUsageBillingParams, result *domain.UsageBillingApplyResult) (oldBalance, newBalance float64) {
	if result != nil && result.NewBalance != nil {
		newBalance = *result.NewBalance
		deducted := decimal.NewFromFloat(domain.QuantizeUsageBillingAmount(p.Cost.ActualCost))
		oldBalance, _ = decimal.NewFromFloat(newBalance).Add(deducted).Round(domain.UsageBillingMonetaryScale).Float64()
		return oldBalance, newBalance
	}
	// Legacy fallback: snapshot balance from request context
	return p.User.Balance, p.User.Balance - p.Cost.ActualCost
}

func checkBalanceTransition(ctx context.Context, notifier UsageBillingNotifier, p *PostUsageBillingParams, oldBalance, newBalance float64) {
	if committed, ok := notifier.(interface {
		CheckBalanceTransitionWithKey(context.Context, *domain.User, float64, float64, string)
	}); ok {
		committed.CheckBalanceTransitionWithKey(ctx, p.User, oldBalance, newBalance, p.DeductionKey)
		return
	}
	checkBalanceAfterDeduction(ctx, notifier, p, oldBalance)
}
