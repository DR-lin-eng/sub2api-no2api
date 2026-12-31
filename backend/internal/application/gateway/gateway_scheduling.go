package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
)

// SelectAccount 选择账号（粘性会话+优先级）
func (s *GatewayService) SelectAccount(ctx context.Context, groupID *int64, sessionHash string) (*domain.Account, error) {
	return s.SelectAccountForModel(ctx, groupID, sessionHash, "")
}

// SelectAccountForModel 选择支持指定模型的账号（粘性会话+优先级+模型映射）
func (s *GatewayService) SelectAccountForModel(ctx context.Context, groupID *int64, sessionHash string, requestedModel string) (*domain.Account, error) {
	return s.SelectAccountForModelWithExclusions(ctx, groupID, sessionHash, requestedModel, nil)
}

// SelectAccountForModelWithExclusions selects an account supporting the requested model while excluding specified accounts.
func (s *GatewayService) SelectAccountForModelWithExclusions(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}) (*domain.Account, error) {
	ctx = s.WithImageScheduling(ctx, requestedModel)
	candidates, routed := domain.ApiKeyGroupRoutingCandidates(ctx, groupID)
	if !routed {
		return s.selectAccountForModelWithExclusionsInGroup(ctx, groupID, sessionHash, requestedModel, excludedIDs)
	}
	var lastErr = domain.ErrNoAvailableAccounts
	for i := range candidates {
		candidateID := candidates[i].GroupID
		account, err := s.selectAccountForModelWithExclusionsInGroup(
			domain.WithAPIKeyGroupRoutingAttempt(ctx, candidates[i]),
			&candidateID,
			sessionHash,
			requestedModel,
			excludedIDs,
		)
		if err == nil && account != nil {
			domain.MarkAPIKeyGroupRoutingSelected(ctx, candidateID)
			return account, nil
		}
		if err != nil {
			// A usable fallback group may be temporarily busy. Only report a
			// channel denial if every attempted group had that same outcome.
			if i == 0 || !errors.Is(err, domain.ErrChannelModelRestricted) {
				lastErr = err
			}
			if !errors.Is(err, domain.ErrNoAvailableAccounts) && !errors.Is(err, ErrClaudeCodeOnly) {
				return nil, err
			}
		}
	}
	return nil, lastErr
}

func (s *GatewayService) selectAccountForModelWithExclusionsInGroup(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}) (*domain.Account, error) {
	localExcluded := excludedIDs
	localExcludedOwned := false
	ctx = scheduler.WithSchedulerCandidateExclusions(ctx, excludedIDs)
	// 优先检查 context 中的强制平台（/antigravity 路由）
	var platform string
	forcePlatform, hasForcePlatform := ctx.Value(ctxkey.ForcePlatform).(string)
	if hasForcePlatform && forcePlatform != "" {
		platform = forcePlatform
	} else if groupID != nil {
		group, resolvedGroupID, err := s.resolveGatewayGroup(ctx, groupID)
		if err != nil {
			return nil, err
		}
		if group == nil {
			return nil, domain.ErrGroupNotFound
		}
		groupID = resolvedGroupID
		ctx = s.withGroupContext(ctx, group)
		platform = group.Platform
		if group.Platform == domain.PlatformComposite {
			decision, ok, err := s.resolveCompositeRouteDecision(ctx, group, requestedModel, routing.CompositeRouteEndpointAny)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("%w supporting model: %s (composite target platform unknown)", domain.ErrNoAvailableAccounts, requestedModel)
			}
			platform = decision.TargetPlatform
			if decision.UpstreamModel != "" {
				requestedModel = decision.UpstreamModel
			}
			ctx = routing.WithCompositeRouteDecision(ctx, decision)
		}
	} else {
		// 无分组时只使用原生 anthropic 平台
		platform = domain.PlatformAnthropic
	}
	ctx = s.WithImageScheduling(ctx, requestedModel)
	ctx = s.withGatewayProfitControlGate(ctx, groupID)

	// Claude Code 限制可能已将 groupID 解析为 fallback group，
	// 渠道限制预检查必须使用解析后的分组。
	if s.checkChannelPricingRestriction(ctx, groupID, requestedModel) {
		slog.Warn("channel pricing restriction blocked request",
			"group_id", gatewayprotocol.DerefGroupID(groupID),
			"model", requestedModel)
		return nil, domain.ChannelModelRestrictedError(requestedModel)
	}

	// anthropic/gemini 分组支持混合调度（包含启用了 mixed_scheduling 的 antigravity 账户）
	// 注意：强制平台模式不走混合调度
	for {
		requestCtx := ctx
		if localExcludedOwned {
			requestCtx = scheduler.WithSchedulerCandidateExclusions(ctx, localExcluded)
		}
		var account *domain.Account
		var selectErr error
		if (platform == domain.PlatformAnthropic || platform == domain.PlatformGemini) && !hasForcePlatform {
			account, selectErr = s.selectAccountWithMixedScheduling(requestCtx, groupID, sessionHash, requestedModel, localExcluded, platform)
		} else {
			// antigravity 分组、强制平台模式或无分组使用单平台选择。
			account, selectErr = s.selectAccountForModelWithPlatform(requestCtx, groupID, sessionHash, requestedModel, localExcluded, platform)
		}
		if selectErr != nil {
			return nil, selectErr
		}
		if !s.isGatewayAccountProfitEligible(requestCtx, account) {
			if account == nil {
				return nil, domain.ErrNoAvailableAccounts
			}
			if !localExcludedOwned {
				localExcluded = make(map[int64]struct{}, len(excludedIDs)+1)
				for accountID := range excludedIDs {
					localExcluded[accountID] = struct{}{}
				}
				localExcludedOwned = true
			}
			localExcluded[account.ID] = struct{}{}
			continue
		}
		hydrated, hydrateErr := s.hydrateSelectedAccount(requestCtx, groupID, account)
		if !errors.Is(hydrateErr, scheduler.ErrCPAPoolCapacityUnavailable) {
			return hydrated, hydrateErr
		}
		if account == nil {
			return nil, domain.ErrNoAvailableAccounts
		}
		if !localExcludedOwned {
			localExcluded = make(map[int64]struct{}, len(excludedIDs)+1)
			for accountID := range excludedIDs {
				localExcluded[accountID] = struct{}{}
			}
			localExcludedOwned = true
		}
		localExcluded[account.ID] = struct{}{}
	}
}

