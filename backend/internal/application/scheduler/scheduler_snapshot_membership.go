package scheduler

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Snapshot membership follows persistent configuration. Cooldowns expire on
// reads and never require a database write or periodic rebuild to rejoin.
func (s *SchedulerSnapshotService) loadAccountsFromDB(ctx context.Context, bucket domain.SchedulerBucket, useMixed bool) ([]domain.Account, error) {
	if domain.ImageIndependentSchedulingFromContext(ctx) {
		return s.loadImageSchedulingAccountsFromDB(ctx, bucket, useMixed)
	}
	if s.accountRepo == nil {
		return nil, ErrSchedulerCacheNotReady
	}
	var groupID *int64
	if !s.cfg.UsesSharedSimpleModePool() && bucket.GroupID > 0 {
		groupID = &bucket.GroupID
	}
	platforms := []string{bucket.Platform}
	if useMixed {
		platforms = append(platforms, domain.PlatformAntigravity)
	}
	accounts, err := s.accountRepo.ListModelAvailabilityCandidates(ctx, groupID, platforms, s.cfg.UsesSharedSimpleModePool())
	if err != nil || !useMixed {
		return accounts, err
	}
	filtered := make([]domain.Account, 0, len(accounts))
	for _, account := range accounts {
		if account.Platform == domain.PlatformAntigravity && !account.IsMixedSchedulingEnabled() {
			continue
		}
		filtered = append(filtered, account)
	}
	return filtered, nil
}

func schedulableAccountValues(accounts []domain.Account) []domain.Account {
	result := make([]domain.Account, 0, len(accounts))
	for _, account := range accounts {
		if account.IsSchedulable() {
			result = append(result, account)
		}
	}
	return result
}

func derefSchedulableAccounts(accounts []*domain.Account, groupID *int64, requireMembership bool) []domain.Account {
	result := make([]domain.Account, 0, len(accounts))
	for _, account := range accounts {
		if account != nil && (!requireMembership || account.MatchesSchedulingGroup(groupID)) && account.IsSchedulable() {
			result = append(result, *account)
		}
	}
	return result
}

func (s *SchedulerSnapshotService) loadImageSchedulingAccountsFromDB(ctx context.Context, bucket domain.SchedulerBucket, useMixed bool) ([]domain.Account, error) {
	if s.accountRepo == nil {
		return nil, ErrSchedulerCacheNotReady
	}
	groupID := bucket.GroupID
	if s.cfg.UsesSharedSimpleModePool() {
		groupID = 0
	}

	if useMixed {
		platforms := []string{bucket.Platform, domain.PlatformAntigravity}
		var accounts []domain.Account
		var err error
		if groupID > 0 {
			accounts, err = s.accountRepo.ListSchedulableByGroupIDAndPlatforms(ctx, groupID, platforms)
		} else if s.cfg.UsesSharedSimpleModePool() {
			accounts, err = s.accountRepo.ListSchedulableByPlatforms(ctx, platforms)
		} else {
			accounts, err = s.accountRepo.ListSchedulableUngroupedByPlatforms(ctx, platforms)
		}
		if err != nil {
			return nil, err
		}
		filtered := make([]domain.Account, 0, len(accounts))
		for _, acc := range accounts {
			if acc.Platform == domain.PlatformAntigravity && !acc.IsMixedSchedulingEnabled() {
				continue
			}
			filtered = append(filtered, acc)
		}
		return filtered, nil
	}

	if groupID > 0 {
		return s.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, groupID, bucket.Platform)
	}
	if s.cfg.UsesSharedSimpleModePool() {
		return s.accountRepo.ListSchedulableByPlatform(ctx, bucket.Platform)
	}
	return s.accountRepo.ListSchedulableUngroupedByPlatform(ctx, bucket.Platform)
}
