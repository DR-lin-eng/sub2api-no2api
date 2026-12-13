package gateway

import (
	"context"
	"errors"
	"log/slog"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
)

// Routed sticky selection never falls through to the non-routed sticky
// path. Session limits, RPM policy and queue limits retain their own gates.
func (s *GatewayService) tryRoutedStickySelection(ctx context.Context, sel *groupLoadSelection, accountByID map[int64]*domain.Account, routingAccountIDs []int64) (*scheduler.AccountSelectionResult, error) {
	groupID, sessionHash, requestedModel, cfg := sel.groupID, sel.sessionHash, sel.requestedModel, sel.cfg
	stickyAccountID, platform, useMixed := sel.stickyAccountID, sel.platform, sel.useMixed
	routed := containsInt64(routingAccountIDs, stickyAccountID)
	stickyAccount, found := accountByID[stickyAccountID]
	slog.Debug("sticky.layer1_5_checking",
		"sticky_account_id", stickyAccountID,
		"in_routing_list", routed,
		"is_excluded", sel.excluded(stickyAccountID),
		"in_account_map", found,
		"session", gatewayprotocol.ShortSessionHash(sessionHash),
	)
	if !routed || sel.excluded(stickyAccountID) {
		return nil, nil
	}
	if !found {
		if s.cache != nil {
			_ = s.cache.DeleteSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), sessionHash)
		}
		logger.LegacyPrintf("service.gateway", "[StickyCacheMiss] reason=account_cleared account_id=%d session=%s current_rpm=0 base_rpm=0",
			stickyAccountID, gatewayprotocol.ShortSessionHash(sessionHash))
		return nil, nil
	}
	var stickyCacheMissReason string

	gatePass := s.isAccountSchedulableForSelection(ctx, stickyAccount) &&
		s.isAccountAllowedForPlatform(ctx, stickyAccount, platform, useMixed) &&
		(requestedModel == "" || s.isModelSupportedByAccountWithContext(ctx, stickyAccount, requestedModel)) &&
		s.isAccountSchedulableForModelSelection(ctx, stickyAccount, requestedModel) &&
		s.isAccountSchedulableForQuota(stickyAccount) &&
		s.isAccountSchedulableForWindowCost(ctx, stickyAccount, true)

	rpmPass := gatePass && s.isAccountSchedulableForRPM(ctx, stickyAccount, true)

	if rpmPass { // 粘性会话窗口费用+RPM 检查
		result, err := s.tryAcquireAccountSlot(ctx, stickyAccountID, stickyAccount.Concurrency)
		if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
			return nil, err
		}
		if err == nil && result.Acquired {
			// 会话数量限制检查
			if !s.checkAndRegisterSession(ctx, stickyAccount, sessionHash) {
				result.ReleaseFunc() // 释放槽位
				stickyCacheMissReason = "session_limit"
				// 继续到负载感知选择
			} else {
				slog.Debug("sticky.layer1_5_hit",
					"account_id", stickyAccountID,
					"session", gatewayprotocol.ShortSessionHash(sessionHash),
					"result", "slot_acquired",
				)
				if s.debugModelRoutingEnabled() {
					logger.LegacyPrintf("service.gateway", "[ModelRoutingDebug] routed sticky hit: group_id=%v model=%s session=%s account=%d", gatewayprotocol.DerefGroupID(groupID), requestedModel, gatewayprotocol.ShortSessionHash(sessionHash), stickyAccountID)
				}
				return s.newSelectionResult(ctx, groupID, stickyAccount, true, result.ReleaseFunc, nil)
			}
		}
		if result != nil && result.PriorityAdmissionTerminal {
			return scheduler.PriorityAdmissionTerminalSelection(stickyAccount, cfg.StickySessionWaitTimeout, cfg.StickySessionMaxWaiting), nil
		}

		if stickyCacheMissReason == "" {
			waitingCount, _ := s.concurrencyService.GetAccountWaitingCount(ctx, stickyAccountID)
			if waitingCount < cfg.StickySessionMaxWaiting {
				// 会话数量限制检查（等待计划也需要占用会话配额）
				if !s.checkAndRegisterSession(ctx, stickyAccount, sessionHash) {
					stickyCacheMissReason = "session_limit"
					// 会话限制已满，继续到负载感知选择
				} else {
					// 必须走 newSelectionResult 以 hydrate 账号凭证：
					// 调度快照中的账号是精简版（OAuth token 等被剥离），
					// 直接返回会导致后续转发缺少凭证而鉴权失败。
					return s.newSelectionResult(ctx, groupID, stickyAccount, false, nil, &scheduler.AccountWaitPlan{
						AccountID:      stickyAccountID,
						MaxConcurrency: stickyAccount.Concurrency,
						Timeout:        cfg.StickySessionWaitTimeout,
						MaxWaiting:     cfg.StickySessionMaxWaiting,
					})
				}
			} else {
				stickyCacheMissReason = "wait_queue_full"
			}
		}
		// 粘性账号槽位满且等待队列已满，继续使用负载感知选择
	} else if !gatePass {
		stickyCacheMissReason = "gate_check"
	} else {
		stickyCacheMissReason = "rpm_red"
	}

	// 记录粘性缓存未命中的结构化日志
	if stickyCacheMissReason != "" {
		baseRPM := stickyAccount.GetBaseRPM()
		var currentRPM int
		if count, ok := rpmFromPrefetchContext(ctx, stickyAccount.ID); ok {
			currentRPM = count
		}
		logger.LegacyPrintf("service.gateway", "[StickyCacheMiss] reason=%s account_id=%d session=%s current_rpm=%d base_rpm=%d",
			stickyCacheMissReason, stickyAccountID, gatewayprotocol.ShortSessionHash(sessionHash), currentRPM, baseRPM)
	}
	return nil, nil
}

