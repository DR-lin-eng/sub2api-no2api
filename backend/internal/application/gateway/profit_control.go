package gateway

import (
	"context"
	"errors"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

func (s *GatewayService) withGatewayProfitControlGate(ctx context.Context, groupID *int64) context.Context {
	if s == nil {
		return ctx
	}
	gate := appscheduler.ResolveProfitControlGate(
		ctx,
		groupID,
		func(loadCtx context.Context, id int64) (*domain.Group, error) {
			if s.schedulerSnapshot != nil {
				return s.schedulerSnapshot.GetGroupByIDLite(loadCtx, id)
			}
			return s.resolveGroupByID(loadCtx, id)
		},
		s.ResolveUserGroupRateMultiplier,
	)
	return appscheduler.InstallProfitControlGate(ctx, groupID, gate)
}

func (s *OpenAIGatewayService) withOpenAIProfitControlGate(ctx context.Context, groupID *int64) context.Context {
	if s == nil {
		return ctx
	}
	gate := appscheduler.ResolveProfitControlGate(
		ctx,
		groupID,
		func(loadCtx context.Context, id int64) (*domain.Group, error) {
			if s.schedulerSnapshot != nil {
				return s.schedulerSnapshot.GetGroupByIDLite(loadCtx, id)
			}
			return nil, nil
		},
		s.ResolveUserGroupRateMultiplier,
	)
	return appscheduler.InstallProfitControlGate(ctx, groupID, gate)
}

func (s *OpenAIGatewayService) WithOpenAIRequestPricingContext(ctx context.Context, groupID *int64) (context.Context, time.Time) {
	ctx, pricingAt := appscheduler.WithGatewayTokenRequestPricing(ctx)
	return s.withOpenAIProfitControlGate(ctx, groupID), pricingAt
}

func (s *OpenAIGatewayService) WithOpenAITurnPricingContext(ctx context.Context, groupID *int64) (context.Context, time.Time) {
	pricingAt := timezone.Now()
	ctx = context.WithValue(ctx, domain.TokenRequestPricingAtCtxKey{}, pricingAt)
	// A WS turn freezes the refreshed authenticated group without mutating the
	// connection's routing state. The profit gate must use the same sale price
	// as this turn's usage record, including multi-group connections.
	if group, _ := ctx.Value(ctxkey.Group).(*domain.Group); domain.IsGroupContextValid(group) &&
		groupID != nil && group.ID == *groupID {
		ctx = context.WithValue(ctx, domain.TokenRequestBillingGroupCtxKey{}, group)
		ctx = context.WithValue(ctx, domain.ApiKeyGroupRoutingAttemptKey{}, group.ID)
	}
	ctx, groupID = appscheduler.ResetProfitControlGateForTurn(ctx, groupID)
	return s.withOpenAIProfitControlGate(ctx, groupID), pricingAt
}

func (s *GatewayService) GatewayProfitControlVetoLatest(ctx context.Context, selected *domain.Account) (*domain.Account, bool, string) {
	if s == nil {
		return selected, false, ""
	}
	return appscheduler.ProfitControlVetoLatest(ctx, selected, s.schedulerSnapshot)
}

func (s *OpenAIGatewayService) ProfitControlVetoLatest(ctx context.Context, selected *domain.Account) (*domain.Account, bool, string) {
	if s == nil {
		return selected, false, ""
	}
	return appscheduler.ProfitControlVetoLatest(ctx, selected, s.schedulerSnapshot)
}

func (s *GatewayService) isGatewayAccountProfitEligible(ctx context.Context, account *domain.Account) bool {
	vetoed, _ := appscheduler.ProfitControlVetoReason(ctx, account)
	return !vetoed
}

func (s *GatewayService) bindGatewayStickySessionDuringSelection(ctx context.Context, groupID *int64, sessionHash string, accountID int64) error {
	if forwardSticky(ctx) != nil || appscheduler.GatewayProfitControlGateActive(ctx) {
		return nil
	}
	return s.BindStickySession(ctx, groupID, sessionHash, accountID)
}

func (s *GatewayService) BindStickySessionAfterProfitAdmission(ctx context.Context, groupID *int64, sessionHash string, accountID int64) error {
	if !appscheduler.GatewayProfitControlGateActive(ctx) {
		return s.BindStickySession(ctx, groupID, sessionHash, accountID)
	}
	existing, err := s.GetCachedSessionAccountID(ctx, groupID, sessionHash)
	if err != nil && !errors.Is(err, ErrStickySessionNotFound) {
		return nil
	}
	if existing > 0 && existing != accountID {
		return nil
	}
	return s.BindStickySession(ctx, groupID, sessionHash, accountID)
}

func (s *OpenAIGatewayService) BindOpenAIStickySessionDuringSelection(ctx context.Context, groupID *int64, sessionHash string, accountID int64) error {
	if appscheduler.GatewayProfitControlGateActive(ctx) || appscheduler.OpenAIImageSizeSpilloverPass(ctx) {
		return nil
	}
	return s.BindStickySession(ctx, groupID, sessionHash, accountID)
}

func (s *OpenAIGatewayService) BindStickySessionAfterProfitAdmission(ctx context.Context, groupID *int64, sessionHash string, accountID int64) error {
	if !appscheduler.GatewayProfitControlGateActive(ctx) {
		return s.BindStickySession(ctx, groupID, sessionHash, accountID)
	}
	existing, err := s.GetStickySessionAccountID(ctx, groupID, sessionHash)
	if err != nil && !errors.Is(err, ErrStickySessionNotFound) {
		return nil
	}
	if existing > 0 && existing != accountID {
		return nil
	}
	return s.BindStickySession(ctx, groupID, sessionHash, accountID)
}