// SelectAccountWithLoadAwareness selects account with load-awareness and wait plan.
// metadataUserID: 用于客户端亲和调度，从中提取客户端 ID
// sub2apiUserID: 系统用户 ID，用于二维亲和调度
func (s *GatewayService) SelectAccountWithLoadAwareness(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}, metadataUserID string, sub2apiUserID int64) (*scheduler.AccountSelectionResult, error) {
	ctx = s.WithImageScheduling(ctx, requestedModel)
	candidates, routed := domain.ApiKeyGroupRoutingCandidates(ctx, groupID)
	if !routed {
		return s.selectAccountWithLoadAwarenessInGroup(ctx, groupID, sessionHash, requestedModel, excludedIDs, metadataUserID, sub2apiUserID)
	}
	var lastErr = domain.ErrNoAvailableAccounts
	for i := range candidates {
		candidateID := candidates[i].GroupID
		selection, err := s.selectAccountWithLoadAwarenessInGroup(
			domain.WithAPIKeyGroupRoutingAttempt(ctx, candidates[i]),
			&candidateID,
			sessionHash,
			requestedModel,
			excludedIDs,
			metadataUserID,
			sub2apiUserID,
		)
		if err == nil && selection != nil && selection.Account != nil {
			domain.MarkAPIKeyGroupRoutingSelected(ctx, candidateID)
			return selection, nil
		}
		if err != nil {
			// A usable fallback group may be temporarily busy. Only report a
			// channel denial if every attempted group had that same outcome.
			if i == 0 || !errors.Is(err, domain.ErrChannelModelRestricted) {
				lastErr = err
			}
			if !errors.Is(err, domain.ErrNoAvailableAccounts) && !errors.Is(err, ErrClaudeCodeOnly) {
				return nil, err
			}
		}
	}
	return nil, lastErr
}

// SelectAccountForCachedContent projects the scheduler result for the explicit
// cache use case while the gateway retains its private admission state.
func (s *GatewayService) SelectAccountForCachedContent(ctx context.Context, groupID *int64, sessionHash, requestedModel string, excludedIDs map[int64]struct{}, metadataUserID string, sub2apiUserID int64) (*domain.GeminiCachedAccountSelection, error) {
	selection, err := s.SelectAccountWithLoadAwareness(ctx, groupID, sessionHash, requestedModel, excludedIDs, metadataUserID, sub2apiUserID)
	if selection == nil {
		return nil, err
	}
	return &domain.GeminiCachedAccountSelection{Account: selection.Account, Acquired: selection.Acquired, ReleaseFunc: selection.ReleaseFunc}, err
}

// Resolve the sticky target after group fallback, preserving prefetch priority.
func (s *GatewayService) schedulingStickyAccount(ctx context.Context, groupID *int64, sessionHash string) (int64, string) {
	if prefetch := prefetchedStickyAccountIDFromContext(ctx, groupID); prefetch > 0 {
		return prefetch, "prefetch"
	}
	if sessionHash != "" && s.cache != nil {
		if accountID, err := s.cache.GetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), sessionHash); err == nil {
			return accountID, "cache"
		}
	}
	return 0, ""
}
