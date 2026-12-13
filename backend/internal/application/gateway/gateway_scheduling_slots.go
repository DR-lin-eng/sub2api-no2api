package gateway

import (
	"context"
	"errors"
	"fmt"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func (s *GatewayService) tryAcquireByLegacyOrder(ctx context.Context, candidates []*domain.Account, groupID *int64, sessionHash string, preferOAuth bool) (*scheduler.AccountSelectionResult, bool, error) {
	ordered := append([]*domain.Account(nil), candidates...)
	SortAccountsByPriorityAndLastUsed(ordered, preferOAuth)

	for _, acc := range ordered {
		result, err := s.tryAcquireAccountSlot(ctx, acc.ID, acc.Concurrency)
		if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
			return nil, false, err
		}
		if err == nil && result.Acquired {
			// 会话数量限制检查
			if !s.checkAndRegisterSession(ctx, acc, sessionHash) {
				result.ReleaseFunc() // 释放槽位，继续尝试下一个账号
				continue
			}
			if sessionHash != "" && s.cache != nil {
				_ = s.bindGatewayStickySessionDuringSelection(ctx, groupID, sessionHash, acc.ID)
			}
			selection, err := s.newSelectionResult(ctx, groupID, acc, true, result.ReleaseFunc, nil)
			if err != nil {
				return nil, false, err
			}
			return selection, true, nil
		}
		if result != nil && result.PriorityAdmissionTerminal {
			cfg := s.schedulingConfig()
			return scheduler.PriorityAdmissionTerminalSelection(acc, cfg.FallbackWaitTimeout, cfg.FallbackMaxWaiting), true, nil
		}
	}

	return nil, false, nil
}

func (s *GatewayService) tryAcquireAccountSlot(ctx context.Context, accountID int64, maxConcurrency int) (*scheduler.AcquireResult, error) {
	if s.concurrencyService == nil {
		return &scheduler.AcquireResult{Acquired: true, ReleaseFunc: func() {}}, nil
	}
	if tier, ok := RequestSchedulingTierFromContextOK(ctx); ok && s.concurrencyService.PriorityAdmissionEnabledForRequest(ctx) {
		return gatewayOptionalConcurrencyService(s.concurrencyService).AcquireAccountSlotForTier(ctx, accountID, maxConcurrency, tier)
	}
	return s.concurrencyService.AcquireAccountSlot(ctx, accountID, maxConcurrency)
}

// checkAndRegisterSession 检查并注册会话，用于会话数量限制
// 仅适用于 Anthropic OAuth/SetupToken 账号
// sessionID: 会话标识符（使用粘性会话的 hash）
// 返回 true 表示允许（在限制内或会话已存在），false 表示拒绝（超出限制且是新会话）
func (s *GatewayService) checkAndRegisterSession(ctx context.Context, account *domain.Account, sessionID string) bool {
	// 只检查 Anthropic OAuth/SetupToken 账号
	if !account.IsAnthropicOAuthOrSetupToken() {
		return true
	}

	maxSessions := account.GetMaxSessions()
	if maxSessions <= 0 || sessionID == "" {
		return true // 未启用会话限制或无会话ID
	}

	if s.sessionLimitCache == nil {
		return true // 缓存不可用时允许通过
	}

	idleTimeout := time.Duration(account.GetSessionIdleTimeoutMinutes()) * time.Minute

	leaseCache, leaseCapable := s.sessionLimitCache.(ports.SessionLimitLeaseCache)
	if leases := sessionSlotLeasesFromContext(ctx); leases != nil && leaseCapable && s.SessionLimitReleaseOnFailureEnabled() {
		allowed, created, err := leaseCache.RegisterSessionLease(ctx, account.ID, sessionID, maxSessions, idleTimeout, leases.token)
		if err != nil {
			return true
		}
		if allowed && created {
			leases.record(account.ID, sessionID)
		}
		return allowed
	}

	allowed, err := s.sessionLimitCache.RegisterSession(ctx, account.ID, sessionID, maxSessions, idleTimeout)
	if err != nil {
		// 失败开放：缓存错误时允许通过
		return true
	}
	return allowed
}

func (s *GatewayService) getSchedulableAccount(ctx context.Context, accountID int64) (*domain.Account, error) {
	if s.schedulerSnapshot != nil {
		return s.schedulerSnapshot.GetAccount(ctx, accountID)
	}
	return s.accountRepo.GetByID(ctx, accountID)
}

func (s *GatewayService) hydrateSelectedAccount(ctx context.Context, groupID *int64, account *domain.Account) (*domain.Account, error) {
	if account == nil {
		return nil, nil
	}
	hydrated := account
	if s.schedulerSnapshot != nil {
		var err error
		hydrated, err = s.schedulerSnapshot.GetAccount(ctx, account.ID)
		if err != nil {
			return nil, err
		}
		if hydrated == nil {
			return nil, fmt.Errorf("selected gateway account %d not found during hydration", account.ID)
		}
	}
	if s.cfg.SimpleModeGroupIsolationEnabled() && !hydrated.MatchesSchedulingGroup(groupID) {
		return nil, domain.ErrNoAvailableAccounts
	}
	if capped, available := gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacity(ctx, hydrated); available {
		return capped, nil
	}
	return nil, fmt.Errorf("%w: account %d", scheduler.ErrCPAPoolCapacityUnavailable, account.ID)
}

func (s *GatewayService) newSelectionResult(ctx context.Context, groupID *int64, account *domain.Account, acquired bool, release func(), waitPlan *scheduler.AccountWaitPlan) (*scheduler.AccountSelectionResult, error) {
	hydrated, err := s.hydrateSelectedAccount(ctx, groupID, account)
	if err != nil {
		if acquired && release != nil {
			release()
		}
		return nil, err
	}
	if waitPlan != nil && hydrated != nil && waitPlan.MaxConcurrency != hydrated.Concurrency {
		updatedWaitPlan := *waitPlan
		updatedWaitPlan.MaxConcurrency = hydrated.Concurrency
		waitPlan = &updatedWaitPlan
	}
	return scheduler.AttachSelectionProfitGate(ctx, &scheduler.AccountSelectionResult{
		EffectiveGroup: s.groupFromContext(ctx, gatewayprotocol.DerefGroupID(groupID)),
		SelectionCtx:   ctx,
		Account:        hydrated,
		Acquired:       acquired,
		ReleaseFunc:    release,
		WaitPlan:       waitPlan,
	}), nil
}
