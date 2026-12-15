package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/tidwall/gjson"
	"golang.org/x/sync/singleflight"
)

// RateLimitService 处理限流和过载状态管理
type RateLimitService struct {
	balanceAlerts             ports.BalanceAlertSink
	accountRepo               ports.AccountRepository
	usageRepo                 ports.UsageLogRepository
	cfg                       *config.Config
	geminiQuotaService        RateLimitGeminiQuotaReader
	tempUnschedCache          ports.TempUnschedCache
	timeoutCounterCache       ports.TimeoutCounterCache
	openAI403CounterCache     ports.OpenAI403CounterCache
	openAIFailureCounterCache ports.OpenAIFailureCounterCache
	openAIQuotaLimitChecker   ports.OpenAIQuotaLimitChecker
	settingService            RateLimitSettingsReader
	tokenCacheInvalidator     ports.TokenCacheInvalidator
	runtimeBlocker            AccountRuntimeBlocker
	runtimeStateCleaner       ports.AccountRuntimeStateCleaner
	usageCacheMu              sync.RWMutex
	usageCache                map[int64]*GeminiUsageCacheEntry
	usageCacheLastCleanup     time.Time

	// OpenAI Team linked-error fan-out is rare, so keep a small process-local
	// deduplication window instead of adding a hot-path cache dependency.
	openaiTeamLinkedMu         sync.Mutex
	openaiTeamLinkedRecent     map[string]time.Time
	openAIFailurePolicyCache   atomic.Value // *cachedOpenAIFailurePolicySettings
	openAIFailurePolicySF      singleflight.Group
	openAIQuotaCheckSF         singleflight.Group
	oauth401CleanupPolicyCache atomic.Value // *cachedOAuth401CleanupPolicy
	oauth401CleanupPolicySF    singleflight.Group
}

type AccountRuntimeBlocker interface {
	BlockAccountScheduling(account *domain.Account, until time.Time, reason string)
	ClearAccountSchedulingBlock(accountID int64)
}

const (
	openAI403CooldownMinutesDefault = 10
	openAI403DisableThreshold       = 3
	openAI403CounterWindowMinutes   = 180
)

// NewRateLimitService 创建RateLimitService实例
func NewRateLimitService(accountRepo ports.AccountRepository, usageRepo ports.UsageLogRepository, cfg *config.Config, geminiQuotaService RateLimitGeminiQuotaReader, tempUnschedCache ports.TempUnschedCache) *RateLimitService {
	return &RateLimitService{
		accountRepo:        accountRepo,
		usageRepo:          usageRepo,
		cfg:                cfg,
		geminiQuotaService: nilcontract.Normalize(geminiQuotaService),
		tempUnschedCache:   tempUnschedCache,
		usageCache:         make(map[int64]*GeminiUsageCacheEntry),
	}
}

// SetTimeoutCounterCache 设置超时计数器缓存（可选依赖）
func (s *RateLimitService) SetTimeoutCounterCache(cache ports.TimeoutCounterCache) {
	s.timeoutCounterCache = cache
}

// SetOpenAI403CounterCache 设置 OpenAI 403 连续失败计数器（可选依赖）
func (s *RateLimitService) SetOpenAI403CounterCache(cache ports.OpenAI403CounterCache) {
	s.openAI403CounterCache = cache
}

// SetTokenCacheInvalidator 设置 token 缓存清理器（可选依赖）
func (s *RateLimitService) SetTokenCacheInvalidator(invalidator ports.TokenCacheInvalidator) {
	s.tokenCacheInvalidator = invalidator
}

func (s *RateLimitService) SetAccountRuntimeBlocker(blocker AccountRuntimeBlocker) {
	s.runtimeBlocker = blocker
}

func (s *RateLimitService) SetAccountRuntimeStateCleaner(cleaner ports.AccountRuntimeStateCleaner) {
	s.runtimeStateCleaner = cleaner
}

func (s *RateLimitService) SnapshotOpenAIStreamDegradation(accountID int64) (gatewayprotocol.OpenAIStreamDegradationSnapshot, bool) {
	if s == nil || s.runtimeBlocker == nil {
		return gatewayprotocol.OpenAIStreamDegradationSnapshot{}, false
	}
	provider, ok := s.runtimeBlocker.(interface {
		SnapshotOpenAIStreamDegradation(int64) (gatewayprotocol.OpenAIStreamDegradationSnapshot, bool)
	})
	if !ok {
		return gatewayprotocol.OpenAIStreamDegradationSnapshot{}, false
	}
	return provider.SnapshotOpenAIStreamDegradation(accountID)
}

