package gateway

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	paymentapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment/usecase"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

func (s *GatewayService) getUserGroupRateMultiplier(ctx context.Context, userID, groupID int64, groupDefaultMultiplier float64) float64 {
	if s == nil {
		return groupDefaultMultiplier
	}
	resolver := s.userGroupRateResolver
	if resolver == nil {
		resolver = appbilling.NewUserGroupRateResolver(
			s.userGroupRateRepo,
			s.userGroupRateCache,
			ResolveUserGroupRateCacheTTL(s.cfg),
			&s.userGroupRateSF,
			"service.gateway",
		)
	}
	return resolver.Resolve(ctx, userID, groupID, groupDefaultMultiplier)
}

// ResolveUserGroupRateMultiplier resolves the same cached multiplier used by usage billing.
func (s *GatewayService) ResolveUserGroupRateMultiplier(ctx context.Context, userID, groupID int64, groupDefaultMultiplier float64) float64 {
	return s.getUserGroupRateMultiplier(ctx, userID, groupID, groupDefaultMultiplier)
}

// RecordUsageInput 记录使用量的输入参数。
// 异步 worker 只接收计费所需快照，不能持有 ParsedRequest/RequestBodyRef 这类大请求体引用。
type RecordUsageInput struct {
	SystemOnePricing   *SystemOnePricing
	CyberBlocked       bool
	Result             *domain.ForwardResult
	APIKey             *domain.APIKey
	User               *domain.User
	Account            *domain.Account
	Subscription       *domain.UserSubscription      // 可选：订阅信息
	PricingAt          time.Time                     // token 售价固定时刻；零值保持既有的记录时刻语义
	InboundEndpoint    string                        // 入站端点（客户端请求路径）
	UpstreamEndpoint   string                        // 上游端点（标准化后的上游路径）
	UserAgent          string                        // 请求的 User-Agent
	IPAddress          string                        // 请求的客户端 IP 地址
	SessionID          string                        // 客户端显式会话标识（session_id / X-Session-Id 等请求头），仅用于用量行会话关联
	RequestPayloadHash string                        // 请求体语义哈希，用于降低 request_id 误复用时的静默误去重风险
	ForceCacheBilling  bool                          // 强制缓存计费：将 input_tokens 转为 cache_read 计费（用于粘性会话切换）
	APIKeyService      appbilling.APIKeyQuotaUpdater // 可选：用于更新API Key配额
	QuotaPlatform      string                        // user×platform 配额计量平台：handler 在请求 ctx 内经 QuotaPlatform() 算定后传入（后扣运行在 worker 池 background ctx 上，取不到 ForcePlatform）

	appbilling.ChannelUsageFields // 渠道映射信息（由 handler 在 Forward 前解析）
}

type apiKeyAuthCacheInvalidator interface {
	InvalidateAuthCacheByKey(ctx context.Context, key string)
}

var ErrSimpleModeKeyRateLimitBillingUnavailable = errors.New("simple mode api key rate-limit billing unavailable")

// PlatformFromAPIKey 从 APIKey 关联的 Group 推导 platform 名称。
// apiKey 为 nil 或 Group 信息缺失时返回空串（调用方据此 short-circuit quota 累加）。
// 导出供 handler 层调用。
func PlatformFromAPIKey(apiKey *domain.APIKey) string {
	if apiKey == nil || apiKey.Group == nil {
		return ""
	}
	return apiKey.Group.Platform
}

// QuotaPlatform 返回 user×platform 配额计量使用的平台标识。
// 强制平台路由（如 /antigravity）优先按 ctx 中的 ForcePlatform 计量，否则回退到
// APIKey 关联 Group 的平台。
//
// 注意：必须用带 ForcePlatform 的请求 context 调用（如 handler 的 c.Request.Context()）。
// 后扣运行在 worker 池的 background ctx 上没有 ForcePlatform，因此后扣平台由 handler
// 预先算定、经 RecordUsageInput.QuotaPlatform 传入，不要在后扣链路用 worker ctx 调用本函数。
func QuotaPlatform(ctx context.Context, apiKey *domain.APIKey) string {
	if ctx != nil {
		if fp, ok := ctx.Value(ctxkey.ForcePlatform).(string); ok && fp != "" {
			return fp
		}
	}
	if platform, ok := approuting.ResolvedTargetPlatformFromContext(ctx); ok {
		return platform
	}
	platform := PlatformFromAPIKey(apiKey)
	if platform == domain.PlatformComposite {
		return ""
	}
	return platform
}

