package gateway

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	vertexupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/vertex"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
)

func (s *GatewayService) listSchedulableAccounts(ctx context.Context, groupID *int64, platform string, hasForcePlatform bool) ([]domain.Account, bool, error) {
	if routing.CompositePoolActive(ctx) {
		return s.listGenericCompositePoolAccounts(ctx, groupID)
	}
	if s.schedulerSnapshot != nil {
		accounts, useMixed, err := s.schedulerSnapshot.ListSchedulableAccounts(ctx, groupID, platform, hasForcePlatform)
		if err == nil {
			accounts = gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacityBatch(ctx, accounts)
			slog.Debug("account_scheduling_list_snapshot",
				"group_id", gatewayprotocol.DerefGroupID(groupID),
				"platform", platform,
				"use_mixed", useMixed,
				"count", len(accounts))
			if slog.Default().Enabled(ctx, slog.LevelDebug) {
				for _, acc := range accounts {
					slog.Debug("account_scheduling_account_detail",
						"account_id", acc.ID,
						"name", acc.Name,
						"platform", acc.Platform,
						"type", acc.Type,
						"status", acc.Status,
						"tls_fingerprint", acc.IsTLSFingerprintEnabled())
				}
			}
		}
		return accounts, useMixed, err
	}
	useMixed := (platform == domain.PlatformAnthropic || platform == domain.PlatformGemini) && !hasForcePlatform
	if useMixed {
		platforms := []string{platform, domain.PlatformAntigravity}
		var accounts []domain.Account
		var err error
		if groupID != nil {
			accounts, err = s.accountRepo.ListSchedulableByGroupIDAndPlatforms(ctx, *groupID, platforms)
		} else if s.cfg.UsesSharedSimpleModePool() {
			accounts, err = s.accountRepo.ListSchedulableByPlatforms(ctx, platforms)
		} else {
			accounts, err = s.accountRepo.ListSchedulableUngroupedByPlatforms(ctx, platforms)
		}
		if err != nil {
			slog.Debug("account_scheduling_list_failed",
				"group_id", gatewayprotocol.DerefGroupID(groupID),
				"platform", platform,
				"error", err)
			return nil, useMixed, err
		}
		filtered := filterSchedulingAccounts(accounts, func(acc *domain.Account) bool {
			return acc.Platform != domain.PlatformAntigravity || acc.IsMixedSchedulingEnabled()
		})
		slog.Debug("account_scheduling_list_mixed",
			"group_id", gatewayprotocol.DerefGroupID(groupID),
			"platform", platform,
			"raw_count", len(accounts),
			"filtered_count", len(filtered))
		if slog.Default().Enabled(ctx, slog.LevelDebug) {
			for _, acc := range filtered {
				slog.Debug("account_scheduling_account_detail",
					"account_id", acc.ID,
					"name", acc.Name,
					"platform", acc.Platform,
					"type", acc.Type,
					"status", acc.Status,
					"tls_fingerprint", acc.IsTLSFingerprintEnabled())
			}
		}
		return gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacityBatch(ctx, filtered), useMixed, nil
	}

	var accounts []domain.Account
	var err error
	if s.cfg.UsesSharedSimpleModePool() {
		accounts, err = s.accountRepo.ListSchedulableByPlatform(ctx, platform)
	} else if groupID != nil {
		accounts, err = s.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, *groupID, platform)
		// 分组内无账号则返回空列表，由上层处理错误，不再回退到全平台查询
	} else {
		accounts, err = s.accountRepo.ListSchedulableUngroupedByPlatform(ctx, platform)
	}
	if err != nil {
		slog.Debug("account_scheduling_list_failed",
			"group_id", gatewayprotocol.DerefGroupID(groupID),
			"platform", platform,
			"error", err)
		return nil, useMixed, err
	}
	slog.Debug("account_scheduling_list_single",
		"group_id", gatewayprotocol.DerefGroupID(groupID),
		"platform", platform,
		"count", len(accounts))
	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		for _, acc := range accounts {
			slog.Debug("account_scheduling_account_detail",
				"account_id", acc.ID,
				"name", acc.Name,
				"platform", acc.Platform,
				"type", acc.Type,
				"status", acc.Status,
				"tls_fingerprint", acc.IsTLSFingerprintEnabled())
		}
	}
	return gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacityBatch(ctx, accounts), useMixed, nil
}

// Keep a read-only view when every account qualifies. Only copy the surviving
// prefix when a filter actually drops an account; never overwrite the source.
func filterSchedulingAccounts(accounts []domain.Account, keep func(*domain.Account) bool) []domain.Account {
	var filtered []domain.Account
	for i := range accounts {
		if !keep(&accounts[i]) {
			if filtered == nil {
				filtered = make([]domain.Account, 0, len(accounts)-1)
				filtered = append(filtered, accounts[:i]...)
			}
			continue
		}
		if filtered != nil {
			filtered = append(filtered, accounts[i])
		}
	}
	if filtered == nil {
		return accounts
	}
	return filtered
}

func (s *GatewayService) withGatewaySchedulerCandidateFilter(ctx context.Context, platform string, useMixed bool, requestedModel string) context.Context {
	requestCtx := ctx
	ctx = scheduler.WithSchedulerCandidatePredicate(ctx, func(account *domain.Account) bool {
		if !s.isGatewayAccountProfitEligible(requestCtx, account) {
			return false
		}
		if !s.isAccountAllowedForPlatform(ctx, account, platform, useMixed) {
			return false
		}
		if requestedModel != "" && !s.isModelSupportedByAccountWithContext(requestCtx, account, requestedModel) {
			return false
		}
		return s.isAccountSchedulableForModelSelection(requestCtx, account, requestedModel) &&
			s.isAccountSchedulableForQuota(account)
	})
	return scheduler.WithSchedulerCandidateBatchPredicate(ctx, func(accounts []*domain.Account) []bool {
		filterCtx := s.prefetchSchedulingLimits(requestCtx, len(accounts), func(i int) *domain.Account {
			return accounts[i]
		})
		matches := make([]bool, len(accounts))
		for i, account := range accounts {
			matches[i] = account != nil &&
				s.isAccountSchedulableForWindowCost(filterCtx, account, false) &&
				s.isAccountSchedulableForRPM(filterCtx, account, false)
		}
		return matches
	})
}

