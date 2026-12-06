package accounts

import (
	"database/sql"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
)

// ProvideAccountQualityMonitoringService creates the independent quality
// monitoring runner. Its settings, lock and persisted state are isolated from
// the account health inspection runner.
func ProvideAccountQualityMonitoringService(
	accountRepo ports.AccountRepository,
	settingRepo ports.SettingRepository,
	lockCache leaderlock.LeaderLockCache,
	db *sql.DB,
	cfg *config.Config,
	accountTestSvc *AccountTestService,
	qualityProcessor AccountQualityArtifactProcessor,
	qualityArtifacts ports.AccountQualityArtifactRepository,
	groupRepo ports.GroupRepository,
) *AccountQualityMonitoringService {
	svc := NewAccountQualityMonitoringService(accountRepo, settingRepo, accountTestSvc, qualityProcessor, qualityArtifacts, groupRepo)
	svc.SetLeaderLock(lockCache, db)
	if cfg != nil && cfg.Deployment.WorkerEnabledResolved() {
		svc.Start()
	}
	return svc
}
