package service

import (
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
)

// newRateLimitServiceForTest creates a RateLimitService with the given mock repo.
func newRateLimitServiceForTest(repo AccountRepository) *RateLimitService {
	return appscheduler.NewRateLimitService(repo, nil, nil, nil, nil)
}