// postUsageBilling is the legacy fallback billing path used when the unified
// billing repo is unavailable (nil). Production uses applyUsageBilling → repo.Apply
// for atomic billing. This path only runs in tests or degraded mode.
func PostUsageBilling(ctx context.Context, p *appbilling.PostUsageBillingParams, deps *appbilling.BillingDeps) {
	billingCtx, cancel := appbilling.DetachedBillingContext(ctx)
	defer cancel()

	cost := p.Cost

	if p.IsSubscriptionBill {
		// Subscription usage tracked by ActualCost so group rate multiplier
		// consumes the quota at the expected speed.
		if cost.ActualCost > 0 {
			if err := deps.UserSubRepo.IncrementUsage(billingCtx, p.Subscription.ID, cost.ActualCost); err != nil {
				slog.Error("increment subscription usage failed", "subscription_id", p.Subscription.ID, "error", err)
			}
		}
	} else {
		if cost.ActualCost > 0 {
			if err := deps.UserRepo.DeductBalance(billingCtx, p.User.ID, cost.ActualCost); err != nil {
				slog.Error("deduct balance failed", "user_id", p.User.ID, "error", err)
			} else if deps.BillingCacheService != nil {
				if err := deps.BillingCacheService.InvalidateUserBalance(billingCtx, p.User.ID); err != nil {
					slog.Warn("invalidate balance cache after legacy deduction failed", "user_id", p.User.ID, "error", err)
				}
			}
		}
	}

	if p.ShouldDeductAPIKeyQuota() {
		if err := p.APIKeyService.UpdateQuotaUsed(billingCtx, p.APIKey.ID, cost.ActualCost); err != nil {
			slog.Error("update api key quota failed", "api_key_id", p.APIKey.ID, "error", err)
		}
	}

	if p.ShouldUpdateRateLimits() {
		if err := p.APIKeyService.UpdateRateLimitUsage(billingCtx, p.APIKey.ID, cost.ActualCost); err != nil {
			slog.Error("update api key rate limit usage failed", "api_key_id", p.APIKey.ID, "error", err)
		}
	}

	if p.ShouldUpdateAccountQuota() {
		accountCost := p.AccountQuotaCost()
		if err := deps.AccountRepo.IncrementQuotaUsed(billingCtx, p.Account.ID, accountCost); err != nil {
			slog.Error("increment account quota used failed", "account_id", p.Account.ID, "cost", accountCost, "error", err)
		}
	}

	// Platform quota 累加（legacy 兜底路径）：仅对 standard（余额）模式生效；订阅模式豁免；仅对有 limit 的用户写
	//   - HasUserPlatformQuotaLimit 守卫:与正常路径对齐，无 limit 公司跳过
	//   - 新增 Redis 同步写:enforcement 走 Redis，legacy 路径也必须同步写，否则 preflight 看不到消费
	//   - flusher_enabled=false（降级）:保留原有同步直写 DB
	//   - flusher_enabled=true:跳过直写 DB，由 flusher 异步批量刷（markDirty 在 IncrementUserPlatformQuotaUsage 内部完成）
	//   - 失败仅记 ALERT log + counter，不阻断主扣费流程
	if !p.IsSubscriptionBill && p.Platform != "" && cost.ActualCost > 0 && p.User != nil && deps.UserPlatformQuotaRepo != nil {
		if deps.BillingCacheService.HasUserPlatformQuotaLimit(billingCtx, p.User.ID, p.Platform) {
			deps.BillingCacheService.IncrementUserPlatformQuotaUsage(p.User.ID, p.Platform, cost.ActualCost)
			if deps.Cfg == nil || !deps.Cfg.Database.UserPlatformQuotaFlusherEnabled {
				// 降级路径:flusher 未启用时保留原有同步直写 DB
				if err := deps.UserPlatformQuotaRepo.IncrementUsageWithReset(billingCtx, p.User.ID, p.Platform, cost.ActualCost, time.Now().UTC()); err != nil {
					appbilling.UserPlatformQuotaDBIncrLegacyErrorTotal.Add(1)
					logger.LegacyPrintf("service.gateway", "ALERT: legacy incr user platform quota DB failed user=%d platform=%s cost=%f: %v", p.User.ID, p.Platform, cost.ActualCost, err)
				}
			}
			// flusher_enabled=true:不直写 DB，flusher 异步批量刷
		}
	}

	// NOTE: finalizePostUsageBilling is NOT called here to avoid double-queuing
	// cache updates. The legacy path does DB writes directly; the finalize path
	// does cache queue + notifications. Notifications are dispatched separately
	// by the caller after recording the usage log.
}

func ResolveUsageBillingRequestID(ctx context.Context, upstreamRequestID string) string {
	if ctx != nil {
		if requestID, _ := ctx.Value(ctxkey.UsageBillingRequestID).(string); strings.TrimSpace(requestID) != "" {
			return "local:" + strings.TrimSpace(requestID)
		}
	}
	// Background callers may supply an explicit stable operation ID. Gateway
	// requests always carry the private ingress (or WS turn) identity above.
	if requestID := strings.TrimSpace(upstreamRequestID); requestID != "" {
		return requestID
	}
	return "generated:" + appscheduler.GenerateRequestID()
}

func ResolveUsageBillingPayloadFingerprint(ctx context.Context, requestPayloadHash string) string {
	if payloadHash := strings.TrimSpace(requestPayloadHash); payloadHash != "" {
		return payloadHash
	}
	if ctx != nil {
		if requestID, _ := ctx.Value(ctxkey.UsageBillingRequestID).(string); strings.TrimSpace(requestID) != "" {
			return "local:" + strings.TrimSpace(requestID)
		}
	}
	return ""
}

func BuildUsageBillingCommand(requestID string, usageLog *domain.UsageLog, p *appbilling.PostUsageBillingParams) *domain.UsageBillingCommand {
	if p == nil || p.Cost == nil || p.APIKey == nil || p.User == nil || p.Account == nil {
		return nil
	}

	cmd := &domain.UsageBillingCommand{
		RequestID:          strings.TrimSpace(requestID),
		APIKeyID:           p.APIKey.ID,
		UserID:             p.User.ID,
		AccountID:          p.Account.ID,
		AccountType:        p.Account.Type,
		RequestPayloadHash: strings.TrimSpace(p.RequestPayloadHash),
		APIKeyAuthCacheKey: appbilling.HashAPIKeyAuthCacheKey(p.APIKey.Key),
	}
	if p.APIKey.GroupID != nil {
		cmd.GroupID = *p.APIKey.GroupID
	}
	if usageLog != nil {
		cmd.Model = usageLog.Model
		cmd.BillingType = usageLog.BillingType
		cmd.InputTokens = usageLog.InputTokens
		cmd.OutputTokens = usageLog.OutputTokens
		cmd.CacheCreationTokens = usageLog.CacheCreationTokens
		cmd.CacheReadTokens = usageLog.CacheReadTokens
		cmd.ImageCount = usageLog.ImageCount
		if usageLog.ServiceTier != nil {
			cmd.ServiceTier = *usageLog.ServiceTier
		}
		if usageLog.ReasoningEffort != nil {
			cmd.ReasoningEffort = *usageLog.ReasoningEffort
		}
		if usageLog.SubscriptionID != nil {
			cmd.SubscriptionID = usageLog.SubscriptionID
		}
	}

	if p.SimpleModeKeyRateLimitOnly {
		if p.Cost.ActualCost > 0 && p.APIKey.HasRateLimits() {
			cmd.APIKeyRateLimitCost = p.Cost.ActualCost
		}
		return cmd
	}

	// Record subscription / balance cost using ActualCost so the group (and any
	// user-specific) rate multiplier consumes subscription quota at the expected
	// speed. TotalCost remains the raw (pre-multiplier) value; downstream guards
	// on "> 0" still correctly skip free subscriptions (RateMultiplier == 0).
	if p.IsSubscriptionBill && p.Subscription != nil && p.Cost.TotalCost > 0 {
		cmd.SubscriptionID = &p.Subscription.ID
		cmd.SubscriptionCost = p.Cost.ActualCost
	} else if p.Cost.ActualCost > 0 {
		cmd.BalanceCost = p.Cost.ActualCost
	}

	if p.ShouldDeductAPIKeyQuota() {
		cmd.APIKeyQuotaCost = p.Cost.ActualCost
	}
	if p.ShouldUpdateRateLimits() {
		cmd.APIKeyRateLimitCost = p.Cost.ActualCost
	}
	if p.ShouldUpdateAccountQuota() {
		cmd.AccountQuotaCost = p.AccountQuotaCost()
		cmd.AccountQuotaHasDailyLimit = p.Account.GetQuotaDailyLimit() > 0
		cmd.AccountQuotaHasWeeklyLimit = p.Account.GetQuotaWeeklyLimit() > 0
	}

	return cmd
}

