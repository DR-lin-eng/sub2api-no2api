package scheduler

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

func GlobalTempUnschedulableEnabled(ctx context.Context, settingService interface{ IsGlobalTempUnschedulableEnabled(context.Context) bool }) bool {
	settingService = nilcontract.Normalize(settingService)
	return settingService == nil || settingService.IsGlobalTempUnschedulableEnabled(ctx)
}

// TempUnschedulableBulkCleaner clears persisted temporary scheduling pauses.
type TempUnschedulableBulkCleaner interface {
	ClearAllTempUnschedulable(ctx context.Context) ([]int64, error)
}

// TempUnschedCacheBulkCleaner clears all temporary scheduling pause cache entries.
type TempUnschedCacheBulkCleaner interface {
	DeleteAllTempUnsched(ctx context.Context) error
}

// GlobalTempUnschedulableCleaner removes active state when the global switch is disabled.
type GlobalTempUnschedulableCleaner struct {
	repo           TempUnschedulableBulkCleaner
	cache          ports.TempUnschedCache
	runtimeBlocker AccountRuntimeBlocker
}

func NewGlobalTempUnschedulableCleaner(
	repo TempUnschedulableBulkCleaner,
	cache ports.TempUnschedCache,
	runtimeBlocker AccountRuntimeBlocker,
) *GlobalTempUnschedulableCleaner {
	return &GlobalTempUnschedulableCleaner{
		repo:           repo,
		cache:          cache,
		runtimeBlocker: runtimeBlocker,
	}
}

func (c *GlobalTempUnschedulableCleaner) Clear(ctx context.Context) (int, error) {
	var accountIDs []int64
	if c != nil && c.repo != nil {
		var err error
		accountIDs, err = c.repo.ClearAllTempUnschedulable(ctx)
		if err != nil {
			return 0, err
		}
	}

	var cacheErr error
	if c != nil && c.cache != nil {
		if bulkCleaner, ok := c.cache.(TempUnschedCacheBulkCleaner); ok {
			cacheErr = bulkCleaner.DeleteAllTempUnsched(ctx)
		}
	}

	if c != nil && c.runtimeBlocker != nil {
		for _, accountID := range accountIDs {
			c.runtimeBlocker.ClearAccountSchedulingBlock(accountID)
		}
	}
	return len(accountIDs), cacheErr
}
