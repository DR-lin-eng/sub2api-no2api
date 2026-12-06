package backup

import (
	"database/sql"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/google/wire"
)

// ProvideBackupService creates and starts BackupService
func ProvideBackupService(
	settingRepo ports.SettingRepository,
	cfg *config.Config,
	encryptor ports.SecretEncryptor,
	storeFactory BackupObjectStoreFactory,
	dumper DBDumper,
	lockCache leaderlock.LeaderLockCache,
	db *sql.DB,
	cluster ports.ClusterTaskCoordinator,
) *BackupService {
	svc := NewBackupService(settingRepo, cfg, encryptor, storeFactory, dumper)
	svc.SetLeaderLock(lockCache, db)
	svc.SetClusterTaskCoordinator(cluster)
	if cfg.Deployment.WorkerEnabledResolved() {
		svc.Start()
	}
	return svc
}

var ProviderSet = wire.NewSet(ProvideBackupService)