func (s *RateLimitService) IsOpenAIAdvancedSchedulerStickyWeightedEnabled(ctx context.Context) bool {
	if s == nil || s.settingService == nil {
		return false
	}
	settings := LoadOpenAIAdvancedSchedulerRuntimeSettings(ctx, s.settingService.Repository())
	return settings.Enabled && settings.StickyWeightedEnabled
}

func (s *RateLimitService) notifyAccountSchedulingBlocked(account *domain.Account, until time.Time, reason string) {
	if s == nil || s.runtimeBlocker == nil || account == nil {
		return
	}
	s.runtimeBlocker.BlockAccountScheduling(account, until, reason)
}

func (s *RateLimitService) notifyAccountSchedulingBlockCleared(accountID int64) {
	if s == nil || s.runtimeBlocker == nil || accountID <= 0 {
		return
	}
	s.runtimeBlocker.ClearAccountSchedulingBlock(accountID)
}

const (
	ErrorPolicyNone            domain.ErrorPolicyResult = iota // 未命中任何策略，继续默认逻辑
	ErrorPolicySkipped                                         // 自定义错误码开启但未命中，跳过处理
	ErrorPolicyMatched                                         // 自定义错误码命中，应停止调度
	ErrorPolicyTempUnscheduled                                 // 临时不可调度规则命中
)

// CheckErrorPolicy 检查自定义错误码和临时不可调度规则。
// 自定义错误码开启时覆盖后续所有逻辑（包括临时不可调度）。
func (s *RateLimitService) CheckErrorPolicy(ctx context.Context, account *domain.Account, statusCode int, responseBody []byte, requestedModel ...string) domain.ErrorPolicyResult {
	ctx = withTempUnschedulableModel(ctx, requestedModel)
	if statusCode == http.StatusTooManyRequests && account.BypassesLocalOpenAI429SchedulingBlocks() {
		return ErrorPolicySkipped
	}
	if account.IsCustomErrorCodesEnabled() {
		if account.ShouldHandleErrorCode(statusCode) {
			return ErrorPolicyMatched
		}
		slog.Info("account_error_code_skipped", "account_id", account.ID, "status_code", statusCode)
		return ErrorPolicySkipped
	}
	if account.IsPoolMode() {
		// 池模式只跳过默认账号状态处理；管理员显式配置的临时不可调度规则仍应生效。
		// 401 只在非凭据级且命中显式模型级规则时由规则处理，其余保留现有认证错误语义。
		if TempUnschedRulesApply(account, statusCode, responseBody, TempUnschedulableModel(ctx, nil)) &&
			s.TryTempUnschedulable(ctx, account, statusCode, responseBody) {
			return ErrorPolicyTempUnscheduled
		}
		return ErrorPolicySkipped
	}
	if s.TryTempUnschedulable(ctx, account, statusCode, responseBody, FirstRequestedModel(requestedModel)) {
		return ErrorPolicyTempUnscheduled
	}
	return ErrorPolicyNone
}

