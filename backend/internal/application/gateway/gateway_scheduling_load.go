package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
)

// One group attempt owns its filters and wait policy. A fallback group gets
// its own input; no mutable admission or session state is shared across them.
type groupLoadSelection struct {
	groupID         *int64
	sessionHash     string
	requestedModel  string
	stickyAccountID int64
	excludedIDs     map[int64]struct{}
	cfg             *config.GatewaySchedulingConfig
	platform        string
	useMixed        bool
}

func (sel *groupLoadSelection) excluded(id int64) bool {
	_, excluded := sel.excludedIDs[id]
	return excluded
}

func (s *GatewayService) selectAccountWithLoadAwarenessInGroup(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}, metadataUserID string, sub2apiUserID int64) (*scheduler.AccountSelectionResult, error) {
	originalGroupID := gatewayprotocol.DerefGroupID(groupID)
	ctx = scheduler.WithSchedulerCandidateExclusions(ctx, excludedIDs)
	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		excludedIDsList := make([]int64, 0, len(excludedIDs))
		for id := range excludedIDs {
			excludedIDsList = append(excludedIDsList, id)
		}
		slog.Debug("account_scheduling_starting",
			"group_id", gatewayprotocol.DerefGroupID(groupID),
			"model", requestedModel,
			"session", gatewayprotocol.ShortSessionHash(sessionHash),
			"excluded_ids", excludedIDsList)
	}

	cfg := s.schedulingConfig()

	// 检查 Claude Code 客户端限制（可能会替换 groupID 为降级分组）
	group, groupID, err := s.checkClaudeCodeRestriction(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if originalGroupID != gatewayprotocol.DerefGroupID(groupID) {
		ctx = routing.WithoutCompositeRouteContext(ctx)
		if group != nil && group.Platform == domain.PlatformComposite {
			endpoint, _ := ctx.Value(ctxkey.CompositeRouteEndpoint).(string)
			if endpoint == "" {
				endpoint = routing.CompositeRouteEndpointAny
			}
			decision, err := s.compositeResolver.Resolve(ctx, group.ID, requestedModel, endpoint)
			if err != nil {
				return nil, err
			}
			if decision.Matched {
				ctx = routing.WithCompositeRouteDecision(ctx, decision)
				if decision.UpstreamModel != "" {
					requestedModel = decision.UpstreamModel
				}
			}
		}
	}

	ctx = s.withGroupContext(ctx, group)
	ctx = s.WithImageScheduling(ctx, requestedModel)
	ctx = s.withGatewayProfitControlGate(ctx, groupID)

	// Claude Code 限制可能已将 groupID 解析为 fallback group，
	// 渠道限制预检查必须使用解析后的分组。
	if s.checkChannelPricingRestriction(ctx, groupID, requestedModel) {
		slog.Warn("channel pricing restriction blocked request",
			"group_id", gatewayprotocol.DerefGroupID(groupID),
			"model", requestedModel)
		return nil, fmt.Errorf("%w supporting model: %s (channel pricing restriction)", domain.ErrNoAvailableAccounts, requestedModel)
	}

	stickyAccountID, stickySource := s.schedulingStickyAccount(ctx, groupID, sessionHash)

	// [DEBUG-STICKY] 调度器入口日志
	slog.Info("sticky.scheduler_entry",
		"group_id", gatewayprotocol.DerefGroupID(groupID),
		"session_hash", gatewayprotocol.ShortSessionHash(sessionHash),
		"sticky_account_id", stickyAccountID,
		"sticky_source", stickySource,
		"model", requestedModel,
		"load_batch", cfg.LoadBatchEnabled,
		"has_concurrency_svc", s.concurrencyService != nil,
		"excluded_count", len(excludedIDs),
	)

	if s.debugModelRoutingEnabled() && requestedModel != "" {
		groupPlatform := ""
		if group != nil {
			groupPlatform = group.Platform
		}
		logger.LegacyPrintf("service.gateway", "[ModelRoutingDebug] select entry: group_id=%v group_platform=%s model=%s session=%s sticky_account=%d load_batch=%v concurrency=%v",
			gatewayprotocol.DerefGroupID(groupID), groupPlatform, requestedModel, gatewayprotocol.ShortSessionHash(sessionHash), stickyAccountID, cfg.LoadBatchEnabled, s.concurrencyService != nil)
	}

	sel := groupLoadSelection{
		groupID: groupID, sessionHash: sessionHash, requestedModel: requestedModel,
		stickyAccountID: stickyAccountID, excludedIDs: excludedIDs, cfg: &cfg,
	}
	if s.concurrencyService == nil || !cfg.LoadBatchEnabled {
		return s.selectWithoutBatchedLoad(ctx, &sel)
	}

	platform, hasForcePlatform, err := s.resolvePlatform(ctx, groupID, group, requestedModel)
	if err != nil {
		return nil, err
	}
	ctx = s.withGatewaySchedulerCandidateFilter(ctx, platform, !hasForcePlatform && (platform == domain.PlatformAnthropic || platform == domain.PlatformGemini), requestedModel)
	ctx = scheduler.WithSchedulerCandidatePriorityIDs(ctx, s.routingAccountIDsForRequest(ctx, groupID, requestedModel, platform))
	if s.debugModelRoutingEnabled() && platform == domain.PlatformAnthropic && requestedModel != "" {
		logger.LegacyPrintf("service.gateway", "[ModelRoutingDebug] load-aware enabled: group_id=%v model=%s session=%s platform=%s", gatewayprotocol.DerefGroupID(groupID), requestedModel, gatewayprotocol.ShortSessionHash(sessionHash), platform)
	}

	accounts, useMixed, err := s.listSchedulableAccounts(ctx, groupID, platform, hasForcePlatform)
	if err != nil {
		return nil, err
	}
	if len(accounts) == 0 {
		return nil, domain.ErrNoAvailableAccounts
	}
	profitEligible := accounts[:0]
	for i := range accounts {
		if s.isGatewayAccountProfitEligible(ctx, &accounts[i]) {
			profitEligible = append(profitEligible, accounts[i])
		}
	}
	accounts = profitEligible
	if len(accounts) == 0 {
		return nil, domain.ErrNoAvailableAccounts
	}
	ctx = s.withWindowCostPrefetch(ctx, accounts)
	ctx = s.withRPMPrefetch(ctx, accounts)

	sel.platform, sel.useMixed = platform, useMixed
	routed := s.loadRoutingAccountIDs(group, &sel)
	// Only an unconfigured route can use a sticky binding outside the
	// routing list. Misses from either path fall back to ordinary load selection.
	if len(routed) > 0 {
		result, err := s.tryRoutedSelection(ctx, &sel, accounts, routed)
		if result != nil || err != nil {
			return result, err
		}
	} else if sessionHash != "" {
		result, err := s.tryStickySelection(ctx, &sel, accounts)
		if result != nil || err != nil {
			return result, err
		}
	}
	return s.selectByGroupLoad(ctx, &sel, accounts)
}

