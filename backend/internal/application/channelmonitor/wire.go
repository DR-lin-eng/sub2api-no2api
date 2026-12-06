package channelmonitor

import (
	"database/sql"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/google/wire"
)

// ProvideChannelMonitorService 创建渠道监控服务（CRUD + RunCheck + 用户视图聚合）。
// 加密器复用 wire 中已注入的 SecretEncryptor（AES-256-GCM）。
func ProvideChannelMonitorService(
	repo ChannelMonitorRepository,
	encryptor ports.SecretEncryptor,
	channelRepo ChannelLookup,
	groupRepo ChannelMonitorGroupRepository,
	settingService ChannelMonitorViewerPolicyReader,
) *ChannelMonitorService {
	svc := NewChannelMonitorService(repo, encryptor, channelRepo)
	svc.SetGroupRepository(groupRepo)
	svc.SetViewerPolicyReader(settingService)
	if rankingRepo, ok := repo.(ChannelMonitorUserRankingRepository); ok {
		svc.SetUserRankingRepository(rankingRepo)
	}
	return svc
}

// ProvideChannelMonitorRunner 创建并启动渠道监控调度器。
// 通过 SetScheduler 注入回 service 后再 Start，确保启动时加载所有 enabled monitor，
// 后续 CRUD 也能即时同步任务表。Runner.Stop 由 cleanup function 调用。
// settingService 用于 runner 每次 fire 读取功能开关。
func ProvideChannelMonitorRunner(svc *ChannelMonitorService, settingService RuntimeSettingsReader, lockCache leaderlock.LeaderLockCache, db *sql.DB, cfg *config.Config, cluster ports.ClusterTaskCoordinator) *ChannelMonitorRunner {
	r := NewChannelMonitorRunner(svc, settingService)
	r.SetLeaderLock(lockCache, db)
	r.SetClusterTaskCoordinator(cluster)
	if cfg.Deployment.WorkerEnabledResolved() {
		svc.SetScheduler(r)
		r.Start()
	}
	return r
}

var ProviderSet = wire.NewSet(ProvideChannelMonitorService, ProvideChannelMonitorRunner, NewChannelMonitorRequestTemplateService)