func ApplyUsageBilling(ctx context.Context, requestID string, usageLog *domain.UsageLog, p *appbilling.PostUsageBillingParams, deps *appbilling.BillingDeps, repo ports.UsageBillingRepository) (bool, error) {
	if p == nil || deps == nil {
		return false, nil
	}

	cmd := BuildUsageBillingCommand(requestID, usageLog, p)
	if cmd == nil || cmd.RequestID == "" || repo == nil {
		// The legacy fallback bills balances; simple mode must keep request-id
		// deduplication and never touch them.
		if p.SimpleModeKeyRateLimitOnly {
			return false, ErrSimpleModeKeyRateLimitBillingUnavailable
		}
		PostUsageBilling(ctx, p, deps)
		return true, nil
	}
	if !p.SimpleModeKeyRateLimitOnly && !p.IsSubscriptionBill && p.Platform != "" && p.Cost.ActualCost > 0 && p.User != nil && deps.BillingCacheService != nil &&
		deps.BillingCacheService.HasUserPlatformQuotaLimit(ctx, p.User.ID, p.Platform) {
		cmd.QuotaPlatform = p.Platform
		cmd.UserPlatformQuotaCost = p.Cost.ActualCost
		p.DurablePlatformQuota = true
	}
	// Populate every optional quota field before normalization so the idempotency
	// fingerprint remains derived from the pre-quantized values across upgrades.
	cmd.Normalize()

	billingCtx, cancel := appbilling.DetachedBillingContext(ctx)
	defer cancel()

	result, err := repo.Apply(billingCtx, cmd)
	if err != nil {
		slog.Error("usage billing acknowledgement failed", "request_id", cmd.RequestID, "api_key_id", cmd.APIKeyID, "request_fingerprint", cmd.RequestFingerprint, "error", err)
		return false, err
	}
	if result != nil {
		appbilling.AcknowledgeBilling(ctx)
	}

	if result == nil || !result.Applied {
		deps.DeferredService.ScheduleLastUsedUpdate(p.Account.ID)
		return false, nil
	}

	if result.APIKeyQuotaExhausted {
		if invalidator, ok := p.APIKeyService.(apiKeyAuthCacheInvalidator); ok && p.APIKey != nil && p.APIKey.Key != "" {
			invalidator.InvalidateAuthCacheByKey(billingCtx, p.APIKey.Key)
		}
	}

	p.SetDeductionIdentity(cmd.APIKeyID, cmd.RequestID)
	finalizePostUsageBilling(billingCtx, p, deps, result)
	return true, nil
}

func finalizePostUsageBilling(ctx context.Context, p *appbilling.PostUsageBillingParams, deps *appbilling.BillingDeps, result *domain.UsageBillingApplyResult) {
	if p == nil || p.Cost == nil || deps == nil {
		return
	}

	deferred := result != nil && result.Deferred
	if p.SimpleModeKeyRateLimitOnly {
		if !deferred && p.Cost.ActualCost > 0 && p.APIKey != nil && p.APIKey.HasRateLimits() {
			deps.BillingCacheService.QueueUpdateAPIKeyRateLimitUsage(p.APIKey.ID, p.Cost.ActualCost)
		}
		deps.DeferredService.ScheduleLastUsedUpdate(p.Account.ID)
		return
	}
	if !deferred {
		if p.IsSubscriptionBill {
			if p.Cost.ActualCost > 0 && p.User != nil && p.APIKey != nil && p.APIKey.GroupID != nil {
				deps.BillingCacheService.QueueUpdateSubscriptionUsage(p.User.ID, *p.APIKey.GroupID, p.Cost.ActualCost)
			}
		} else if p.Cost.ActualCost > 0 && p.User != nil {
			SyncBalanceCacheAfterDeduction(ctx, p, deps, result)
		}

		if p.Cost.ActualCost > 0 && p.APIKey != nil && p.APIKey.HasRateLimits() {
			deps.BillingCacheService.QueueUpdateAPIKeyRateLimitUsage(p.APIKey.ID, p.Cost.ActualCost)
		}
	}

	deps.DeferredService.ScheduleLastUsedUpdate(p.Account.ID)

	// Platform quota 累加：仅在 standard（余额）模式生效；订阅模式豁免；仅对有 limit 的用户写
	// Redis 同步写；旧路径由当前计费 worker 持久化或 flusher 异步刷。
	//   - HasUserPlatformQuotaLimit 守卫:无 limit 的公司跳过,避免无效写入 + 浪费 Redis 容量
	//   - Redis 同步:确保下次 preflight 立即看到最新 usage,把 TOCTOU 超支窗口
	//     限制在并发 in-flight 请求数量内（旧实现的异步入队会让超支无限累积直到 worker 处理）

	if p.DurablePlatformQuota {
		deps.BillingCacheService.IncrementDurableUserPlatformQuotaUsage(p.User.ID, p.Platform, p.Cost.ActualCost)
	} else if !p.IsSubscriptionBill && p.Platform != "" && p.Cost.ActualCost > 0 && p.User != nil && deps.UserPlatformQuotaRepo != nil {
		if deps.BillingCacheService.HasUserPlatformQuotaLimit(ctx, p.User.ID, p.Platform) {
			deps.BillingCacheService.IncrementUserPlatformQuotaUsage(p.User.ID, p.Platform, p.Cost.ActualCost)
			if deps.Cfg == nil || !deps.Cfg.Database.UserPlatformQuotaFlusherEnabled {
				persistPostUsagePlatformQuota(ctx, deps.UserPlatformQuotaRepo, p.User.ID, p.Platform, p.Cost.ActualCost)
			}
			// flusher_enabled=true:不直写 DB,flusher 异步批量刷
		}
	}

	if deps.BalanceNotifyService != nil {
		deps.BalanceNotifyService.SubmitUsageNotifications(p, deps, result)
	}
}

