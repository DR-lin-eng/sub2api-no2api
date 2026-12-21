package scheduler

import (
	"context"
	"errors"
	"os"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/sysutil"

	"github.com/google/wire"
)

// ProvideConcurrencyService creates ConcurrencyService and starts slot cleanup worker.
func ProvideConcurrencyService(cache ports.ConcurrencyCache, accountRepo ports.AccountRepository, cfg *config.Config) *ConcurrencyService {
	svc := NewConcurrencyService(cache)
	if cfg != nil {
		// Overlapping workers must share user and API key limits from the first generation.
		svc.SetStandaloneRequestSlots(!cfg.Deployment.IsMultiInstance() && !sysutil.HasSupervisorReload())
	}
	if (cfg == nil || (!cfg.Gateway.Scheduling.SkipStartupSlotCleanup && !cfg.Deployment.IsMultiInstance())) && os.Getenv(sysutil.SkipStartupSlotCleanupEnv) != "1" {
		if err := svc.CleanupStaleProcessSlots(context.Background()); err != nil {
			logger.LegacyPrintf("service.concurrency", "Warning: startup cleanup stale process slots failed: %v", err)
		}
	}
	if cfg != nil {
		svc.SetAccountLoadBatchCacheTTL(time.Duration(cfg.Gateway.Scheduling.LoadBatchCacheTTLMS) * time.Millisecond)
		svc.StartSlotCleanupWorker(accountRepo, cfg.Gateway.Scheduling.SlotCleanupInterval)
	}
	return svc
}

var ProviderSet = wire.NewSet(ProvideUserMessageQueueService,
	ProvideConcurrencyService,
	ProvideRateLimitService,
	ProvideSchedulerSnapshotService,
)

// ProvideRateLimitService creates RateLimitService with optional dependencies.
func ProvideRateLimitService(
	accountRepo ports.AccountRepository,
	usageRepo ports.UsageLogRepository,
	cfg *config.Config,
	geminiQuotaService RateLimitGeminiQuotaReader,
	tempUnschedCache ports.TempUnschedCache,
	timeoutCounterCache ports.TimeoutCounterCache,
	openAI403CounterCache ports.OpenAI403CounterCache,
	openAIFailureCounterCache ports.OpenAIFailureCounterCache,
	settingService RateLimitSettingsReader,
	tokenCacheInvalidator ports.TokenCacheInvalidator,
	balanceAlerts ports.BalanceAlertSink,
) *RateLimitService {
	svc := NewRateLimitService(accountRepo, usageRepo, cfg, geminiQuotaService, tempUnschedCache)
	svc.balanceAlerts = balanceAlerts
	svc.SetTimeoutCounterCache(timeoutCounterCache)
	svc.SetOpenAI403CounterCache(openAI403CounterCache)
	svc.SetOpenAIFailureCounterCache(openAIFailureCounterCache)
	svc.SetSettingService(settingService)
	svc.SetTokenCacheInvalidator(tokenCacheInvalidator)
	return svc
}

// ProvideSchedulerSnapshotService creates and starts SchedulerSnapshotService.
func ProvideSchedulerSnapshotService(
	cache ports.SchedulerCache,
	outboxRepo ports.SchedulerOutboxRepository,
	accountRepo ports.AccountRepository,
	groupRepo ports.GroupRepository,
	settingRepo ports.SettingRepository,
	cfg *config.Config,
) *SchedulerSnapshotService {
	svc := NewSchedulerSnapshotService(cache, outboxRepo, accountRepo, groupRepo, cfg)
	svc.SetSchedulerEngineSettingRepository(settingRepo)
	limitValues := map[string]string{}
	if settingRepo != nil {
		values, err := settingRepo.GetMultiple(context.Background(), []string{
			domain.SettingKeySchedulerV2CandidateLimit,
			domain.SettingKeySchedulerV2ScanLimit,
		})
		if err != nil {
			logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] load v2 limits failed: %v", err)
		} else {
			limitValues = values
		}
	}
	candidateLimit, scanLimit := appsettings.ParseSchedulerV2Limits(
		limitValues[domain.SettingKeySchedulerV2CandidateLimit],
		limitValues[domain.SettingKeySchedulerV2ScanLimit],
	)
	if err := svc.ConfigureSchedulerV2Limits(context.Background(), candidateLimit, scanLimit); err != nil {
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] publish v2 limits failed: %v", err)
	}
	state := appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineLegacy, Status: appsettings.SchedulerEngineStatusDisabled}
	enabled := false
	if settingRepo != nil {
		value, err := settingRepo.GetValue(context.Background(), domain.SettingKeySchedulerV2Enabled)
		if err == nil {
			enabled = value == "true"
		} else if !errors.Is(err, domain.ErrSettingNotFound) {
			logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] load v2 setting failed: %v", err)
		}
	}
	if enabled {
		state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusBuilding}
	}
	if v2Cache, ok := cache.(ports.SchedulerV2Cache); ok {
		current, err := v2Cache.GetSchedulerEngineState(context.Background())
		if err == nil && enabled && current.Engine == appsettings.SchedulerEngineV2 && current.Status == appsettings.SchedulerEngineStatusActive {
			state = current
		}
		if !enabled && err == nil && current.V2Enabled() {
			if clearErr := v2Cache.InvalidateLegacySnapshots(context.Background()); clearErr != nil {
				logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] invalidate stale legacy snapshots failed: %v", clearErr)
			}
		}
		if err := v2Cache.SetSchedulerEngineState(context.Background(), state); err != nil {
			logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] publish engine state failed: %v", err)
		}
	}
	svc.ConfigureSchedulerEngineState(state)
	svc.Start()
	return svc
}

// ProvideUserMessageQueueService 创建用户消息串行队列服务并启动清理 worker
func ProvideUserMessageQueueService(cache ports.UserMsgQueueCache, rpmCache ports.RPMCache, cfg *config.Config) *UserMessageQueueService {
	svc := NewUserMessageQueueService(cache, rpmCache, &cfg.Gateway.UserMessageQueue)
	if cfg.Gateway.UserMessageQueue.CleanupIntervalSeconds > 0 {
		svc.StartCleanupWorker(time.Duration(cfg.Gateway.UserMessageQueue.CleanupIntervalSeconds) * time.Second)
	}
	return svc
}
