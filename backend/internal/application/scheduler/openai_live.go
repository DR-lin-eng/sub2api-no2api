package scheduler

import (
	"context"
	"errors"
)

func (s *ConcurrencyService) rawLiveConcurrencyCache() (LiveConcurrencyCache, error) {
	if s == nil || s.cache == nil {
		return nil, ErrLiveUnavailable
	}
	cache, ok := s.cache.(LiveConcurrencyCache)
	if !ok {
		return nil, ErrLiveUnavailable
	}
	return cache, nil
}

func (s *ConcurrencyService) AcquireLiveLease(
	ctx context.Context,
	accountID int64,
	accountMax int,
	userID int64,
	userMax int,
	apiKeyID int64,
	apiKeyMax int,
	leaseID string,
	replacements LiveConcurrencyReplacements,
) (bool, error) {
	cache, err := s.rawLiveConcurrencyCache()
	if err != nil {
		return false, err
	}
	if !s.standaloneRequestSlots.Load() {
		return cache.AcquireLiveLease(
			ctx,
			accountID,
			accountMax,
			userID,
			userMax,
			apiKeyID,
			apiKeyMax,
			leaseID,
			replacements,
		)
	}

	localLease := &localLiveLease{}
	userAllowance := boolIntService(replacements.User)
	userSlot, ok := s.acquireStandaloneSlotWithAllowance(&s.localUserSlots, userID, userMax, userAllowance)
	if !ok {
		return false, errors.New("standalone Live user slot registry is full")
	}
	if userSlot == nil || !userSlot.Acquired {
		return false, nil
	}
	localLease.userRelease = userSlot.ReleaseFunc

	apiKeyAllowance := boolIntService(replacements.APIKey)
	apiKeySlot, ok := s.acquireStandaloneSlotWithAllowance(&s.localAPIKeySlots, apiKeyID, apiKeyMax, apiKeyAllowance)
	if !ok {
		localLease.release()
		return false, errors.New("standalone Live API-key slot registry is full")
	}
	if apiKeySlot == nil || !apiKeySlot.Acquired {
		localLease.release()
		return false, nil
	}
	localLease.apiKeyRelease = apiKeySlot.ReleaseFunc

	// Standalone user/API-key request slots live in-process, so only the account
	// replacement exists in Redis. Redis still stores all three Live members for
	// lifecycle refresh and a later deployment-mode transition.
	redisReplacements := replacements
	redisReplacements.User = false
	redisReplacements.APIKey = false
	acquired, acquireErr := cache.AcquireLiveLease(
		ctx,
		accountID,
		accountMax,
		userID,
		0,
		apiKeyID,
		0,
		leaseID,
		redisReplacements,
	)
	if acquireErr != nil || !acquired {
		localLease.release()
		return acquired, acquireErr
	}
	if existing, loaded := s.localLiveLeases.LoadOrStore(leaseID, localLease); loaded {
		localLease.release()
		if existing == nil {
			return false, errors.New("standalone Live lease registry is inconsistent")
		}
	}
	return true, nil
}

func (s *ConcurrencyService) RefreshLiveLease(
	ctx context.Context,
	accountID, userID, apiKeyID int64,
	leaseID string,
) (bool, error) {
	cache, err := s.rawLiveConcurrencyCache()
	if err != nil {
		return false, err
	}
	if s.standaloneRequestSlots.Load() {
		if _, ok := s.localLiveLeases.Load(leaseID); !ok {
			return false, nil
		}
	}
	return cache.RefreshLiveLease(ctx, accountID, userID, apiKeyID, leaseID)
}

func (s *ConcurrencyService) ReleaseLiveLease(
	ctx context.Context,
	accountID, userID, apiKeyID int64,
	leaseID string,
) error {
	cache, cacheErr := s.rawLiveConcurrencyCache()
	var releaseErr error
	if cacheErr == nil {
		releaseErr = cache.ReleaseLiveLease(ctx, accountID, userID, apiKeyID, leaseID)
	}
	if local, ok := s.localLiveLeases.LoadAndDelete(leaseID); ok {
		if lease, valid := local.(*localLiveLease); valid {
			lease.release()
		}
	}
	if cacheErr != nil {
		return cacheErr
	}
	return releaseErr
}

func boolIntService(value bool) int {
	if value {
		return 1
	}
	return 0
}