func (s *GatewayService) selectWithoutBatchedLoad(ctx context.Context, sel *groupLoadSelection) (*scheduler.AccountSelectionResult, error) {
	groupID, sessionHash, requestedModel := sel.groupID, sel.sessionHash, sel.requestedModel
	cfg, stickyAccountID := sel.cfg, sel.stickyAccountID
	// 复制排除列表，用于会话限制拒绝时的重试
	localExcluded := make(map[int64]struct{}, len(sel.excludedIDs))
	for k, v := range sel.excludedIDs {
		localExcluded[k] = v
	}

	for {
		account, err := s.SelectAccountForModelWithExclusions(ctx, groupID, sessionHash, requestedModel, localExcluded)
		if err != nil {
			return nil, err
		}

		result, err := s.tryAcquireAccountSlot(ctx, account.ID, account.Concurrency)
		if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
			return nil, err
		}
		if err == nil && result.Acquired {
			// 获取槽位后检查会话限制（使用 sessionHash 作为会话标识符）
			if !s.checkAndRegisterSession(ctx, account, sessionHash) {
				result.ReleaseFunc()                   // 释放槽位
				localExcluded[account.ID] = struct{}{} // 排除此账号
				continue                               // 重新选择
			}
			return s.newSelectionResult(ctx, groupID, account, true, result.ReleaseFunc, nil)
		}
		if result != nil && result.PriorityAdmissionTerminal {
			return scheduler.PriorityAdmissionTerminalSelection(account, cfg.FallbackWaitTimeout, cfg.FallbackMaxWaiting), nil
		}

		// 对于等待计划的情况，也需要先检查会话限制
		if !s.checkAndRegisterSession(ctx, account, sessionHash) {
			localExcluded[account.ID] = struct{}{}
			continue
		}

		if stickyAccountID > 0 && stickyAccountID == account.ID && s.concurrencyService != nil {
			waitingCount, _ := s.concurrencyService.GetAccountWaitingCount(ctx, account.ID)
			if waitingCount < cfg.StickySessionMaxWaiting {
				return s.newSelectionResult(ctx, groupID, account, false, nil, &scheduler.AccountWaitPlan{
					AccountID:      account.ID,
					MaxConcurrency: account.Concurrency,
					Timeout:        cfg.StickySessionWaitTimeout,
					MaxWaiting:     cfg.StickySessionMaxWaiting,
				})
			}
		}
		return s.newSelectionResult(ctx, groupID, account, false, nil, &scheduler.AccountWaitPlan{
			AccountID:      account.ID,
			MaxConcurrency: account.Concurrency,
			Timeout:        cfg.FallbackWaitTimeout,
			MaxWaiting:     cfg.FallbackMaxWaiting,
		})
	}
}