// HandleUpstreamError 处理上游错误响应，标记账号状态
// 返回是否应该停止该账号的调度
func (s *RateLimitService) HandleUpstreamError(ctx context.Context, account *domain.Account, statusCode int, headers http.Header, responseBody []byte, requestedModel ...string) (shouldDisable bool) {
	if gatewayprotocol.IsOpenAIWorkspaceIPDenied(account, statusCode, responseBody) {
		return false
	}
	ctx = withTempUnschedulableModel(ctx, requestedModel)
	s.MaybeHandleOpenAITeamLinkedError(ctx, account, statusCode, responseBody)
	if s.TryAutoDeleteOAuthAccountOnAuthError(ctx, account, statusCode, responseBody) {
		return true
	}
	if s.HandleUpstreamInsufficientBalance(ctx, account, statusCode, responseBody) {
		return true
	}
	if statusCode == http.StatusTooManyRequests && account.BypassesLocalOpenAI429SchedulingBlocks() {
		return false
	}
	customErrorCodesEnabled := account.IsCustomErrorCodesEnabled()

	// 池模式默认不标记本地账号状态；但管理员显式配置的临时不可调度规则优先。
	// 401 只在非凭据级且命中显式模型级规则时由规则处理，其余保留池模式现有的认证处理。
	if account.IsPoolMode() && !customErrorCodesEnabled {
		if TempUnschedRulesApply(account, statusCode, responseBody, TempUnschedulableModel(ctx, nil)) &&
			s.TryTempUnschedulable(ctx, account, statusCode, responseBody) {
			return true
		}
		slog.Info("pool_mode_error_skipped", "account_id", account.ID, "status_code", statusCode)
		return false
	}

	// apikey 类型账号：检查自定义错误码配置
	// 如果启用且错误码不在列表中，则不处理（不停止调度、不标记限流/过载）
	if !account.ShouldHandleErrorCode(statusCode) {
		slog.Info("account_error_code_skipped", "account_id", account.ID, "status_code", statusCode)
		return false
	}
	if len(requestedModel) > 0 && s.HandleUpstreamModelNotFound(ctx, account, requestedModel[0], statusCode, responseBody) {
		return true
	}

	// Anthropic official 5h / 7d window exhaustion is a hard account limit.
	// It must take precedence over user-configured 429 temp-unsched rules,
	// otherwise a broad "rate limit" keyword rule can shorten a multi-hour
	// cooldown to a local temporary pause.
	if statusCode == http.StatusTooManyRequests && account.Platform == domain.PlatformAnthropic {
		s.samplePassiveUsageFromHeaders(ctx, account, headers)
		creditsRequired := s.persistAnthropicFableCreditsRequired(ctx, account, headers, responseBody, FirstRequestedModel(requestedModel))
		// 7d_oi 是 Fable 模型专属的 7d 窗口：只标记模型级限流，账号对其他模型仍可调度。
		fableLimited := s.persistAnthropicFableWindowLimit(ctx, account, headers)
		if s.persistAnthropicExhaustedWindowLimit(ctx, account, headers) {
			return false
		}
		if creditsRequired || fableLimited {
			return false
		}
	}

	// 先尝试临时不可调度规则（401 仅限非凭据级且命中显式模型级规则）
	// 如果匹配成功，直接返回，不执行后续禁用逻辑
	if TempUnschedRulesApply(account, statusCode, responseBody, TempUnschedulableModel(ctx, requestedModel)) {
		if s.TryTempUnschedulable(ctx, account, statusCode, responseBody, FirstRequestedModel(requestedModel)) {
			return true
		}
	}

	upstreamMsg := strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(responseBody))
	upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(upstreamMsg)
	if upstreamMsg != "" {
		upstreamMsg = gatewayprotocol.TruncateForLog([]byte(upstreamMsg), 512)
	}

	if account.IsBedrock() {
		if handled, disable := s.handleBedrockUpstreamError(ctx, account, statusCode, upstreamMsg, FirstRequestedModel(requestedModel)); handled {
			return disable
		}
	}

	switch statusCode {
	case 400:
		// "organization has been disabled" → 永久禁用
		if strings.Contains(strings.ToLower(upstreamMsg), "organization has been disabled") {
			msg := "Organization disabled (400): " + upstreamMsg
			s.handleAuthError(ctx, account, msg)
			shouldDisable = true
		} else if account.Platform == domain.PlatformAnthropic && strings.Contains(strings.ToLower(upstreamMsg), "credit balance") {
			// Anthropic API key 余额不足（语义等同 402），停止调度
			msg := "Credit balance exhausted (400): " + upstreamMsg
			s.handleAuthError(ctx, account, msg)
			shouldDisable = true
		} else if strings.Contains(strings.ToLower(upstreamMsg), "identity verification is required") {
			// KYC 身份验证要求 → 永久禁用，账号需完成身份验证后才能恢复
			msg := "Identity verification required (400): " + upstreamMsg
			s.handleAuthError(ctx, account, msg)
			shouldDisable = true
		}
		// 其他 400 错误（如参数问题）不处理，不禁用账号
	case 401:
		// 外审第9轮:Spark 影子无独立凭据,401 是母账号 token 问题——失效缓存 / refresh_token 判断 /
		// 永久禁用 / 临时不可调度都必须落到凭据 owner(母账号),否则影子(无 refresh_token)必中
		// "refresh_token missing"永久禁用分支、母账号 token cache 也不会被清,把母账号可恢复的 token
		// 问题变成影子永久死亡。母账号被标记 temp-unschedulable 后由 parentHealthyForShadow 级联排除影子。
		// 非影子时 resolveCredentialAccount 返回自身;母账号缺失/损坏(orphan 影子,罕见)时回退到原 account。
		authAccount := account
		if resolved, rerr := gatewayprotocol.ResolveCredentialAccount(ctx, s.accountRepo, account); rerr == nil && resolved != nil {
			authAccount = resolved
		}
		// OpenAI: token_invalidated / token_revoked 表示 token 被永久作废（非过期），直接标记 error
		openai401Code := gatewayprotocol.ExtractUpstreamErrorCode(responseBody)
		if authAccount.Platform == domain.PlatformOpenAI && (openai401Code == "token_invalidated" || openai401Code == "token_revoked") {
			msg := "Token revoked (401): account authentication permanently revoked"
			if upstreamMsg != "" {
				msg = "Token revoked (401): " + upstreamMsg
			}
			s.handleAuthError(ctx, authAccount, msg)
			shouldDisable = true
			break
		}
		// OpenAI: {"detail":"Unauthorized"} 表示 token 完全无效（非标准 OpenAI 错误格式），直接标记 error
		if authAccount.Platform == domain.PlatformOpenAI && gjson.GetBytes(responseBody, "detail").String() == "Unauthorized" {
			msg := "Unauthorized (401): account authentication failed permanently"
			if upstreamMsg != "" {
				msg = "Unauthorized (401): " + upstreamMsg
			}
			s.handleAuthError(ctx, authAccount, msg)
			shouldDisable = true
			break
		}
		// OAuth 账号在 401 错误时临时不可调度（给 token 刷新窗口）；非 OAuth 账号保持原有 SetError 行为。
		if authAccount.Type == domain.AccountTypeOAuth {
			// 1. 失效缓存
			if s.tokenCacheInvalidator != nil {
				if err := s.tokenCacheInvalidator.InvalidateToken(ctx, authAccount); err != nil {
					slog.Warn("oauth_401_invalidate_cache_failed", "account_id", authAccount.ID, "error", err)
				}
			}
			// 缺少 refresh_token 的 OAuth 账号无法在冷却期内自愈（后台刷新服务也会跳过），
			// 直接走 SetError 永久禁用，避免冷却结束后再被选中产生一发无意义的 502。
			if strings.TrimSpace(authAccount.GetCredential("refresh_token")) == "" {
				msg := "Authentication failed (401): refresh_token missing, cannot recover"
				if upstreamMsg != "" {
					msg = "OAuth 401 (no refresh_token): " + upstreamMsg
				}
				s.handleAuthError(ctx, authAccount, msg)
				shouldDisable = true
				break
			}
			// 2. 临时不可调度，替代 SetError（保持 status=active 让刷新服务能拾取）
			// 注意：此处不再写回 account.Credentials/expires_at。
			// 原实现使用请求开始时的 account 快照整列覆盖 credentials JSONB（见
			// persistAccountCredentials → accountRepository.UpdateCredentials → SetCredentials），
			// 在另一个 worker 刚刷新完 refresh_token 的窄窗口内会把新 refresh_token 回滚为旧值，
			// 导致下一周期用旧 refresh_token 调上游拿到 invalid_grant 后，
			// tryRecoverFromRefreshRace 重读 DB 发现 currentRT == usedRT 也救不回来，账号被错误 disable。
			// 这里仅依赖 InvalidateToken + SetTempUnschedulable 让账号在冷却期内不被调度，
			// 冷却结束后由 token_provider 的 NeedsRefresh / token_refresh_service 走带分布式锁的正路刷新。
			msg := "Authentication failed (401): invalid or expired credentials"
			if upstreamMsg != "" {
				msg = "OAuth 401: " + upstreamMsg
			}
			if authAccount.Platform == domain.PlatformAntigravity {
				extraUpdates := gatewayprotocol.AntigravityForceTokenRefreshExtra("401_invalid")
				if err := s.accountRepo.UpdateExtra(ctx, authAccount.ID, extraUpdates); err != nil {
					slog.Warn("antigravity_401_force_refresh_mark_failed", "account_id", authAccount.ID, "error", err)
				} else {
					if authAccount.Extra == nil {
						authAccount.Extra = make(map[string]any, len(extraUpdates))
					}
					for k, v := range extraUpdates {
						authAccount.Extra[k] = v
					}
					slog.Info("antigravity_401_force_refresh_marked", "account_id", authAccount.ID)
				}
			}
			if !GlobalTempUnschedulableEnabled(ctx, s.settingService) {
				shouldDisable = true
				break
			}
			cooldownMinutes := s.cfg.RateLimit.OAuth401CooldownMinutes
			if cooldownMinutes <= 0 {
				cooldownMinutes = 10
			}
			until := time.Now().Add(time.Duration(cooldownMinutes) * time.Minute)
			s.notifyAccountSchedulingBlocked(authAccount, until, "oauth_401")
			if err := s.accountRepo.SetTempUnschedulable(ctx, authAccount.ID, until, msg); err != nil {
				slog.Warn("oauth_401_set_temp_unschedulable_failed", "account_id", authAccount.ID, "error", err)
			}
			shouldDisable = true
		} else {
			// 非 OAuth：保持 SetError 行为
			msg := "Authentication failed (401): invalid or expired credentials"
			if upstreamMsg != "" {
				msg = "Authentication failed (401): " + upstreamMsg
			}
			s.handleAuthError(ctx, authAccount, msg)
			shouldDisable = true
		}
	case 402:
		// OpenAI: deactivated_workspace 表示工作区已停用，直接标记 error
		if account.Platform == domain.PlatformOpenAI && gatewayprotocol.IsOpenAIWorkspaceDeactivatedError(statusCode, responseBody) {
			msg := "Workspace deactivated (402): workspace has been deactivated"
			s.handleAuthError(ctx, account, msg)
			shouldDisable = true
			break
		}
		// 支付要求：余额不足或计费问题，停止调度
		msg := "Payment required (402): insufficient balance or billing issue"
		if upstreamMsg != "" {
			msg = "Payment required (402): " + upstreamMsg
		}
		s.handleAuthError(ctx, account, msg)
		shouldDisable = true
	case 403:
		logger.LegacyPrintf(
			"service.ratelimit",
			"[HandleUpstreamErrorRaw] account_id=%d platform=%s type=%s status=403 request_id=%s cf_ray=%s upstream_msg=%s raw_body=%s",
			account.ID,
			account.Platform,
			account.Type,
			strings.TrimSpace(headers.Get("x-request-id")),
			strings.TrimSpace(headers.Get("cf-ray")),
			upstreamMsg,
			gatewayprotocol.TruncateForLog(responseBody, 1024),
		)
		shouldDisable = s.Handle403(ctx, account, upstreamMsg, responseBody)
	case 429:
		s.Handle429(ctx, account, headers, responseBody, FirstRequestedModel(requestedModel))
		shouldDisable = false
	case 529:
		s.Handle529(ctx, account)
		shouldDisable = false
	default:
		// 自定义错误码启用时：在列表中的错误码都应该停止调度
		if customErrorCodesEnabled {
			msg := "Custom error code triggered"
			if upstreamMsg != "" {
				msg = upstreamMsg
			}
			s.handleCustomErrorCode(ctx, account, statusCode, msg)
			shouldDisable = true
		} else if statusCode >= 500 {
			// 未启用自定义错误码时：仅记录5xx错误
			slog.Warn("account_upstream_error", "account_id", account.ID, "status_code", statusCode)
			shouldDisable = false
		}
	}

	return shouldDisable
}

