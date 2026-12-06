package accounts

import (
	sql "database/sql"
	"github.com/google/wire"
	time "time"

	cluster "github.com/DR-lin-eng/sub2api-no2api/internal/application/cluster"
	claudeupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/claude"
	config "github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	leaderlock "github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
)

// ProvideAccountExpiryService creates and starts AccountExpiryService.
func ProvideAccountExpiryService(accountRepo ports.AccountRepository, rateLimitService AccountQuotaResetAutoEnabler) *AccountExpiryService {
	svc := NewAccountExpiryService(accountRepo, time.Minute)
	svc.SetOpenAIOAuthQuotaResetAutoEnabler(rateLimitService)
	svc.Start()
	return svc
}

// ProvideClaudeResetCreditService wires the Claude reset query and, with the
// idempotency store and Redis leases, manual redemption.
func ProvideClaudeResetCreditService(accounts ports.AccountRepository, tokens *claudeupstream.ClaudeTokenProvider, proxies ports.ProxyRepository, idem AccountRedemptionCoordinator, locks leaderlock.LeaderLockCache, cfg *config.Config, usage *UsageCache) *ClaudeResetCreditService {
	s := NewClaudeResetCreditService(accounts, tokens, proxies)
	s.cfg, s.usage = cfg, usage
	s.ConfigureRedemption(idem, locks)
	return s
}

// ProvideScheduledTestService creates ScheduledTestService.
func ProvideScheduledTestService(
	planRepo ports.ScheduledTestPlanRepository,
	resultRepo ports.ScheduledTestResultRepository,
) *ScheduledTestService {
	return NewScheduledTestService(planRepo, resultRepo)
}

// ProvideScheduledTestRunnerService creates and starts ScheduledTestRunnerService.
func ProvideScheduledTestRunnerService(
	planRepo ports.ScheduledTestPlanRepository,
	scheduledSvc *ScheduledTestService,
	accountTestSvc *AccountTestService,
	rateLimitSvc AccountTestRecoveryUpdater,
	lockCache leaderlock.LeaderLockCache,
	db *sql.DB,
	cfg *config.Config,
	cluster *cluster.ClusterService,
) *ScheduledTestRunnerService {
	svc := NewScheduledTestRunnerService(planRepo, scheduledSvc, accountTestSvc, rateLimitSvc, cfg)
	svc.SetLeaderLock(lockCache, db)
	svc.SetClusterTaskCoordinator(cluster)
	if cfg.Deployment.WorkerEnabledResolved() {
		svc.Start()
	}
	return svc
}

// ProvideAccountInspectionService creates and starts the account inspection runner.
// Manual runs remain available even when worker scheduling is disabled.
func ProvideAccountInspectionService(
	accountRepo ports.AccountRepository,
	usageService *AccountUsageService,
	settingRepo ports.SettingRepository,
	lockCache leaderlock.LeaderLockCache,
	db *sql.DB,
	cfg *config.Config,
) *AccountInspectionService {
	svc := NewAccountInspectionService(accountRepo, usageService, settingRepo)
	svc.SetLeaderLock(lockCache, db)
	if cfg != nil && cfg.Deployment.WorkerEnabledResolved() {
		svc.Start()
	}
	return svc
}

var ProviderSet = wire.NewSet(
	NewAccountService,
	NewCompositeTokenCacheInvalidator,
	ProvideAccountRuntimeStateCleaner,
	ProvideUpstreamBillingProbeService,
	ProvideAccountExpiryService,
	NewUsageCache,
	ProvideClaudeResetCreditService,
	ProvideScheduledTestService,
	ProvideScheduledTestRunnerService,
	ProvideAccountInspectionService,
	ProvideAccountQualityMonitoringService,
)
