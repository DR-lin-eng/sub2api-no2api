package identity

import (
	"context"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// snapshotUserPlatformQuotaDefaults writes the configured default limits for a
// new user. It is the single owner shared by signup and administrator created
// users. Missing rows mean unlimited; an explicit zero is a configured limit.
// The write runs outside the caller's transaction so a best-effort failure
// cannot abort user creation.
func SnapshotUserPlatformQuotaDefaults(ctx context.Context, repo ports.UserPlatformQuotaRepository, userID int64, quotas map[string]*domain.DefaultPlatformQuotaSetting) error {
	if repo == nil || userID <= 0 || len(quotas) == 0 {
		return nil
	}
	records := make([]domain.UserPlatformQuotaRecord, 0, len(quotas))
	for platform, quota := range quotas {
		if !quota.HasAnyLimit() {
			continue
		}
		records = append(records, domain.UserPlatformQuotaRecord{
			UserID:          userID,
			Platform:        platform,
			DailyLimitUSD:   quota.DailyLimitUSD,
			WeeklyLimitUSD:  quota.WeeklyLimitUSD,
			MonthlyLimitUSD: quota.MonthlyLimitUSD,
		})
	}
	if len(records) == 0 {
		return nil
	}
	return repo.BulkInsertInitial(dbent.WithoutTx(ctx), records)
}
