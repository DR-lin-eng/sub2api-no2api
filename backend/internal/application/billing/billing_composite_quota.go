package billing

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

func (s *BillingCacheService) CheckUserPlatformQuotaEligibilityForRequest(ctx context.Context, user *domain.User, group *domain.Group, subscription *domain.UserSubscription, platform string) error {
	if s == nil || user == nil || platform == "" || (s.cfg != nil && s.cfg.RunMode == config.RunModeSimple) {
		return nil
	}
	if group != nil && group.IsSubscriptionType() && subscription != nil {
		return nil
	}
	return s.checkUserPlatformQuotaEligibility(ctx, user.ID, platform)
}