func SyncBalanceCacheAfterDeduction(ctx context.Context, p *appbilling.PostUsageBillingParams, deps *appbilling.BillingDeps, result *domain.UsageBillingApplyResult) {
	if p == nil || p.Cost == nil || p.User == nil || deps == nil || deps.BillingCacheService == nil {
		return
	}
	if result != nil && result.NewBalance != nil && deps.BillingCacheService.BalanceBelowEligibilityThreshold(*result.NewBalance) {
		if err := deps.BillingCacheService.InvalidateUserBalance(ctx, p.User.ID); err != nil {
			slog.Warn("invalidate balance cache after exhausted deduction failed",
				"user_id", p.User.ID,
				"new_balance", *result.NewBalance,
				"balance_overdrafted", result.BalanceOverdrafted,
				"error", err,
			)
		}
		return
	}
	deps.BillingCacheService.QueueDeductBalance(p.User.ID, p.Cost.ActualCost)
}

func detachStreamUpstreamContext(ctx context.Context, stream bool) (context.Context, context.CancelFunc) {
	if ctx == nil {
		return context.Background(), func() {}
	}
	if !stream {
		return gatewayprotocol.DetachNonStreamUpstreamContext(ctx), func() {}
	}
	return context.WithoutCancel(ctx), func() {}
}

func detachUpstreamContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		return context.Background(), func() {}
	}
	return context.WithoutCancel(ctx), func() {}
}

func (s *GatewayService) billingDeps() *appbilling.BillingDeps {
	return &appbilling.BillingDeps{
		AccountRepo:           s.accountRepo,
		UserRepo:              s.userRepo,
		UserSubRepo:           s.userSubRepo,
		BillingCacheService:   nilcontract.Normalize[appbilling.UsageBillingCache](s.billingCacheService),
		DeferredService:       nilcontract.Normalize[appbilling.UsageLastUsedScheduler](s.deferredService),
		BalanceNotifyService:  nilcontract.Normalize[appbilling.UsageBillingNotifier](s.balanceNotifyService),
		UserPlatformQuotaRepo: s.userPlatformQuotaRepo,
		Cfg:                   s.cfg,
	}
}

// recordUsageOpts 内部选项，参数化普通计费与长上下文计费的差异点。
type RecordUsageOpts struct {
	systemOnePricing *SystemOnePricing
	// 长上下文计费（仅 Gemini 路径需要）
	LongContextThreshold  int
	LongContextMultiplier float64
}

// RecordUsage 记录使用量并扣费（或更新订阅用量）
func (s *GatewayService) RecordUsage(ctx context.Context, input *RecordUsageInput) error {
	return s.recordUsageCore(ctx, &RecordUsageCoreInput{
		Result:             input.Result,
		APIKey:             input.APIKey,
		User:               input.User,
		Account:            input.Account,
		Subscription:       input.Subscription,
		PricingAt:          input.PricingAt,
		InboundEndpoint:    input.InboundEndpoint,
		UpstreamEndpoint:   input.UpstreamEndpoint,
		UserAgent:          input.UserAgent,
		IPAddress:          input.IPAddress,
		SessionID:          input.SessionID,
		RequestPayloadHash: input.RequestPayloadHash,
		ForceCacheBilling:  input.ForceCacheBilling,
		CyberBlocked:       input.CyberBlocked,
		APIKeyService:      input.APIKeyService,
		QuotaPlatform:      input.QuotaPlatform,
		ChannelUsageFields: input.ChannelUsageFields,
	}, &RecordUsageOpts{systemOnePricing: input.SystemOnePricing})
}

// RecordUsageLongContextInput 记录使用量的输入参数（支持长上下文双倍计费）
type RecordUsageLongContextInput struct {
	Result                *domain.ForwardResult
	APIKey                *domain.APIKey
	User                  *domain.User
	Account               *domain.Account
	Subscription          *domain.UserSubscription      // 可选：订阅信息
	PricingAt             time.Time                     // token 售价固定时刻；零值保持既有的记录时刻语义
	InboundEndpoint       string                        // 入站端点（客户端请求路径）
	UpstreamEndpoint      string                        // 上游端点（标准化后的上游路径）
	UserAgent             string                        // 请求的 User-Agent
	IPAddress             string                        // 请求的客户端 IP 地址
	SessionID             string                        // 客户端显式会话标识（session_id / X-Session-Id 等请求头），仅用于用量行会话关联
	RequestPayloadHash    string                        // 请求体语义哈希，用于降低 request_id 误复用时的静默误去重风险
	LongContextThreshold  int                           // 长上下文阈值（如 200000）
	LongContextMultiplier float64                       // 超出阈值部分的倍率（如 2.0）
	ForceCacheBilling     bool                          // 强制缓存计费：将 input_tokens 转为 cache_read 计费（用于粘性会话切换）
	APIKeyService         appbilling.APIKeyQuotaUpdater // API Key 配额服务（可选）
	QuotaPlatform         string                        // user×platform 配额计量平台：handler 在请求 ctx 内经 QuotaPlatform() 算定后传入（后扣运行在 worker 池 background ctx 上，取不到 ForcePlatform）

	appbilling.ChannelUsageFields // 渠道映射信息（由 handler 在 Forward 前解析）
}

// RecordUsageWithLongContext 记录使用量并扣费，支持长上下文双倍计费（用于 Gemini）
func (s *GatewayService) RecordUsageWithLongContext(ctx context.Context, input *RecordUsageLongContextInput) error {
	return s.recordUsageCore(ctx, &RecordUsageCoreInput{
		Result:             input.Result,
		APIKey:             input.APIKey,
		User:               input.User,
		Account:            input.Account,
		Subscription:       input.Subscription,
		PricingAt:          input.PricingAt,
		InboundEndpoint:    input.InboundEndpoint,
		UpstreamEndpoint:   input.UpstreamEndpoint,
		UserAgent:          input.UserAgent,
		IPAddress:          input.IPAddress,
		SessionID:          input.SessionID,
		RequestPayloadHash: input.RequestPayloadHash,
		ForceCacheBilling:  input.ForceCacheBilling,
		APIKeyService:      input.APIKeyService,
		QuotaPlatform:      input.QuotaPlatform,
		ChannelUsageFields: input.ChannelUsageFields,
	}, s.legacyLongContextOpts(input))
}

// recordUsageCoreInput 是 recordUsageCore 的公共输入字段，从两种输入结构体中提取。
type RecordUsageCoreInput struct {
	CyberBlocked       bool
	Result             *domain.ForwardResult
	APIKey             *domain.APIKey
	User               *domain.User
	Account            *domain.Account
	Subscription       *domain.UserSubscription
	PricingAt          time.Time
	InboundEndpoint    string
	UpstreamEndpoint   string
	UserAgent          string
	IPAddress          string
	SessionID          string
	RequestPayloadHash string
	ForceCacheBilling  bool
	APIKeyService      appbilling.APIKeyQuotaUpdater
	QuotaPlatform      string
	appbilling.ChannelUsageFields
}