func (s *GatewayService) loadRoutingAccountIDs(group *domain.Group, sel *groupLoadSelection) []int64 {
	requestedModel, platform := sel.requestedModel, sel.platform
	sessionHash, stickyAccountID := sel.sessionHash, sel.stickyAccountID
	// 获取模型路由配置（anthropic 目标平台；composite 分组按目标平台判断）
	var routingAccountIDs []int64
	if group != nil && requestedModel != "" && platform == domain.PlatformAnthropic &&
		(group.Platform == domain.PlatformAnthropic || group.Platform == domain.PlatformComposite) {
		routingAccountIDs = group.GetRoutingAccountIDs(requestedModel)
		if s.debugModelRoutingEnabled() {
			logger.LegacyPrintf("service.gateway", "[ModelRoutingDebug] context group routing: group_id=%d model=%s enabled=%v rules=%d matched_ids=%v session=%s sticky_account=%d",
				group.ID, requestedModel, group.ModelRoutingEnabled, len(group.ModelRouting), routingAccountIDs, gatewayprotocol.ShortSessionHash(sessionHash), stickyAccountID)
			if len(routingAccountIDs) == 0 && group.ModelRoutingEnabled && len(group.ModelRouting) > 0 {
				keys := make([]string, 0, len(group.ModelRouting))
				for k := range group.ModelRouting {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				const maxKeys = 20
				if len(keys) > maxKeys {
					keys = keys[:maxKeys]
				}
				logger.LegacyPrintf("service.gateway", "[ModelRoutingDebug] context group routing miss: group_id=%d model=%s patterns(sample)=%v", group.ID, requestedModel, keys)
			}
		}
	}
	return routingAccountIDs
}

func (s *GatewayService) routedLoadCandidates(ctx context.Context, sel *groupLoadSelection, accountByID map[int64]*domain.Account, routingAccountIDs []int64) []*domain.Account {
	groupID, requestedModel := sel.groupID, sel.requestedModel
	platform, useMixed := sel.platform, sel.useMixed
	// 1. 过滤出路由列表中可调度的账号
	var routingCandidates []*domain.Account
	var filteredExcluded, filteredMissing, filteredUnsched, filteredPlatform, filteredModelScope, filteredModelMapping, filteredWindowCost int
	var modelScopeSkippedIDs []int64 // 记录因模型限流被跳过的账号 ID
	for _, routingAccountID := range routingAccountIDs {
		if sel.excluded(routingAccountID) {
			filteredExcluded++
			continue
		}
		account, ok := accountByID[routingAccountID]
		if !ok || !s.isAccountSchedulableForSelection(ctx, account) {
			if !ok {
				filteredMissing++
			} else {
				filteredUnsched++
			}
			continue
		}
		if !s.isAccountAllowedForPlatform(ctx, account, platform, useMixed) {
			filteredPlatform++
			continue
		}
		if requestedModel != "" && !s.isModelSupportedByAccountWithContext(ctx, account, requestedModel) {
			filteredModelMapping++
			continue
		}
		if !s.isAccountSchedulableForModelSelection(ctx, account, requestedModel) {
			filteredModelScope++
			modelScopeSkippedIDs = append(modelScopeSkippedIDs, account.ID)
			continue
		}
		// 配额检查
		if !s.isAccountSchedulableForQuota(account) {
			continue
		}
		// 窗口费用检查（非粘性会话路径）
		if !s.isAccountSchedulableForWindowCost(ctx, account, false) {
			filteredWindowCost++
			continue
		}
		// RPM 检查（非粘性会话路径）
		if !s.isAccountSchedulableForRPM(ctx, account, false) {
			continue
		}
		routingCandidates = append(routingCandidates, account)
	}

	if s.debugModelRoutingEnabled() {
		logger.LegacyPrintf("service.gateway", "[ModelRoutingDebug] routed candidates: group_id=%v model=%s routed=%d candidates=%d filtered(excluded=%d missing=%d unsched=%d platform=%d model_scope=%d model_mapping=%d window_cost=%d)",
			gatewayprotocol.DerefGroupID(groupID), requestedModel, len(routingAccountIDs), len(routingCandidates),
			filteredExcluded, filteredMissing, filteredUnsched, filteredPlatform, filteredModelScope, filteredModelMapping, filteredWindowCost)
		if len(modelScopeSkippedIDs) > 0 {
			logger.LegacyPrintf("service.gateway", "[ModelRoutingDebug] model_rate_limited accounts skipped: group_id=%v model=%s account_ids=%v",
				gatewayprotocol.DerefGroupID(groupID), requestedModel, modelScopeSkippedIDs)
		}
	}
	return routingCandidates
}

func (s *GatewayService) tryRoutedSelection(ctx context.Context, sel *groupLoadSelection, accounts []domain.Account, routingAccountIDs []int64) (*scheduler.AccountSelectionResult, error) {
	groupID, sessionHash, requestedModel, cfg := sel.groupID, sel.sessionHash, sel.requestedModel, sel.cfg
	accountByID := make(map[int64]*domain.Account, len(accounts))
	for i := range accounts {
		accountByID[accounts[i].ID] = &accounts[i]
	}
	routingCandidates := s.routedLoadCandidates(ctx, sel, accountByID, routingAccountIDs)
	if len(routingCandidates) == 0 {
		return nil, nil
	}
	if sessionHash != "" && sel.stickyAccountID > 0 {
		result, err := s.tryRoutedStickySelection(ctx, sel, accountByID, routingAccountIDs)
		if result != nil || err != nil {
			return result, err
		}
	}

	// Routed selection intentionally treats missing load data as available.
	routingLoadMap, _ := s.concurrencyService.GetAccountsLoadBatch(ctx, accountLoadInputs(routingCandidates))
	routingAvailable := availableByLoad(routingCandidates, routingLoadMap)
	if len(routingAvailable) > 0 {
		// 排序：优先级 > 负载率 > 最后使用时间
		sort.SliceStable(routingAvailable, func(i, j int) bool {
			a, b := routingAvailable[i], routingAvailable[j]
			if a.account.Priority != b.account.Priority {
				return a.account.Priority < b.account.Priority
			}
			if a.loadInfo.LoadRate != b.loadInfo.LoadRate {
				return a.loadInfo.LoadRate < b.loadInfo.LoadRate
			}
			switch {
			case a.account.LastUsedAt == nil && b.account.LastUsedAt != nil:
				return true
			case a.account.LastUsedAt != nil && b.account.LastUsedAt == nil:
				return false
			case a.account.LastUsedAt == nil && b.account.LastUsedAt == nil:
				return false
			default:
				return a.account.LastUsedAt.Before(*b.account.LastUsedAt)
			}
		})
		ShuffleWithinSortGroups(routingAvailable)

		// 4. 尝试获取槽位
		for _, item := range routingAvailable {
			result, err := s.tryAcquireAccountSlot(ctx, item.account.ID, item.account.Concurrency)
			if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
				return nil, err
			}
			if err == nil && result.Acquired {
				// 会话数量限制检查
				if !s.checkAndRegisterSession(ctx, item.account, sessionHash) {
					result.ReleaseFunc() // 释放槽位，继续尝试下一个账号
					continue
				}
				if sessionHash != "" && s.cache != nil {
					_ = s.bindGatewayStickySessionDuringSelection(ctx, groupID, sessionHash, item.account.ID)
				}
				if s.debugModelRoutingEnabled() {
					logger.LegacyPrintf("service.gateway", "[ModelRoutingDebug] routed select: group_id=%v model=%s session=%s account=%d", gatewayprotocol.DerefGroupID(groupID), requestedModel, gatewayprotocol.ShortSessionHash(sessionHash), item.account.ID)
				}
				return s.newSelectionResult(ctx, groupID, item.account, true, result.ReleaseFunc, nil)
			}
			if result != nil && result.PriorityAdmissionTerminal {
				return scheduler.PriorityAdmissionTerminalSelection(item.account, cfg.FallbackWaitTimeout, cfg.FallbackMaxWaiting), nil
			}
		}

		// 5. 所有路由账号槽位满，尝试返回等待计划（选择负载最低的）
		// 遍历找到第一个满足会话限制的账号
		for _, item := range routingAvailable {
			if !s.checkAndRegisterSession(ctx, item.account, sessionHash) {
				continue // 会话限制已满，尝试下一个
			}
			if s.debugModelRoutingEnabled() {
				logger.LegacyPrintf("service.gateway", "[ModelRoutingDebug] routed wait: group_id=%v model=%s session=%s account=%d", gatewayprotocol.DerefGroupID(groupID), requestedModel, gatewayprotocol.ShortSessionHash(sessionHash), item.account.ID)
			}
			return s.newSelectionResult(ctx, groupID, item.account, false, nil, &scheduler.AccountWaitPlan{
				AccountID:      item.account.ID,
				MaxConcurrency: item.account.Concurrency,
				Timeout:        cfg.StickySessionWaitTimeout,
				MaxWaiting:     cfg.StickySessionMaxWaiting,
			})
		}
		// 所有路由账号会话限制都已满，继续到 Layer 2 回退
	}
	// 路由列表中的账号都不可用（负载率 >= 100），继续到 Layer 2 回退
	logger.LegacyPrintf("service.gateway", "[ModelRouting] All routed accounts unavailable for model=%s, falling back to normal selection", requestedModel)

	return nil, nil
}