// A single sticky ID needs only a lookup in the current group. Walk backwards
// to retain the old map's last-entry-wins semantics without building a map.
func (s *GatewayService) tryStickySelection(ctx context.Context, sel *groupLoadSelection, accounts []domain.Account) (*scheduler.AccountSelectionResult, error) {
	groupID, sessionHash, requestedModel, cfg := sel.groupID, sel.sessionHash, sel.requestedModel, sel.cfg
	accountID, platform, useMixed := sel.stickyAccountID, sel.platform, sel.useMixed
	if accountID <= 0 || sel.excluded(accountID) {
		reason := "sticky_account_excluded"
		if accountID == 0 {
			reason = "no_sticky_binding"
		}
		slog.Debug("sticky.layer1_5_no_routing_skip",
			"sticky_account_id", accountID,
			"is_excluded", accountID > 0 && sel.excluded(accountID),
			"session", gatewayprotocol.ShortSessionHash(sessionHash),
			"reason", reason)
		return nil, nil
	}
	var account *domain.Account
	for i := len(accounts) - 1; i >= 0; i-- {
		if accounts[i].ID == accountID {
			account = &accounts[i]
			break
		}
	}
	if account == nil {
		slog.Debug("sticky.layer1_5_no_routing_miss",
			"account_id", accountID,
			"reason", "account_not_in_map",
			"session", gatewayprotocol.ShortSessionHash(sessionHash),
		)
		return nil, nil
	}
	// 检查账户是否需要清理粘性会话绑定
	clearSticky := gatewayprotocol.ShouldClearStickySessionWithContext(ctx, account, requestedModel)
	if clearSticky {
		slog.Debug("sticky.layer1_5_no_routing_clear",
			"account_id", accountID,
			"reason", "should_clear_sticky_session",
			"session", gatewayprotocol.ShortSessionHash(sessionHash),
		)
		if s.cache != nil {
			_ = s.cache.DeleteSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), sessionHash)
		}
	}

	platformOK := s.isAccountAllowedForPlatform(ctx, account, platform, useMixed)
	modelSupported := requestedModel == "" || s.isModelSupportedByAccountWithContext(ctx, account, requestedModel)
	modelSchedulable := s.isAccountSchedulableForModelSelection(ctx, account, requestedModel)
	quotaOK := s.isAccountSchedulableForQuota(account)
	windowCostOK := s.isAccountSchedulableForWindowCost(ctx, account, true)
	rpmOK := s.isAccountSchedulableForRPM(ctx, account, true)
	schedulable := s.isAccountSchedulableForSelection(ctx, account)

	slog.Debug("sticky.layer1_5_no_routing_checks",
		"account_id", accountID,
		"session", gatewayprotocol.ShortSessionHash(sessionHash),
		"clear_sticky", clearSticky,
		"schedulable", schedulable,
		"platform_ok", platformOK,
		"model_supported", modelSupported,
		"model_schedulable", modelSchedulable,
		"quota_ok", quotaOK,
		"window_cost_ok", windowCostOK,
		"rpm_ok", rpmOK,
	)

	if clearSticky {
		return nil, nil
	}
	if !platformOK || !modelSupported || !modelSchedulable || !quotaOK || !windowCostOK || !rpmOK || !schedulable {
		slog.Debug("sticky.layer1_5_no_routing_miss",
			"account_id", accountID,
			"reason", "gate_check_failed",
			"session", gatewayprotocol.ShortSessionHash(sessionHash),
		)
		return nil, nil
	}
	result, err := s.tryAcquireAccountSlot(ctx, accountID, account.Concurrency)
	if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
		return nil, err
	}
	if err == nil && result.Acquired {
		// 会话数量限制检查
		if !s.checkAndRegisterSession(ctx, account, sessionHash) {
			result.ReleaseFunc() // 释放槽位，继续到 Layer 2
			slog.Debug("sticky.layer1_5_no_routing_miss",
				"account_id", accountID,
				"reason", "session_limit",
				"session", gatewayprotocol.ShortSessionHash(sessionHash),
			)
		} else {
			slog.Debug("sticky.layer1_5_no_routing_hit",
				"account_id", accountID,
				"session", gatewayprotocol.ShortSessionHash(sessionHash),
				"result", "slot_acquired",
			)
			if s.cache != nil {
				_ = s.cache.RefreshSessionTTL(ctx, gatewayprotocol.DerefGroupID(groupID), sessionHash, appbilling.StickySessionTTL)
			}
			return s.newSelectionResult(ctx, groupID, account, true, result.ReleaseFunc, nil)
		}
	} else {
		slog.Debug("sticky.layer1_5_no_routing_slot_busy",
			"account_id", accountID,
			"session", gatewayprotocol.ShortSessionHash(sessionHash),
		)
	}
	if result != nil && result.PriorityAdmissionTerminal {
		return scheduler.PriorityAdmissionTerminalSelection(account, cfg.StickySessionWaitTimeout, cfg.StickySessionMaxWaiting), nil
	}

	waitingCount, _ := s.concurrencyService.GetAccountWaitingCount(ctx, accountID)

	if waitingCount < cfg.StickySessionMaxWaiting && s.checkAndRegisterSession(ctx, account, sessionHash) {
		slog.Debug("sticky.layer1_5_no_routing_hit",
			"account_id", accountID,
			"session", gatewayprotocol.ShortSessionHash(sessionHash),
			"result", "wait_plan",
		)
		return s.newSelectionResult(ctx, groupID, account, false, nil, &scheduler.AccountWaitPlan{
			AccountID:      accountID,
			MaxConcurrency: account.Concurrency,
			Timeout:        cfg.StickySessionWaitTimeout,
			MaxWaiting:     cfg.StickySessionMaxWaiting,
		})
	}
	return nil, nil
}
