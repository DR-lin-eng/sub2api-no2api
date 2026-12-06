package ports

import "github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"

// Lock contracts are shared with the low-level lease helper without introducing
// an upward dependency from shared to application ports.
type LeaderLockCache = leaderlock.LeaderLockCache
type RenewableLeaderLockCache = leaderlock.RenewableLeaderLockCache