// recordUsageCore 是 RecordUsage 和 RecordUsageWithLongContext 的统一实现。
// LongContextThreshold > 0 时 Token 计费回退走 CalculateCostWithLongContext。
func (s *GatewayService) recordUsageCore(ctx context.Context, input *RecordUsageCoreInput, opts *RecordUsageOpts) error {
	result := input.Result
	apiKey := input.APIKey
	user := input.User
	account := input.Account
	subscription := input.Subscription
	ApplyForwardImageBillingResolution(result)
	ApplyForwardServiceTierBillingResolution(account, result)

	// 强制缓存计费：将 input_tokens 转为 cache_read_input_tokens
	// 用于粘性会话切换时的特殊计费处理
	if input.ForceCacheBilling && result.Usage.InputTokens > 0 {
		logger.LegacyPrintf("service.gateway", "force_cache_billing: %d input_tokens → cache_read_input_tokens (account=%d)",
			result.Usage.InputTokens, account.ID)
		result.Usage.CacheReadInputTokens += result.Usage.InputTokens
		result.Usage.InputTokens = 0
	}

	// Cache TTL Override: 确保计费时 token 分类与账号设置一致。
	// 账号级设置优先；全局 1h 请求注入开启时，默认把 usage 计费归回 5m。
	cacheTTLOverridden := false
	if overrideTarget, ok := s.resolveCacheTTLUsageOverrideTarget(ctx, account); ok {
		applyCacheTTLOverride(&result.Usage, overrideTarget)
		cacheTTLOverridden = (result.Usage.CacheCreation5mTokens + result.Usage.CacheCreation1hTokens) > 0
	}

	// 获取费率倍数（优先级：用户专属 > 分组默认 > 系统默认）
	multiplier := 1.0
	if s.cfg != nil {
		multiplier = s.cfg.Default.RateMultiplier
	}
	if apiKey.GroupID != nil && apiKey.Group != nil {
		groupDefault := apiKey.Group.RateMultiplier
		multiplier = appbilling.RateForKey(ctx, apiKey, user.ID, *apiKey.GroupID, groupDefault, s.ResolveUserGroupRateMultiplier)
	}
	// token 倍率叠加高峰因子（token 计费含图片 token，图片按次倍率不受影响）。高峰因子按请求时刻现算，
	// 不并入上面的 getUserGroupRateMultiplier，以免污染 user:group 倍率缓存。
	pricingAt := input.PricingAt
	if pricingAt.IsZero() {
		pricingAt = timezone.Now()
	}
	input.PricingAt = pricingAt
	multiplier, imageMultiplier := domain.ComputePeakAwareMultipliers(apiKey, multiplier, pricingAt)

	// 确定计费模型
	concreteBillingModel := appbilling.ForwardResultBillingModel(result.Model, result.UpstreamModel)
	billingModel := concreteBillingModel
	if input.BillingModelSource == domain.BillingModelSourceChannelMapped && input.ChannelMappedModel != "" {
		billingModel = input.ChannelMappedModel
	}
	if input.BillingModelSource == domain.BillingModelSourceRequested && input.OriginalModel != "" {
		billingModel = input.OriginalModel
	}
	// Composite public aliases are billable only when they have explicit channel
	// pricing. Otherwise bill the concrete forwarded model. Resolve the selected
	// pricing once and pass it into the cost path to avoid repeated model parsing.
	var resolvedBillingPricing *domain.ResolvedPricing
	if opts != nil && opts.systemOnePricing != nil {
		billingModel, resolvedBillingPricing = opts.systemOnePricing.model, opts.systemOnePricing.resolved
	} else {
		billingModel, resolvedBillingPricing = s.selectBillableModelPricing(ctx, apiKey, billingModel, concreteBillingModel, result.UpstreamModel, result.Model)
	}

	// 确定 RequestedModel（渠道映射前的原始模型）
	requestedModel := result.Model
	if input.OriginalModel != "" {
		requestedModel = input.OriginalModel
	}

	// 计算费用
	cost := s.calculateRecordUsageCostWithPricing(ctx, result, apiKey, billingModel, multiplier, imageMultiplier, pricingAt, opts, resolvedBillingPricing)
	cost = s.applyResponseModelBilling(
		ctx, input, result, apiKey, account, billingModel, resolvedBillingPricing, cost, multiplier, imageMultiplier, opts,
	)

	// 判断计费方式：订阅模式 vs 余额模式
	isSubscriptionBilling := subscription != nil && apiKey.Group != nil && apiKey.Group.IsSubscriptionType()
	billingType := domain.BillingTypeBalance
	if isSubscriptionBilling {
		billingType = domain.BillingTypeSubscription
	}

	// 创建使用日志
	accountRateMultiplier := account.BillingRateMultiplier()
	usageLog := s.BuildRecordUsageLog(ctx, input, result, apiKey, user, account, subscription,
		requestedModel, multiplier, imageMultiplier, accountRateMultiplier, billingType, cacheTTLOverridden, cost, opts)

	// 计算账号统计定价费用（使用最终上游模型匹配自定义规则）
	if apiKey.GroupID != nil {
		appbilling.ApplyAccountStatsCostScaled(ctx, result.UpstreamPriceFactor(), usageLog, s.channelService, s.billingService,
			account.ID, *apiKey.GroupID, result.UpstreamModel, result.Model,
			// Anthropic's input_tokens excludes cache_read and cache_creation (billed separately);
			// OpenAI gateway uses actualInputTokens which also excludes cache_read for the same reason.
			result.Usage.BillingUsageTokens(),
			cost.TotalCost, pricingAt,
		)
	}

	keyRateLimitOnly := appbilling.SimpleModeKeyRateLimitOnly(s.cfg, apiKey)
	if s.cfg != nil && s.cfg.RunMode == config.RunModeSimple && !keyRateLimitOnly {
		appbilling.WriteUsageLogBestEffort(ctx, s.usageLogRepo, usageLog, "service.gateway")
		logger.LegacyPrintf("service.gateway", "[SIMPLE MODE] Usage recorded (not billed): user=%d, tokens=%d", usageLog.UserID, usageLog.TotalTokens())
		s.deferredService.ScheduleLastUsedUpdate(account.ID)
		return nil
	}

	// 配额平台由 handler 在请求 ctx 内经 QuotaPlatform() 算定并通过 input 传入；
	// 后扣运行在 worker 池的 background ctx 上，无法再从 ctx 取 ForcePlatform。
	// 缺省（未设置）时回退到分组平台，保持对其它调用方的兼容。
	quotaPlatform := input.QuotaPlatform
	if quotaPlatform == "" {
		quotaPlatform = PlatformFromAPIKey(apiKey)
		if quotaPlatform == domain.PlatformComposite && account != nil {
			quotaPlatform = account.Platform
		}
	}
	requestID := usageLog.RequestID
	_, billingErr := ApplyUsageBilling(ctx, requestID, usageLog, &appbilling.PostUsageBillingParams{
		Cost:                  cost,
		AccountStatsCost:      usageLog.AccountStatsCost,
		User:                  user,
		APIKey:                apiKey,
		Account:               account,
		Subscription:          subscription,
		RequestPayloadHash:    ResolveUsageBillingPayloadFingerprint(ctx, input.RequestPayloadHash),
		IsSubscriptionBill:    isSubscriptionBilling && !keyRateLimitOnly,
		AccountRateMultiplier: accountRateMultiplier,
		APIKeyService:         input.APIKeyService,
		Platform:              quotaPlatform,

		SimpleModeKeyRateLimitOnly: keyRateLimitOnly,
	}, s.billingDeps(), s.usageBillingRepo)

	if billingErr != nil {
		usageLog.ActualCost = 0
		appbilling.WriteUsageLogBestEffort(ctx, s.usageLogRepo, usageLog, "service.gateway")
		return billingErr
	}
	appbilling.WriteUsageLogBestEffort(ctx, s.usageLogRepo, usageLog, "service.gateway")

	return nil
}

