package proxy

import (
	"database/sql"

	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
)

// ProvideProxyHealthService starts the persisted automatic proxy-pool monitor.
func ProvideProxyHealthService(
	proxyRepo ports.ProxyRepository,
	settingService ProxyAssignmentSettingsReader,
	prober ports.ProxyExitInfoProber,
	lockCache leaderlock.LeaderLockCache,
	db *sql.DB,
) *ProxyHealthService {
	healthRepo, _ := proxyRepo.(ports.ProxyHealthRepository)
	svc := NewProxyHealthService(healthRepo, settingService, prober)
	svc.SetLeaderLock(lockCache, db)
	svc.Start()
	return svc
}