// IsSingleAntigravityAccountGroup 检查指定分组是否只有一个 antigravity 平台的可调度账号。
// 用于 Handler 层在首次请求时提前设置 SingleAccountRetry context，
// 避免单账号分组收到 503 时错误地设置模型限流标记导致后续请求连续快速失败。
func (s *GatewayService) IsSingleAntigravityAccountGroup(ctx context.Context, groupID *int64) bool {
	accounts, _, err := s.listSchedulableAccounts(ctx, groupID, domain.PlatformAntigravity, true)
	if err != nil {
		return false
	}
	return len(accounts) == 1
}

// Filter before load checks and slot acquisition. Keep the incompatibility
// signal request-local, including when the candidate index filters the pool.
type interactionSelectionKey struct{}

func WithGeminiInteractionSelection(ctx context.Context) (context.Context, *atomic.Bool) {
	skipped := new(atomic.Bool)
	return context.WithValue(ctx, interactionSelectionKey{}, skipped), skipped
}

func (s *GatewayService) isAccountAllowedForPlatform(ctx context.Context, account *domain.Account, platform string, useMixed bool) bool {
	if platform == domain.PlatformGemini && ctx != nil {
		if skipped, ok := ctx.Value(interactionSelectionKey{}).(*atomic.Bool); ok && !geminiupstream.IsGeminiInteractionsSupportedAccount(account) {
			skipped.Store(true)
			return false
		}
	}
	if routing.CompositePoolActive(ctx) {
		return compositeAccountServable(ctx, account) && routing.CompositeSchedulingPlatformMatchesAccount(ctx, account, platform)
	}
	if account == nil {
		return false
	}
	if useMixed {
		if account.Platform == platform {
			return true
		}
		return account.Platform == domain.PlatformAntigravity && account.IsMixedSchedulingEnabled()
	}
	return account.Platform == platform
}

func (s *GatewayService) isAccountSchedulableForSelection(ctx context.Context, account *domain.Account) bool {
	if account == nil {
		return false
	}
	return account.IsSchedulableWithContext(ctx)
}

func (s *GatewayService) isAccountSchedulableForModelSelection(ctx context.Context, account *domain.Account, requestedModel string) bool {
	if scheduler.ShouldAutoPauseOllamaAccountByQuota(ctx, account) {
		return false
	}
	if account == nil {
		return false
	}
	return account.IsSchedulableForModelWithContext(ctx, requestedModel)
}

// isModelSupportedByAccountWithContext 根据账户平台检查模型支持（带 context）
// 对于 Antigravity 平台，会先获取映射后的最终模型名（包括 thinking 后缀）再检查支持
func (s *GatewayService) isModelSupportedByAccountWithContext(ctx context.Context, account *domain.Account, requestedModel string) bool {
	if !routing.CompositeSchedulingModelClaimAllowed(ctx, account, requestedModel) {
		return false
	}
	if account.Platform == domain.PlatformAntigravity {
		if strings.TrimSpace(requestedModel) == "" {
			return true
		}
		// 使用与转发阶段一致的映射逻辑：自定义映射优先 → 默认映射兜底
		mapped := domain.MapAntigravityModel(account, requestedModel)
		if mapped == "" {
			return false
		}
		// 应用 thinking 后缀后检查最终模型是否在账号映射中
		if enabled, ok := domain.ThinkingEnabledFromContext(ctx); ok {
			finalModel := domain.ApplyThinkingModelSuffix(mapped, enabled)
			if finalModel == mapped {
				return true // thinking 后缀未改变模型名，映射已通过
			}
			return account.IsModelSupported(finalModel)
		}
		return true
	}
	return s.isModelSupportedByAccount(account, requestedModel)
}

// isModelSupportedByAccount 根据账户平台检查模型支持（无 context，用于非 Antigravity 平台）
func (s *GatewayService) isModelSupportedByAccount(account *domain.Account, requestedModel string) bool {
	if account.Platform == domain.PlatformAntigravity {
		if strings.TrimSpace(requestedModel) == "" {
			return true
		}
		return domain.MapAntigravityModel(account, requestedModel) != ""
	}
	if account.IsBedrock() {
		_, ok := ResolveBedrockModelID(account, requestedModel)
		return ok
	}
	// Passthrough ignores leftover mappings unless model filtering is enabled.
	if account.IsOpenAIPassthroughEnabled() && !account.IsOpenAIPassthroughModelFilterEnabled() {
		return true
	}
	// OAuth/SetupToken 账号使用 Anthropic 标准映射（短ID → 长ID）
	if account.Platform == domain.PlatformAnthropic && account.Type != domain.AccountTypeAPIKey {
		if account.Type == domain.AccountTypeServiceAccount {
			requestedModel = vertexupstream.NormalizeVertexAnthropicModelID(claude.NormalizeModelID(requestedModel))
		} else {
			requestedModel = claude.NormalizeModelID(requestedModel)
		}
	}
	// 其他平台使用账户的模型支持检查
	return account.IsModelSupported(requestedModel)
}