func (s *RateLimitService) HandleUpstreamInsufficientBalance(ctx context.Context, account *domain.Account, statusCode int, responseBody []byte) bool {
	if s == nil || account == nil {
		return false
	}
	// Pool mode keeps default upstream failures request-local. An explicitly configured
	// custom error code is still evaluated by HandleUpstreamError after this helper.
	autoDisable := !account.IsPoolMode() && account.AutoDisableOnUpstreamInsufficientBalanceEnabled()
	if s.balanceAlerts != nil && s.balanceAlerts.BalanceAlertsEnabled() {
		// Only a bounded sample is needed for advisory classification. Preserve
		// the full original input when the scheduling policy also needs it.
		if !autoDisable && len(responseBody) > 64<<10 {
			responseBody = responseBody[:64<<10]
		}
		insufficient, alert := gatewayprotocol.ClassifyUpstreamBillingError(statusCode, responseBody)
		if alert {
			s.balanceAlerts.NotifyBalance(account.ID)
		}
		if !autoDisable || !insufficient {
			return false
		}
	} else if !autoDisable || !gatewayprotocol.IsUpstreamInsufficientBalanceError(statusCode, responseBody) {
		return false
	}
	if !account.Schedulable {
		return true
	}

	upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(responseBody)))
	upstreamMsg = gatewayprotocol.TruncateForLog([]byte(upstreamMsg), 512)
	if s.accountRepo == nil {
		slog.Warn("account_auto_disable_insufficient_balance_repo_unavailable",
			"account_id", account.ID,
			"status_code", statusCode,
			"upstream_message", upstreamMsg,
		)
		return true
	}
	if err := s.accountRepo.SetSchedulable(ctx, account.ID, false); err != nil {
		slog.Warn("account_auto_disable_insufficient_balance_failed",
			"account_id", account.ID,
			"status_code", statusCode,
			"upstream_message", upstreamMsg,
			"error", err,
		)
		return true
	}

	s.notifyAccountSchedulingBlocked(account, time.Time{}, "upstream_insufficient_balance")
	slog.Warn("account_auto_disabled_insufficient_balance",
		"account_id", account.ID,
		"status_code", statusCode,
		"upstream_message", upstreamMsg,
	)
	return true
}