func accountLoadInputs(candidates []*domain.Account) []domain.AccountWithConcurrency {
	accountLoads := make([]domain.AccountWithConcurrency, 0, len(candidates))
	for _, acc := range candidates {
		accountLoads = append(accountLoads, domain.AccountWithConcurrency{
			ID:             acc.ID,
			MaxConcurrency: acc.EffectiveLoadFactor(),
		})
	}
	return accountLoads
}

func availableByLoad(candidates []*domain.Account, loadMap map[int64]*domain.AccountLoadInfo) []AccountWithLoad {
	available := make([]AccountWithLoad, 0, len(candidates))
	for _, acc := range candidates {
		loadInfo := loadMap[acc.ID]
		if loadInfo == nil {
			loadInfo = &domain.AccountLoadInfo{AccountID: acc.ID}
		}
		if loadInfo.LoadRate < 100 {
			available = append(available, AccountWithLoad{
				account:  acc,
				loadInfo: loadInfo,
			})
		}
	}
	return available
}

func (s *GatewayService) selectByGroupLoad(ctx context.Context, sel *groupLoadSelection, accounts []domain.Account) (*scheduler.AccountSelectionResult, error) {
	groupID, sessionHash, requestedModel, cfg := sel.groupID, sel.sessionHash, sel.requestedModel, sel.cfg
	stickyAccountID, platform, useMixed := sel.stickyAccountID, sel.platform, sel.useMixed
	preferOAuth := platform == domain.PlatformGemini
	// ============ Layer 2: 负载感知选择 ============
	slog.Debug("sticky.layer2_fallback",
		"session", gatewayprotocol.ShortSessionHash(sessionHash),
		"sticky_account_id", stickyAccountID,
		"reason", "sticky_not_used_falling_back_to_load_balance",
		"total_accounts", len(accounts),
	)
	candidates := make([]*domain.Account, 0, len(accounts))
	for i := range accounts {
		acc := &accounts[i]
		if sel.excluded(acc.ID) {
			continue
		}
		// Scheduler snapshots can be temporarily stale (bucket rebuild is throttled);
		// re-check schedulability here so recently rate-limited/overloaded accounts
		// are not selected again before the bucket is rebuilt.
		if !s.isAccountSchedulableForSelection(ctx, acc) {
			continue
		}
		if !s.isAccountAllowedForPlatform(ctx, acc, platform, useMixed) {
			continue
		}
		if requestedModel != "" && !s.isModelSupportedByAccountWithContext(ctx, acc, requestedModel) {
			continue
		}
		if !s.isAccountSchedulableForModelSelection(ctx, acc, requestedModel) {
			continue
		}
		// 配额检查
		if !s.isAccountSchedulableForQuota(acc) {
			continue
		}
		// 窗口费用检查（非粘性会话路径）
		if !s.isAccountSchedulableForWindowCost(ctx, acc, false) {
			continue
		}
		// RPM 检查（非粘性会话路径）
		if !s.isAccountSchedulableForRPM(ctx, acc, false) {
			continue
		}
		candidates = append(candidates, acc)
	}

	if len(candidates) == 0 {
		return nil, domain.ErrNoAvailableAccounts
	}

	loadMap, err := s.concurrencyService.GetAccountsLoadBatch(ctx, accountLoadInputs(candidates))
	if err != nil {
		if result, ok, legacyErr := s.tryAcquireByLegacyOrder(ctx, candidates, groupID, sessionHash, preferOAuth); legacyErr != nil {
			return nil, legacyErr
		} else if ok {
			return result, nil
		}
	} else {
		available := availableByLoad(candidates, loadMap)

		// Reuse a single scratch slice for every unsuccessful slot attempt.
		// Keep available intact until the selected ID is known, and retain the
		// full candidate list for the final wait plan.
		scratch := make([]AccountWithLoad, 0, len(available))
		for len(available) > 0 {
			// 1. 取优先级最小的集合
			candidates := filterByMinPriority(append(scratch[:0], available...))
			// 2. （可选）use-it-or-lose-it：优先选用会话窗口最早重置的账号
			if cfg.PreferSoonestReset {
				candidates = filterBySoonestReset(candidates)
			}
			// 3. 取负载率最低的集合
			candidates = filterByMinLoadRate(candidates)
			// 4. LRU 选择最久未用的账号
			selected := selectByLRU(candidates, preferOAuth)
			if selected == nil {
				break
			}

			result, err := s.tryAcquireAccountSlot(ctx, selected.account.ID, selected.account.Concurrency)
			if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
				return nil, err
			}
			if err == nil && result.Acquired {
				// 会话数量限制检查
				if !s.checkAndRegisterSession(ctx, selected.account, sessionHash) {
					result.ReleaseFunc() // 释放槽位，继续尝试下一个账号
				} else {
					if sessionHash != "" && s.cache != nil {
						_ = s.bindGatewayStickySessionDuringSelection(ctx, groupID, sessionHash, selected.account.ID)
					}
					return s.newSelectionResult(ctx, groupID, selected.account, true, result.ReleaseFunc, nil)
				}
			}
			if result != nil && result.PriorityAdmissionTerminal {
				return scheduler.PriorityAdmissionTerminalSelection(selected.account, cfg.FallbackWaitTimeout, cfg.FallbackMaxWaiting), nil
			}

			// 移除已尝试的账号，重新进行分层过滤
			selectedID := selected.account.ID
			newAvailable := available[:0]
			for _, acc := range available {
				if acc.account.ID != selectedID {
					newAvailable = append(newAvailable, acc)
				}
			}
			available = newAvailable
		}
	}

	// ============ Layer 3: 兜底排队 ============
	s.sortCandidatesForFallback(candidates, preferOAuth, cfg.FallbackSelectionMode)
	for _, acc := range candidates {
		// 会话数量限制检查（等待计划也需要占用会话配额）
		if !s.checkAndRegisterSession(ctx, acc, sessionHash) {
			continue // 会话限制已满，尝试下一个账号
		}
		return s.newSelectionResult(ctx, groupID, acc, false, nil, &scheduler.AccountWaitPlan{
			AccountID:      acc.ID,
			MaxConcurrency: acc.Concurrency,
			Timeout:        cfg.FallbackWaitTimeout,
			MaxWaiting:     cfg.FallbackMaxWaiting,
		})
	}
	return nil, domain.ErrNoAvailableAccounts
}
