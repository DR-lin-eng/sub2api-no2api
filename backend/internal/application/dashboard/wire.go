package dashboard

import "github.com/google/wire"

import (
	"database/sql"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
)

// ProvideDashboardAggregationService 创建并启动仪表盘聚合服务
func ProvideDashboardAggregationService(repo ports.DashboardAggregationRepository, timingWheel DashboardRecurringScheduler, lockCache leaderlock.LeaderLockCache, db *sql.DB, cfg *config.Config, settingRepo ports.SettingRepository) *DashboardAggregationService {
	svc := NewDashboardAggregationService(repo, timingWheel, cfg)
	svc.SetLeaderLock(lockCache, db)
	svc.SetRetentionSettingRepository(settingRepo)
	svc.Start()
	return svc
}

var ProviderSet = wire.NewSet(NewDashboardService, ProvideDashboardAggregationService)