// handleAuthError 处理认证类错误(401/403)，停止账号调度
func (s *RateLimitService) handleAuthError(ctx context.Context, account *domain.Account, errorMsg string) {
	s.notifyAccountSchedulingBlocked(account, time.Time{}, "auth_error")
	if err := s.accountRepo.SetError(ctx, account.ID, errorMsg); err != nil {
		slog.Warn("account_set_error_failed", "account_id", account.ID, "error", err)
		return
	}
	slog.Warn("account_disabled_auth_error", "account_id", account.ID, "error", errorMsg)
}

func BuildForbiddenErrorMessage(prefix string, upstreamMsg string, responseBody []byte, fallback string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix != "" && !strings.HasSuffix(prefix, " ") {
		prefix += " "
	}

	if msg := strings.TrimSpace(upstreamMsg); msg != "" {
		return prefix + msg
	}

	rawBody := bytes.TrimSpace(responseBody)
	if len(rawBody) > 0 {
		if json.Valid(rawBody) {
			var compact bytes.Buffer
			if err := json.Compact(&compact, rawBody); err == nil {
				return prefix + gatewayprotocol.TruncateForLog(compact.Bytes(), 512)
			}
		}
		return prefix + gatewayprotocol.TruncateForLog(rawBody, 512)
	}

	return prefix + fallback
}

