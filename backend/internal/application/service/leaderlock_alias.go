package service

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
)

// Compatibility names retain the pre-migration application API.
type LeaderLockCache = leaderlock.LeaderLockCache

type RenewableLeaderLockCache = leaderlock.RenewableLeaderLockCache