// calculateRecordUsageCost 根据请求类型和选项计算费用。
func (s *GatewayService) calculateRecordUsageCost(
	ctx context.Context,
	result *domain.ForwardResult,
	apiKey *domain.APIKey,
	billingModel string,
	multiplier float64,
	imageMultiplier float64,
	opts *RecordUsageOpts,
) *appbilling.CostBreakdown {
	resolved := s.resolveBillingPricing(ctx, apiKey, billingModel)
	return s.calculateRecordUsageCostWithPricing(ctx, result, apiKey, billingModel, multiplier, imageMultiplier, time.Time{}, opts, resolved)
}

func (s *GatewayService) calculateRecordUsageCostWithPricing(
	ctx context.Context,
	result *domain.ForwardResult,
	apiKey *domain.APIKey,
	billingModel string,
	multiplier float64,
	imageMultiplier float64,
	pricingAt time.Time,
	opts *RecordUsageOpts,
	resolved *domain.ResolvedPricing,
) *appbilling.CostBreakdown {
	var cost *appbilling.CostBreakdown
	if !geminiupstream.IsGeminiCacheStorageOnly(result) {
		cost = s.calculateRecordUsageBaseCost(ctx, result, apiKey, billingModel, multiplier, imageMultiplier, pricingAt, opts, resolved)
	}
	cost = geminiupstream.AddGeminiCacheStorageCost(cost, result, billingModel, multiplier)
	if result != nil && result.GeminiGroundingQueryCount > 0 && apiKey != nil && apiKey.Group != nil && apiKey.Group.Platform == domain.PlatformGemini && apiKey.Group.SearchPricePer1k != nil && *apiKey.Group.SearchPricePer1k > 0 {
		search := s.billingService.CalculateSearchCost(result.GeminiGroundingQueryCount, apiKey.Group.SearchPricePer1k, multiplier)
		if cost == nil {
			cost = search
		} else {
			cost.TotalCost += search.TotalCost
			cost.ActualCost += search.ActualCost
		}
	}
	if cost == nil {
		cost = &appbilling.CostBreakdown{}
	}
	return cost
}

func (s *GatewayService) calculateRecordUsageBaseCost(
	ctx context.Context,
	result *domain.ForwardResult,
	apiKey *domain.APIKey,
	billingModel string,
	multiplier float64,
	imageMultiplier float64,
	pricingAt time.Time,
	opts *RecordUsageOpts,
	resolved *domain.ResolvedPricing,
) *appbilling.CostBreakdown {
	// 图片生成：渠道定价为 token 计费时走 token 路径，否则走图片计费
	if result.ImageCount > 0 {
		if !imageCountBillingApplies(apiKey, result.ImageEndpoint) && resolved != nil && isExplicitAdminPricing(resolved) && resolved.Mode == domain.BillingModeToken {
			return s.calculateTokenCostWithPricing(ctx, result, apiKey, billingModel, multiplier, pricingAt, opts, resolved)
		}
		return s.calculateImageCostWithPricing(ctx, result, apiKey, billingModel, imageMultiplier, pricingAt, resolved)
	}

	// Token 计费
	cost := s.calculateTokenCostWithPricing(ctx, result, apiKey, billingModel, multiplier, pricingAt, opts, resolved)
	ApplyUpstreamPriceFactor(cost, result, resolved)
	return cost
}

// selectBillableModelPricing returns the model and its already-resolved pricing.
// Composite aliases skip global family fallback unless the alias has explicit
// channel pricing; unknown aliases fall back to a concrete forwarded model.
func (s *GatewayService) selectBillableModelPricing(
	ctx context.Context,
	apiKey *domain.APIKey,
	billingModel string,
	concreteBillingModel string,
	fallbacks ...string,
) (string, *domain.ResolvedPricing) {
	billingModel = strings.TrimSpace(billingModel)
	concreteBillingModel = strings.TrimSpace(concreteBillingModel)
	if apiKey != nil && apiKey.Group != nil && apiKey.Group.Platform == domain.PlatformComposite &&
		concreteBillingModel != "" && billingModel != concreteBillingModel &&
		!s.hasExplicitAdminPricing(ctx, apiKey, billingModel) {
		billingModel = concreteBillingModel
	}

	resolved := s.resolveBillingPricing(ctx, apiKey, billingModel)
	if billingPricingResolvable(resolved) {
		return billingModel, resolved
	}
	for i, fallback := range fallbacks {
		fallback = strings.TrimSpace(fallback)
		if fallback == "" || fallback == billingModel || duplicateBillingFallback(fallbacks[:i], fallback) {
			continue
		}
		fallbackResolved := s.resolveBillingPricing(ctx, apiKey, fallback)
		if billingPricingResolvable(fallbackResolved) {
			return fallback, fallbackResolved
		}
	}
	return billingModel, resolved
}

func duplicateBillingFallback(previous []string, candidate string) bool {
	for _, model := range previous {
		if strings.TrimSpace(model) == candidate {
			return true
		}
	}
	return false
}