// handle403 处理 403 Forbidden 错误
// Antigravity 平台区分 validation/violation/generic 三种类型，均 SetError 永久禁用；
// 其他平台保持原有 SetError 行为。
func (s *RateLimitService) Handle403(ctx context.Context, account *domain.Account, upstreamMsg string, responseBody []byte) (shouldDisable bool) {
	// Cloudflare bot rejection is an edge failure, not an account fault.
	if isCloudflareBotBlockResponse(responseBody) {
		return false
	}
	if isKimiConcurrencyLimit403(account, upstreamMsg) {
		s.apply429FallbackRateLimit(ctx, account, "cn_concurrency_limit")
		return false
	}
	if isCodingPlanQuotaExhausted403(account, responseBody, upstreamMsg) {
		if !s.cooldownCodingPlanQuotaSnapshot(ctx, account) {
			s.apply429FallbackRateLimit(ctx, account, "cn_quota_exhausted")
		}
		return false
	}
	if account.Platform == domain.PlatformAntigravity {
		return s.handleAntigravity403(ctx, account, upstreamMsg, responseBody)
	}
	if account.Platform == domain.PlatformOpenAI {
		return s.handleOpenAI403(ctx, account, upstreamMsg, responseBody)
	}
	// 非 Antigravity 平台：保持原有行为
	msg := BuildForbiddenErrorMessage(
		"Access forbidden (403):",
		upstreamMsg,
		responseBody,
		"account may be suspended or lack permissions",
	)
	s.handleAuthError(ctx, account, msg)
	return true
}

