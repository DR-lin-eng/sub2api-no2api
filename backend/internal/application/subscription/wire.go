package subscription

import (
	"database/sql"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(ProvideSubscriptionExpiryService, NewSubscriptionService)

// ProvideSubscriptionExpiryService creates and starts SubscriptionExpiryService.
func ProvideSubscriptionExpiryService(userSubRepo ports.UserSubscriptionRepository, settingRepo ports.SettingRepository, notificationEmailService SubscriptionExpiryNotifier, lockCache leaderlock.LeaderLockCache, db *sql.DB) *SubscriptionExpiryService {
	svc := NewSubscriptionExpiryService(userSubRepo, time.Minute)
	svc.SetSettingRepository(settingRepo)
	svc.SetNotificationEmailService(notificationEmailService)
	svc.SetLeaderLock(lockCache, db)
	svc.Start()
	return svc
}