func (s *GatewayService) hasExplicitAdminPricing(ctx context.Context, apiKey *domain.APIKey, model string) bool {
	if apiKey == nil || apiKey.Group == nil || strings.TrimSpace(model) == "" {
		return false
	}
	if apiKey.Group.ModelPricingFor(model) != nil {
		return true
	}
	channelService := nilcontract.Normalize[appbilling.ChannelModelPricingReader](s.channelService)
	if channelService == nil && s.resolver != nil {
		channelService = s.resolver.ChannelPricingReader()
	}
	return channelService != nil && channelService.GetChannelModelPricing(ctx, apiKey.Group.ID, model) != nil
}

func (s *GatewayService) resolveBillingPricing(ctx context.Context, apiKey *domain.APIKey, model string) *domain.ResolvedPricing {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil
	}
	if s.resolver != nil {
		var groupID *int64
		var group *domain.Group
		if apiKey != nil && apiKey.Group != nil {
			gid := apiKey.Group.ID
			groupID = &gid
			group = apiKey.Group
		}
		return s.resolver.Resolve(ctx, domain.PricingInput{Model: model, GroupID: groupID, Group: group})
	}
	if s.billingService == nil {
		return nil
	}
	pricing, err := s.billingService.GetModelPricing(model)
	if err != nil {
		return nil
	}
	return &domain.ResolvedPricing{Mode: domain.BillingModeToken, BasePricing: pricing, Source: appbilling.PricingSourceFallback}
}

func billingPricingResolvable(resolved *domain.ResolvedPricing) bool {
	if resolved == nil {
		return false
	}
	return isExplicitAdminPricing(resolved) || resolved.BasePricing != nil ||
		len(resolved.Intervals) > 0 || len(resolved.RequestTiers) > 0
}

func (s *GatewayService) calculateImageCostWithPricing(
	ctx context.Context,
	result *domain.ForwardResult,
	apiKey *domain.APIKey,
	billingModel string,
	multiplier float64,
	pricingAt time.Time,
	resolved *domain.ResolvedPricing,
) *appbilling.CostBreakdown {
	sizeTier := domain.NormalizeImageBillingTierOrDefault(result.ImageSize)
	groupConfig := appbilling.ImagePriceConfigFromAPIKey(apiKey)
	if apiKeyHasConfiguredImagePrice(apiKey, sizeTier) {
		return s.billingService.CalculateImageCost(billingModel, sizeTier, result.ImageCount, groupConfig, multiplier)
	}
	if resolved != nil && (!imageCountBillingApplies(apiKey, result.ImageEndpoint) || resolved.Mode != domain.BillingModeToken) && isExplicitAdminPricing(resolved) && s.resolver != nil && apiKey != nil && apiKey.Group != nil {
		tokens := domain.UsageTokens{
			InputTokens:       result.Usage.InputTokens,
			OutputTokens:      result.Usage.OutputTokens,
			ImageOutputTokens: result.Usage.ImageOutputTokens,
		}
		gid := apiKey.Group.ID
		cost, err := s.billingService.CalculateCostUnified(appbilling.CostInput{
			Ctx:            ctx,
			Model:          billingModel,
			GroupID:        &gid,
			Group:          apiKey.Group,
			Tokens:         tokens,
			RequestCount:   result.ImageCount,
			SizeTier:       sizeTier,
			RateMultiplier: multiplier,
			PricingAt:      pricingAt,
			Resolver:       s.resolver,
			Resolved:       resolved,
		})
		if err != nil {
			logger.LegacyPrintf("service.gateway", "Calculate image token cost failed: %v", err)
			return &appbilling.CostBreakdown{ActualCost: 0}
		}
		return cost
	}

	return s.billingService.CalculateImageCost(billingModel, sizeTier, result.ImageCount, groupConfig, multiplier)
}

func (s *GatewayService) calculateTokenCostWithPricing(
	ctx context.Context,
	result *domain.ForwardResult,
	apiKey *domain.APIKey,
	billingModel string,
	multiplier float64,
	pricingAt time.Time,
	opts *RecordUsageOpts,
	resolved *domain.ResolvedPricing,
) *appbilling.CostBreakdown {
	tokens := result.Usage.BillingUsageTokens()
	var imageRate *float64
	if result.ImageCount > 0 && apiKey != nil && apiKey.Group != nil && apiKey.Group.ImageRateIndependent {
		imageRate = tokenImageRateMultiplier(apiKey, domain.ResolveImageRateMultiplier(apiKey, multiplier))
	}
	var cost *appbilling.CostBreakdown
	var err error

	// Reuse the selected model's pricing for normal and channel billing. The
	// legacy partial-over-threshold path remains separate for Gemini callers.
	useUnified := resolved != nil && s.resolver != nil &&
		(isExplicitAdminPricing(resolved) || opts == nil || opts.LongContextThreshold <= 0 ||
			(apiKey != nil && apiKey.Group != nil && !apiKey.Group.LongContextPricingEnabled))
	if useUnified {
		var groupID *int64
		var group *domain.Group
		if apiKey != nil && apiKey.Group != nil {
			gid := apiKey.Group.ID
			groupID = &gid
			group = apiKey.Group
		}
		cost, err = s.billingService.CalculateCostUnified(appbilling.CostInput{
			Ctx:                 ctx,
			Model:               billingModel,
			GroupID:             groupID,
			Group:               group,
			Tokens:              tokens,
			RequestCount:        1,
			RateMultiplier:      multiplier,
			ImageRateMultiplier: imageRate,
			ReasoningEffort:     paymentapp.DerefStr(result.ReasoningEffort),
			ServiceTier:         paymentapp.DerefStr(result.ServiceTier),
			PricingAt:           pricingAt,
			Resolver:            s.resolver,
			Resolved:            resolved,
		})
	} else if opts != nil && opts.LongContextThreshold > 0 &&
		(apiKey == nil || apiKey.Group == nil || apiKey.Group.LongContextPricingEnabled) {
		// 长上下文双倍计费（如 Gemini 200K 阈值）
		cost, err = s.billingService.CalculateCostWithLongContext(billingModel, tokens, multiplier, opts.LongContextThreshold, opts.LongContextMultiplier)
	} else {
		cost, err = s.billingService.CalculateCostWithServiceTier(billingModel, tokens, multiplier, paymentapp.DerefStr(result.ServiceTier))
	}
	if err != nil {
		logger.LegacyPrintf("service.gateway", "Calculate cost failed: %v", err)
		return &appbilling.CostBreakdown{ActualCost: 0}
	}
	return cost
}