func (s *RateLimitService) handleOpenAI403(ctx context.Context, account *domain.Account, upstreamMsg string, responseBody []byte) (shouldDisable bool) {
	// HTML 403 pages are emitted by proxies or CDNs before OpenAI evaluates
	// credentials. Keep request failover intact, but do not turn an endpoint or
	// network rejection into account-level state.
	if gatewayprotocol.IsHTMLResponse(responseBody) {
		slog.Warn(
			"openai_403_html_body_skips_account_penalty",
			"account_id", account.ID,
			"upstream_message", upstreamMsg,
		)
		return false
	}

	msg := BuildForbiddenErrorMessage(
		"Access forbidden (403):",
		upstreamMsg,
		responseBody,
		"account may be suspended or lack permissions",
	)

	if account.Type != domain.AccountTypeOAuth {
		s.handleAuthError(ctx, account, msg)
		return true
	}

	count := int64(1)
	if s.openAI403CounterCache == nil {
		slog.Warn("openai_403_counter_unavailable", "account_id", account.ID)
	} else {
		var err error
		count, err = s.openAI403CounterCache.IncrementOpenAI403Count(ctx, account.ID, openAI403CounterWindowMinutes)
		if err != nil {
			slog.Warn("openai_403_increment_failed", "account_id", account.ID, "error", err)
			count = 1
		}
	}
	if !GlobalTempUnschedulableEnabled(ctx, s.settingService) {
		return true
	}

	until := time.Now().Add(time.Duration(openAI403CooldownMinutesDefault) * time.Minute)
	thresholdReached := count >= openAI403DisableThreshold
	if thresholdReached {
		msg = fmt.Sprintf("%s | consecutive_403=%d/%d", msg, count, openAI403DisableThreshold)
	}
	reason := fmt.Sprintf("OpenAI OAuth 403 temporary cooldown (%d/%d): %s", count, openAI403DisableThreshold, msg)
	if thresholdReached {
		reason = fmt.Sprintf("OpenAI OAuth 403 temporary cooldown threshold reached (%d/%d): %s", count, openAI403DisableThreshold, msg)
	}
	s.notifyAccountSchedulingBlocked(account, until, "openai_403_temp")
	if err := s.accountRepo.SetTempUnschedulable(ctx, account.ID, until, reason); err != nil {
		slog.Warn("openai_403_set_temp_unschedulable_failed", "account_id", account.ID, "error", err)
		return true
	}

	slog.Warn(
		"openai_403_temp_unschedulable",
		"account_id", account.ID,
		"until", until,
		"count", count,
		"threshold", openAI403DisableThreshold,
		"threshold_reached", thresholdReached,
	)
	return true
}

// handleAntigravity403 处理 Antigravity 平台的 403 错误
// validation（需要验证）→ 永久 SetError（需人工去 Google 验证后恢复）
// violation（违规封号）→ 永久 SetError（需人工处理）
// generic（通用禁止）→ 永久 SetError
func (s *RateLimitService) handleAntigravity403(ctx context.Context, account *domain.Account, upstreamMsg string, responseBody []byte) (shouldDisable bool) {
	fbType := gatewayprotocol.ClassifyForbiddenType(string(responseBody))

	switch fbType {
	case gatewayprotocol.ForbiddenTypeValidation:
		// VALIDATION_REQUIRED: 永久禁用，需人工去 Google 验证后手动恢复
		msg := BuildForbiddenErrorMessage(
			"Validation required (403):",
			upstreamMsg,
			responseBody,
			"account needs Google verification",
		)
		if validationURL := gatewayprotocol.ExtractValidationURL(string(responseBody)); validationURL != "" {
			msg += " | validation_url: " + validationURL
		}
		s.handleAuthError(ctx, account, msg)
		return true

	case gatewayprotocol.ForbiddenTypeViolation:
		// 违规封号: 永久禁用，需人工处理
		msg := BuildForbiddenErrorMessage(
			"Account violation (403):",
			upstreamMsg,
			responseBody,
			"terms of service violation",
		)
		s.handleAuthError(ctx, account, msg)
		return true

	default:
		// 通用 403: 保持原有行为
		msg := BuildForbiddenErrorMessage(
			"Access forbidden (403):",
			upstreamMsg,
			responseBody,
			"account may be suspended or lack permissions",
		)
		s.handleAuthError(ctx, account, msg)
		return true
	}
}

