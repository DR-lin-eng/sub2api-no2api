package gateway

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *OpenAIGatewayService) listCompositePoolAccounts(ctx context.Context, groupID *int64) ([]domain.Account, error) {
	platforms := routing.CompositeCandidatePlatformsFromContext(ctx)
	allowed := make([]string, 0, len(platforms))
	for _, platform := range platforms {
		if domain.UsesOpenAIGateway(platform) && !routing.CompositePoolPlatformDenied(ctx, platform) {
			allowed = append(allowed, platform)
		}
	}
	if len(allowed) == 0 {
		return nil, nil
	}
	if s.schedulerSnapshot == nil {
		var accounts []domain.Account
		var err error
		if s.cfg.UsesSharedSimpleModePool() {
			accounts, err = s.accountRepo.ListSchedulableByPlatforms(ctx, allowed)
		} else if groupID != nil {
			accounts, err = s.accountRepo.ListSchedulableByGroupIDAndPlatforms(ctx, *groupID, allowed)
		} else {
			accounts, err = s.accountRepo.ListSchedulableUngroupedByPlatforms(ctx, allowed)
		}
		if err != nil {
			return nil, err
		}
		return gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacityBatch(ctx, accounts), nil
	}
	accounts := make([]domain.Account, 0, len(allowed)*4)
	seen := make(map[int64]struct{})
	for _, platform := range allowed {
		bucket, err := s.listSchedulableAccountsSinglePlatform(ctx, groupID, platform)
		if err != nil {
			return nil, err
		}
		for _, account := range bucket {
			if _, ok := seen[account.ID]; !ok {
				accounts = append(accounts, account)
				seen[account.ID] = struct{}{}
			}
		}
	}
	return accounts, nil
}

type systemOnePoolKey struct{}

// WithSystemOnePool keeps native decision accounts out of other protocol
// pools, even when two platforms explicitly publish the same name.
func WithSystemOnePool(ctx context.Context) context.Context {
	return context.WithValue(ctx, systemOnePoolKey{}, true)
}
func compositeAccountServable(ctx context.Context, account *domain.Account) bool {
	if native, _ := ctx.Value(systemOnePoolKey{}).(bool); native {
		return account.IsSystemOneCapable()
	}
	return routing.GenericCompositePoolAccountServable(account)
}

func (s *GatewayService) listGenericCompositePoolAccounts(ctx context.Context, groupID *int64) ([]domain.Account, bool, error) {
	platforms := routing.CompositeCandidatePlatformsFromContext(ctx)
	accounts := make([]domain.Account, 0, len(platforms)*4)
	seen := make(map[int64]struct{})
	for _, platform := range platforms {
		if routing.CompositePoolPlatformDenied(ctx, platform) {
			continue
		}
		// Pin only this list operation; the caller's immutable pool survives retries.
		bucketCtx := routing.WithResolvedTargetPlatform(ctx, platform)
		bucket, _, err := s.listSchedulableAccounts(bucketCtx, groupID, platform, true)
		if err != nil {
			return nil, false, err
		}
		for _, account := range bucket {
			if _, ok := seen[account.ID]; !ok && compositeAccountServable(ctx, &account) {
				accounts = append(accounts, account)
				seen[account.ID] = struct{}{}
			}
		}
	}
	return accounts, false, nil
}