// buildRecordUsageLog 构建使用日志并设置计费模式。
func (s *GatewayService) BuildRecordUsageLog(
	ctx context.Context,
	input *RecordUsageCoreInput,
	result *domain.ForwardResult,
	apiKey *domain.APIKey,
	user *domain.User,
	account *domain.Account,
	subscription *domain.UserSubscription,
	requestedModel string,
	multiplier float64,
	imageMultiplier float64,
	accountRateMultiplier float64,
	billingType int8,
	cacheTTLOverridden bool,
	cost *appbilling.CostBreakdown,
	opts *RecordUsageOpts,
) *domain.UsageLog {
	durationMs := int(result.Duration.Milliseconds())
	requestID := ResolveUsageBillingRequestID(ctx, result.RequestID)
	sentModel := upstreamSentModel(result.Model, result.UpstreamModel)
	if result.GeminiImageOutputObserved && result.ImageCount > 0 && result.Usage.ImageOutputTokens <= 0 && cost != nil && cost.BillingMode == string(domain.BillingModeToken) {
		slog.Warn("gemini_image_output_tokens_missing", "account_id", account.ID, "request_id", requestID, "sent_model", sentModel, "image_count", result.ImageCount, "output_tokens", result.Usage.OutputTokens)
	}
	if result.UpstreamResponseModelConflict {
		slog.Warn("upstream_response_model_conflict",
			"platform", account.Platform,
			"account_id", account.ID,
			"request_id", requestID,
			"sent_model", sentModel,
			"selected_response_model", strings.TrimSpace(result.UpstreamResponseModel),
		)
	}
	usageLog := &domain.UsageLog{
		ReasoningTokens:          result.Usage.ReasoningTokens,
		UserID:                   user.ID,
		APIKeyID:                 apiKey.ID,
		AccountID:                account.ID,
		RequestID:                requestID,
		Model:                    result.Model,
		RequestedModel:           requestedModel,
		UpstreamModel:            appbilling.UsageSentModel(result.UpstreamModel, result.Model, requestedModel, result.HTTPPassthrough),
		UpstreamResponseModel:    appbilling.OptionalTrimmedStringPtr(result.UpstreamResponseModel),
		UpstreamModelMismatch:    UpstreamModelMismatch(sentModel, result.UpstreamResponseModel),
		ReasoningEffort:          result.ReasoningEffort,
		ServiceTier:              result.ServiceTier,
		RequestedReasoningEffort: requestedReasoningEffortForUsage(RequestedReasoningEffortFromContextForModels(ctx, result.UpstreamModel, result.Model), result.ReasoningEffort),
		UpstreamRequestID:        UsageUpstreamRequestIDPtr(account, result.ResponseHeaders, false),
		InboundEndpoint:          appbilling.OptionalTrimmedStringPtr(input.InboundEndpoint),
		UpstreamEndpoint:         appbilling.OptionalTrimmedStringPtr(input.UpstreamEndpoint),
		InputTokens:              result.Usage.InputTokens,
		OutputTokens:             result.Usage.OutputTokens,
		CacheCreationTokens:      result.Usage.CacheCreationInputTokens,
		CacheReadTokens:          result.Usage.CacheReadInputTokens,
		CacheCreation5mTokens:    result.Usage.CacheCreation5mTokens,
		CacheCreation1hTokens:    result.Usage.CacheCreation1hTokens,
		ImageOutputTokens:        result.Usage.ImageOutputTokens,
		RateMultiplier:           multiplier,
		AccountRateMultiplier:    &accountRateMultiplier,
		BillingType:              billingType,
		BillingMode:              resolveBillingMode(result, cost),
		Stream:                   result.Stream,
		DurationMs:               &durationMs,
		FirstTokenMs:             appbilling.UsageFirstTokenMs(result.FirstTokenMs, result.ImageCount),
		ImageCount:               result.ImageCount,
		ImageSize:                appbilling.OptionalTrimmedStringPtr(result.ImageSize),
		ImageInputSize:           appbilling.OptionalTrimmedStringPtr(result.ImageInputSize),
		ImageOutputSize:          appbilling.OptionalTrimmedStringPtr(result.ImageOutputSize),
		ImageSizeSource:          appbilling.OptionalTrimmedStringPtr(result.ImageSizeSource),
		ImageSizeBreakdown:       result.ImageSizeBreakdown,
		CacheTTLOverridden:       cacheTTLOverridden,
		ChannelID:                appbilling.OptionalInt64Ptr(input.ChannelID),
		ModelMappingChain:        appbilling.OptionalTrimmedStringPtr(input.ModelMappingChain),
		UserAgent:                appbilling.OptionalTrimmedStringPtr(input.UserAgent),
		IPAddress:                appbilling.OptionalTrimmedStringPtr(input.IPAddress),
		SessionID:                appbilling.OptionalTrimmedStringPtr(input.SessionID),
		GroupID:                  apiKey.GroupID,
		SubscriptionID:           optionalSubscriptionID(subscription),
		CreatedAt:                time.Now(),
	}
	if input.CyberBlocked {
		usageLog.RequestType = domain.RequestTypeCyberBlocked
	}
	if result.ImageCount > 0 && imageUsageHasIndependentRate(apiKey, cost) {
		usageLog.RateMultiplier = imageMultiplier
	}
	if cost != nil {
		usageLog.InputCost = cost.InputCost
		usageLog.OutputCost = cost.OutputCost
		usageLog.ImageOutputCost = cost.ImageOutputCost
		usageLog.CacheCreationCost = cost.CacheCreationCost
		usageLog.CacheReadCost = cost.CacheReadCost
		usageLog.TotalCost = cost.TotalCost
		usageLog.ActualCost = cost.ActualCost
		usageLog.LongContextBillingApplied = cost.LongContextBillingApplied
	}

	return usageLog
}

// resolveBillingMode 根据计费结果和请求类型确定计费模式。
func resolveBillingMode(result *domain.ForwardResult, cost *appbilling.CostBreakdown) *string {
	var mode string
	switch {
	case cost != nil && cost.BillingMode != "":
		mode = cost.BillingMode
	case result.ImageCount > 0:
		mode = string(domain.BillingModeImage)
	default:
		mode = string(domain.BillingModeToken)
	}
	return &mode
}

func optionalSubscriptionID(subscription *domain.UserSubscription) *int64 {
	if subscription != nil {
		return &subscription.ID
	}
	return nil
}