// handleCustomErrorCode 处理自定义错误码，停止账号调度
func (s *RateLimitService) handleCustomErrorCode(ctx context.Context, account *domain.Account, statusCode int, errorMsg string) {
	msg := "Custom error code " + strconv.Itoa(statusCode) + ": " + errorMsg
	s.notifyAccountSchedulingBlocked(account, time.Time{}, "custom_error_code")
	if err := s.accountRepo.SetError(ctx, account.ID, msg); err != nil {
		slog.Warn("account_set_error_failed", "account_id", account.ID, "status_code", statusCode, "error", err)
		return
	}
	slog.Warn("account_disabled_custom_error", "account_id", account.ID, "status_code", statusCode, "error", errorMsg)
}

func FirstRequestedModel(models []string) string {
	if len(models) == 0 {
		return ""
	}
	return strings.TrimSpace(models[0])
}

// handle529 处理529过载错误
// 根据配置决定是否暂停账号调度及冷却时长
func (s *RateLimitService) Handle529(ctx context.Context, account *domain.Account) {
	var settings *domain.OverloadCooldownSettings
	if s.settingService != nil {
		var err error
		settings, err = s.settingService.GetOverloadCooldownSettings(ctx)
		if err != nil {
			slog.Warn("overload_settings_read_failed", "account_id", account.ID, "error", err)
			settings = nil
		}
	}
	// 回退到配置文件
	if settings == nil {
		cooldown := s.cfg.RateLimit.OverloadCooldownMinutes
		if cooldown <= 0 {
			cooldown = 10
		}
		settings = &domain.OverloadCooldownSettings{Enabled: true, CooldownMinutes: cooldown}
	}

	if !settings.Enabled {
		slog.Info("account_529_ignored", "account_id", account.ID, "reason", "overload_cooldown_disabled")
		return
	}

	cooldownMinutes := settings.CooldownMinutes
	if cooldownMinutes <= 0 {
		cooldownMinutes = 10
	}

	until := time.Now().Add(time.Duration(cooldownMinutes) * time.Minute)
	s.notifyAccountSchedulingBlocked(account, until, "529")
	if err := s.accountRepo.SetOverloaded(ctx, account.ID, until); err != nil {
		slog.Warn("overload_set_failed", "account_id", account.ID, "error", err)
		return
	}

	slog.Info("account_overloaded", "account_id", account.ID, "until", until)
}

// HandleAuthError exposes the existing account credential error policy.
func (s *RateLimitService) HandleAuthError(ctx context.Context, account *domain.Account, errorMsg string) {
	s.handleAuthError(ctx, account, errorMsg)
}

// HasAccountRepository reports whether central account persistence is configured.
func (s *RateLimitService) HasAccountRepository() bool { return s.accountRepo != nil }

func (s *RateLimitService) PersistOpenAI429PlanType(ctx context.Context, account *domain.Account, responseBody []byte) {
	PersistOpenAI429PlanType(ctx, s.accountRepo, account, responseBody)
}

// SettingRepository exposes the already-injected read port to scheduler policy loaders.
func (s *RateLimitService) SettingRepository() ports.SettingRepository {
	if s == nil || s.settingService == nil {
		return nil
	}
	return s.settingService.Repository()
}

type RateLimitGeminiQuotaReader interface {
	CooldownForAccount(ctx context.Context, account *domain.Account) time.Duration
	QuotaForAccount(ctx context.Context, account *domain.Account) (domain.GeminiQuota, bool)
}

type RateLimitSettingsReader interface {
	GetOAuth401CleanupSettings(ctx context.Context) (*domain.OAuth401CleanupSettings, error)
	GetOverloadCooldownSettings(ctx context.Context) (*domain.OverloadCooldownSettings, error)
	GetRateLimit429CooldownSettings(ctx context.Context) (*domain.RateLimit429CooldownSettings, error)
	GetStreamTimeoutSettings(ctx context.Context) (*domain.StreamTimeoutSettings, error)
	IsGlobalTempUnschedulableEnabled(ctx context.Context) bool
	Repository() ports.SettingRepository
}
