package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"sync"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
)

var (
	ErrSchedulerCacheNotReady           = errors.New("scheduler cache not ready")
	ErrSchedulerCacheUnavailable        = errors.New("scheduler cache unavailable")
	ErrSchedulerFallbackLimited         = errors.New("scheduler db fallback limited")
	ErrSchedulerGroupLifecycleLeaseBusy = errors.New("scheduler group lifecycle lease busy")
	ErrSchedulerBucketRebuildBusy       = errors.New("scheduler bucket rebuild busy")
	schedulerV2ActivationBucket         = domain.SchedulerBucket{GroupID: -1, Platform: "engine", Mode: "activation"}
)

const (
	outboxEventTimeout                    = 2 * time.Minute
	schedulerOutboxCleanupBatch           = 5000
	schedulerGroupLifecycleTimeout        = 30 * time.Second
	schedulerGroupLifecycleLeaseTTL       = 60 * time.Second
	schedulerGroupLifecycleReleaseTimeout = 2 * time.Second
	outboxRebuildRetryBaseDelay           = 5 * time.Second
	outboxRebuildRetryMaxDelay            = 5 * time.Minute
	outboxMaxIDErrorLogSampleInterval     = time.Minute
	schedulerV2FullRebuildFloor           = 6 * time.Hour
	schedulerEngineStateRefreshInterval   = 250 * time.Millisecond
)

// batchSeenKey tracks completed per-platform rebuilds and group lifecycle work
// within one pollOutbox call.
type batchSeenKey struct {
	groupID   int64
	platform  string
	lifecycle bool
}

type schedulerBucketWriteTask struct {
	bucket domain.SchedulerBucket
	token  domain.SchedulerBucketWriteToken
}

type schedulerAccountQueryKey struct {
	groupID  int64
	platform string
}

// 查询结果只在一次 rebuild batch 内，按原始 groupID+platform 复用成功的 single/forced 查询；
// mixed 与历史模式保持独立。每个 task 都用 defer 消费 remaining，最后一个消费者会立即释放结果，
// 避免把账号切片的生命周期扩大到整轮 full rebuild。
type schedulerAccountQueryCache struct {
	remaining          map[schedulerAccountQueryKey]int
	accounts           map[schedulerAccountQueryKey][]domain.Account
	snapshotAccountIDs map[schedulerAccountQueryKey][]int64
	v2Remaining        map[int64]int
	v2Accounts         map[int64][]domain.Account
}

// schedulerSnapshotAccountIDWriter 是 SchedulerCache 的可选批次优化能力。
// 首次完整发布成功后返回实际可编码账号 ID；同一查询结果的后续桶只需发布这些 ID，
// 避免重复序列化并覆盖全局账号缓存。未实现该接口的缓存继续走原 SetSnapshot 路径。
type schedulerSnapshotAccountIDWriter interface {
	SetSnapshotAndReturnAccountIDs(ctx context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accounts []domain.Account) ([]int64, error)
	SetSnapshotByAccountIDs(ctx context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accountIDs []int64) error
}

func newSchedulerAccountQueryCache(taskSets ...[]schedulerBucketWriteTask) *schedulerAccountQueryCache {
	queries := &schedulerAccountQueryCache{
		remaining:          make(map[schedulerAccountQueryKey]int),
		accounts:           make(map[schedulerAccountQueryKey][]domain.Account),
		snapshotAccountIDs: make(map[schedulerAccountQueryKey][]int64),
		v2Remaining:        make(map[int64]int),
		v2Accounts:         make(map[int64][]domain.Account),
	}
	for _, tasks := range taskSets {
		for _, task := range tasks {
			queries.v2Remaining[task.bucket.GroupID]++
			if key, ok := schedulerAccountQueryKeyForBucket(task.bucket); ok {
				queries.remaining[key]++
			}
		}
	}
	return queries
}

func schedulerAccountQueryKeyForBucket(bucket domain.SchedulerBucket) (schedulerAccountQueryKey, bool) {
	if bucket.Mode != appsettings.SchedulerModeSingle && bucket.Mode != appsettings.SchedulerModeForced {
		return schedulerAccountQueryKey{}, false
	}
	return schedulerAccountQueryKey{groupID: bucket.GroupID, platform: bucket.Platform}, true
}

func (c *schedulerAccountQueryCache) release(bucket domain.SchedulerBucket) {
	if c == nil {
		return
	}
	v2Remaining := c.v2Remaining[bucket.GroupID] - 1
	if v2Remaining <= 0 {
		delete(c.v2Remaining, bucket.GroupID)
		delete(c.v2Accounts, bucket.GroupID)
	} else {
		c.v2Remaining[bucket.GroupID] = v2Remaining
	}
	key, ok := schedulerAccountQueryKeyForBucket(bucket)
	if !ok {
		return
	}
	remaining := c.remaining[key] - 1
	if remaining <= 0 {
		delete(c.remaining, key)
		delete(c.accounts, key)
		delete(c.snapshotAccountIDs, key)
		return
	}
	c.remaining[key] = remaining
}

type schedulerGroupLifecyclePlan struct {
	active bool
	tasks  []schedulerBucketWriteTask
}

type schedulerActiveGroupIDLister interface {
	ListActiveIDs(ctx context.Context) ([]int64, error)
}

type SchedulerSnapshotService struct {
	cache                        ports.SchedulerCache
	outboxRepo                   ports.SchedulerOutboxRepository
	accountRepo                  ports.AccountRepository
	groupRepo                    ports.GroupRepository
	settingRepo                  ports.SettingRepository
	cfg                          *config.Config
	stopCh                       chan struct{}
	stopOnce                     sync.Once
	wg                           sync.WaitGroup
	fallbackLimit                *fallbackLimiter
	lagMu                        sync.Mutex
	lagFailures                  int
	outboxRebuildLatched         bool
	outboxRebuildRunning         bool
	outboxRebuildFailures        int
	outboxRebuildRetryAt         time.Time
	outboxRebuildRetryReason     string
	outboxLagWarningActive       bool
	outboxMaxIDErrorLastLoggedAt time.Time

	fullRebuildRunMu     sync.Mutex
	fullRebuildStateMu   sync.Mutex
	fullRebuildRequested uint64
	fullRebuildCompleted uint64
	fullRebuildLastErr   error

	engineMu               sync.RWMutex
	engineState            appsettings.SchedulerEngineState
	engineStateRefreshedAt time.Time
	engineRefreshMu        sync.Mutex
	engineRecoveryMu       sync.Mutex
	v2LimitsMu             sync.RWMutex
	v2CandidateLimit       int
	v2ScanLimit            int
	activationMu           sync.Mutex
	v2RebuildMu            sync.Mutex
	v2LastRebuild          time.Time
}

func NewSchedulerSnapshotService(
	cache ports.SchedulerCache,
	outboxRepo ports.SchedulerOutboxRepository,
	accountRepo ports.AccountRepository,
	groupRepo ports.GroupRepository,
	cfg *config.Config,
) *SchedulerSnapshotService {
	maxQPS := 0
	if cfg != nil {
		maxQPS = cfg.Gateway.Scheduling.DbFallbackMaxQPS
	}
	return &SchedulerSnapshotService{
		cache:            cache,
		outboxRepo:       outboxRepo,
		accountRepo:      accountRepo,
		groupRepo:        groupRepo,
		cfg:              cfg,
		stopCh:           make(chan struct{}),
		fallbackLimit:    newFallbackLimiter(maxQPS),
		v2CandidateLimit: appsettings.DefaultSchedulerCandidateFetchLimit,
		v2ScanLimit:      appsettings.DefaultSchedulerCandidateScanLimit,
		engineState: appsettings.SchedulerEngineState{
			Engine:         appsettings.SchedulerEngineLegacy,
			Status:         appsettings.SchedulerEngineStatusDisabled,
			CandidateLimit: appsettings.DefaultSchedulerCandidateFetchLimit,
			ScanLimit:      appsettings.DefaultSchedulerCandidateScanLimit,
		},
	}
}

func (s *SchedulerSnapshotService) Start() {
	if s == nil || s.cache == nil {
		return
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.runInitialRebuild()
	}()

	interval := s.outboxPollInterval()
	if s.outboxRepo != nil && interval > 0 {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.runOutboxWorker(interval)
		}()
	}

	fullInterval := s.fullRebuildInterval()
	if fullInterval > 0 {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.runFullRebuildWorker(fullInterval)
		}()
	}
}

func (s *SchedulerSnapshotService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	s.wg.Wait()
}

func (s *SchedulerSnapshotService) ListSchedulableAccounts(ctx context.Context, groupID *int64, platform string, hasForcePlatform bool) ([]domain.Account, bool, error) {
	useMixed := (platform == domain.PlatformAnthropic || platform == domain.PlatformGemini) && !hasForcePlatform
	if err := ctx.Err(); err != nil {
		return nil, useMixed, err
	}
	mode := s.resolveMode(platform, hasForcePlatform)
	bucket := s.bucketFor(groupID, platform, mode)
	// Image candidates include healthy accounts whose persistent switch is off.
	// Never publish this pool into either ordinary scheduler cache/index.
	if domain.ImageIndependentSchedulingFromContext(ctx) {
		readCtx, cancel := s.withFallbackTimeout(ctx)
		defer cancel()
		accounts, err := s.loadAccountsFromDB(readCtx, bucket, useMixed)
		return accounts, useMixed, err
	}
	if s.schedulerV2Enabled(ctx) {
		accounts, err := s.listSchedulerV2Accounts(ctx, bucket)
		return accounts, useMixed, err
	}

	var writeToken domain.SchedulerBucketWriteToken
	canPublish := false

	if s.cache != nil {
		cached, hit, err := s.cache.GetSnapshot(ctx, bucket)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, useMixed, ctxErr
		}
		if err != nil {
			logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] cache read failed: bucket=%s err=%v", bucket.String(), err)
		} else if hit {
			// A shared-pool node may have written bucket zero before isolation was enabled.
			return derefSchedulableAccounts(cached, groupID, s.cfg.SimpleModeGroupIsolationEnabled()), useMixed, nil
		}
		token, err := s.cache.CaptureBucketWriteToken(ctx, bucket)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, useMixed, ctxErr
		}
		if err != nil {
			if errors.Is(err, ErrSchedulerBucketRetired) || errors.Is(err, ErrSchedulerBucketWriteFenced) {
				slog.Debug("[Scheduler] cache publish fenced", "bucket", bucket.String())
			} else {
				logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] cache publish token failed: bucket=%s err=%v", bucket.String(), err)
			}
		} else {
			writeToken = token
			canPublish = true
		}
	}

	if err := s.guardFallback(ctx); err != nil {
		return nil, useMixed, err
	}

	fallbackCtx, cancel := s.withFallbackTimeout(ctx)
	defer cancel()

	accounts, err := s.loadAccountsFromDB(fallbackCtx, bucket, useMixed)
	if err != nil {
		return nil, useMixed, err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, useMixed, ctxErr
	}

	if s.cache != nil && canPublish {
		if err := s.cache.SetSnapshot(fallbackCtx, bucket, writeToken, accounts); err != nil {
			if errors.Is(err, ErrSchedulerBucketRetired) || errors.Is(err, ErrSchedulerBucketWriteFenced) {
				slog.Debug("[Scheduler] cache publish fenced", "bucket", bucket.String())
			} else {
				logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] cache write failed: bucket=%s err=%v", bucket.String(), err)
			}
		}
	}

	return schedulableAccountValues(accounts), useMixed, nil
}

func (s *SchedulerSnapshotService) SchedulerEngineState(ctx context.Context) appsettings.SchedulerEngineState {
	now := time.Now()
	s.engineMu.RLock()
	state := s.engineState
	refreshedAt := s.engineStateRefreshedAt
	s.engineMu.RUnlock()
	if validSchedulerEngineState(state) && now.Sub(refreshedAt) < schedulerEngineStateRefreshInterval {
		return state
	}
	if !s.engineRefreshMu.TryLock() {
		// A concurrent request is already refreshing the shared state. Returning
		// the last valid snapshot bounds Redis traffic without serializing callers.
		if validSchedulerEngineState(state) {
			return state
		}
		s.engineRefreshMu.Lock()
		s.engineMu.RLock()
		state = s.engineState
		s.engineMu.RUnlock()
		s.engineRefreshMu.Unlock()
		return state
	}
	defer s.engineRefreshMu.Unlock()

	s.engineMu.RLock()
	state = s.engineState
	refreshedAt = s.engineStateRefreshedAt
	s.engineMu.RUnlock()
	if validSchedulerEngineState(state) && time.Since(refreshedAt) < schedulerEngineStateRefreshInterval {
		return state
	}
	if cache, ok := s.cache.(ports.SchedulerV2Cache); ok {
		fresh, err := cache.GetSchedulerEngineState(ctx)
		if err == nil && validSchedulerEngineState(fresh) {
			s.setLocalEngineState(fresh)
			return fresh
		}
	}
	if state, recovered := s.recoverSchedulerEngineState(ctx); recovered {
		return state
	}
	return state
}

func validSchedulerEngineState(state appsettings.SchedulerEngineState) bool {
	if appsettings.ValidateSchedulerV2Limits(state.CandidateLimit, state.ScanLimit) != nil {
		return false
	}
	switch state.Engine {
	case appsettings.SchedulerEngineLegacy:
		return state.Status == appsettings.SchedulerEngineStatusDisabled
	case appsettings.SchedulerEngineV2:
		return state.Status == appsettings.SchedulerEngineStatusBuilding ||
			state.Status == appsettings.SchedulerEngineStatusActive ||
			state.Status == appsettings.SchedulerEngineStatusFailed
	default:
		return false
	}
}

func (s *SchedulerSnapshotService) recoverSchedulerEngineState(ctx context.Context) (appsettings.SchedulerEngineState, bool) {
	cache, cacheOK := s.cache.(ports.SchedulerV2Cache)
	if !cacheOK || s.settingRepo == nil {
		return appsettings.SchedulerEngineState{}, false
	}
	s.engineRecoveryMu.Lock()
	defer s.engineRecoveryMu.Unlock()

	if state, err := cache.GetSchedulerEngineState(ctx); err == nil && validSchedulerEngineState(state) {
		s.setLocalEngineState(state)
		return state, true
	}
	value, err := s.settingRepo.GetValue(ctx, domain.SettingKeySchedulerV2Enabled)
	if err != nil && !errors.Is(err, domain.ErrSettingNotFound) {
		return appsettings.SchedulerEngineState{}, false
	}
	limitValues, err := s.settingRepo.GetMultiple(ctx, []string{
		domain.SettingKeySchedulerV2CandidateLimit,
		domain.SettingKeySchedulerV2ScanLimit,
	})
	if err != nil {
		return appsettings.SchedulerEngineState{}, false
	}
	candidateLimit, scanLimit := appsettings.ParseSchedulerV2Limits(
		limitValues[domain.SettingKeySchedulerV2CandidateLimit],
		limitValues[domain.SettingKeySchedulerV2ScanLimit],
	)
	state := appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineLegacy, Status: appsettings.SchedulerEngineStatusDisabled}
	if value == "true" {
		state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusBuilding}
	}
	state.CandidateLimit = candidateLimit
	state.ScanLimit = scanLimit
	s.setLocalEngineState(state)
	if err := cache.SetSchedulerV2Limits(ctx, candidateLimit, scanLimit); err != nil {
		return state, true
	}
	if err := cache.SetSchedulerEngineState(ctx, state); err != nil {
		return state, true
	}
	if state.V2Enabled() {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.activateSchedulerV2("engine_state_recovery")
		}()
	}
	return state, true
}

func (s *SchedulerSnapshotService) SetSchedulerEngineSettingRepository(repo ports.SettingRepository) {
	s.settingRepo = repo
}

func (s *SchedulerSnapshotService) SetSchedulerV2Enabled(ctx context.Context, enabled bool, candidateLimit, scanLimit int) error {
	if err := appsettings.ValidateSchedulerV2Limits(candidateLimit, scanLimit); err != nil {
		return err
	}
	cache, ok := s.cache.(ports.SchedulerV2Cache)
	if !ok {
		if enabled {
			return ErrSchedulerCacheUnavailable
		}
		return nil
	}
	if !enabled {
		// Old snapshots were intentionally not maintained while v2 was active.
		// Invalidate them before publishing the legacy mode switch.
		if err := cache.InvalidateLegacySnapshots(ctx); err != nil {
			return err
		}
		state := appsettings.SchedulerEngineState{
			Engine:         appsettings.SchedulerEngineLegacy,
			Status:         appsettings.SchedulerEngineStatusDisabled,
			CandidateLimit: candidateLimit,
			ScanLimit:      scanLimit,
		}
		if err := cache.SetSchedulerEngineState(ctx, state); err != nil {
			return err
		}
		s.setLocalEngineState(state)
		return nil
	}

	state := appsettings.SchedulerEngineState{
		Engine:         appsettings.SchedulerEngineV2,
		Status:         appsettings.SchedulerEngineStatusBuilding,
		CandidateLimit: candidateLimit,
		ScanLimit:      scanLimit,
	}
	if err := cache.SetSchedulerEngineState(ctx, state); err != nil {
		return err
	}
	s.setLocalEngineState(state)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.activateSchedulerV2("admin_enable")
	}()
	return nil
}

func (s *SchedulerSnapshotService) ConfigureSchedulerEngineState(state appsettings.SchedulerEngineState) {
	if state.Engine != appsettings.SchedulerEngineV2 {
		candidateLimit, scanLimit := s.SchedulerV2Limits()
		state = appsettings.SchedulerEngineState{
			Engine:         appsettings.SchedulerEngineLegacy,
			Status:         appsettings.SchedulerEngineStatusDisabled,
			CandidateLimit: candidateLimit,
			ScanLimit:      scanLimit,
		}
	} else if state.Status == "" {
		state.Status = appsettings.SchedulerEngineStatusBuilding
	}
	s.setLocalEngineState(state)
}

func (s *SchedulerSnapshotService) ConfigureSchedulerV2Limits(ctx context.Context, candidateLimit, scanLimit int) error {
	if err := appsettings.ValidateSchedulerV2Limits(candidateLimit, scanLimit); err != nil {
		return err
	}
	if cache, ok := s.cache.(ports.SchedulerV2Cache); ok {
		if err := cache.SetSchedulerV2Limits(ctx, candidateLimit, scanLimit); err != nil {
			return err
		}
	}
	s.setLocalSchedulerV2Limits(candidateLimit, scanLimit)
	return nil
}

func (s *SchedulerSnapshotService) setLocalSchedulerV2Limits(candidateLimit, scanLimit int) {
	s.v2LimitsMu.Lock()
	s.v2CandidateLimit = candidateLimit
	s.v2ScanLimit = scanLimit
	s.v2LimitsMu.Unlock()
}

func (s *SchedulerSnapshotService) SchedulerV2Limits() (candidateLimit, scanLimit int) {
	s.v2LimitsMu.RLock()
	defer s.v2LimitsMu.RUnlock()
	return s.v2CandidateLimit, s.v2ScanLimit
}

func (s *SchedulerSnapshotService) setLocalEngineState(state appsettings.SchedulerEngineState) {
	if appsettings.ValidateSchedulerV2Limits(state.CandidateLimit, state.ScanLimit) != nil {
		state.CandidateLimit, state.ScanLimit = s.SchedulerV2Limits()
	}
	s.engineMu.Lock()
	s.engineState = state
	s.engineStateRefreshedAt = time.Now()
	s.engineMu.Unlock()
	s.setLocalSchedulerV2Limits(state.CandidateLimit, state.ScanLimit)
}

func (s *SchedulerSnapshotService) schedulerV2Enabled(ctx context.Context) bool {
	return s.SchedulerEngineState(ctx).V2Enabled()
}

func (s *SchedulerSnapshotService) listSchedulerV2Accounts(ctx context.Context, bucket domain.SchedulerBucket) ([]domain.Account, error) {
	cache, ok := s.cache.(ports.SchedulerV2Cache)
	if !ok {
		return nil, ErrSchedulerCacheUnavailable
	}
	limit, scanLimit := s.SchedulerV2Limits()
	accounts := make([]domain.Account, 0, limit)
	seen := make(map[int64]struct{}, limit)
	appendCandidates := func(candidates []*domain.Account) {
		if len(candidates) == 0 {
			return
		}
		eligible := make([]*domain.Account, 0, len(candidates))
		for _, account := range candidates {
			if account == nil {
				continue
			}
			if _, exists := seen[account.ID]; exists {
				continue
			}
			if !s.schedulerV2CandidateMatchesBucket(account, bucket) || !account.IsSchedulable() ||
				schedulerCandidateExcluded(ctx, account.ID) || !schedulerCandidateMatchesRequest(ctx, account) {
				continue
			}
			eligible = append(eligible, account)
		}
		matches := schedulerCandidateBatchMatches(ctx, eligible)
		for i, account := range eligible {
			if i < len(matches) && matches[i] {
				if len(accounts) >= limit {
					return
				}
				seen[account.ID] = struct{}{}
				accounts = append(accounts, *account)
			}
		}
	}
	priorityIDs := SchedulerCandidatePriorityIDs(ctx)
	if len(priorityIDs) > 0 {
		if _, hit, err := cache.GetCandidatePage(ctx, bucket, 0, appsettings.MinSchedulerCandidateFetchLimit); err != nil {
			return nil, ErrSchedulerCacheUnavailable
		} else if !hit {
			if err := s.ensureSchedulerV2Bucket(ctx, bucket); err != nil {
				return nil, err
			}
		}
	}
	if len(priorityIDs) > scanLimit {
		priorityIDs = priorityIDs[:scanLimit]
	}
	priorityAccounts := make([]*domain.Account, 0, len(priorityIDs))
	for _, accountID := range priorityIDs {
		account, err := cache.GetAccount(ctx, accountID)
		if err != nil {
			return nil, ErrSchedulerCacheUnavailable
		}
		priorityAccounts = append(priorityAccounts, account)
	}
	appendCandidates(priorityAccounts)
	rawScanned := len(priorityAccounts)
	var offset int64
	for len(accounts) < limit && rawScanned < scanLimit {
		pageLimit := limit
		if remaining := scanLimit - rawScanned; pageLimit > remaining {
			pageLimit = remaining
		}
		page, hit, err := cache.GetCandidatePage(ctx, bucket, offset, pageLimit)
		if err != nil {
			return nil, ErrSchedulerCacheUnavailable
		}
		if !hit {
			if err := s.ensureSchedulerV2Bucket(ctx, bucket); err != nil {
				return nil, err
			}
			page, hit, err = cache.GetCandidatePage(ctx, bucket, offset, limit)
			if err != nil {
				return nil, ErrSchedulerCacheUnavailable
			}
			if !hit {
				return nil, ErrSchedulerCacheNotReady
			}
		}
		rawScanned += len(page.Accounts)
		appendCandidates(page.Accounts)
		if page.Done || page.NextOffset <= offset {
			break
		}
		offset = page.NextOffset
	}
	return accounts, nil
}

func (s *SchedulerSnapshotService) schedulerV2CandidateMatchesBucket(account *domain.Account, bucket domain.SchedulerBucket) bool {
	if account == nil || !schedulerV2AccountBelongsToBucket(account, bucket) {
		return false
	}
	if s.cfg.UsesSharedSimpleModePool() {
		return true
	}
	if s.cfg.SimpleModeGroupIsolationEnabled() {
		if bucket.GroupID <= 0 {
			return account.MatchesSchedulingGroup(nil)
		}
		return account.MatchesSchedulingGroup(&bucket.GroupID)
	}
	if bucket.GroupID <= 0 {
		return len(account.GroupIDs) == 0
	}
	for _, groupID := range account.GroupIDs {
		if groupID == bucket.GroupID {
			return true
		}
	}
	return false
}

func (s *SchedulerSnapshotService) ensureSchedulerV2Bucket(ctx context.Context, bucket domain.SchedulerBucket) error {
	if err := s.rebuildBucket(ctx, bucket, "candidate_miss"); err != nil {
		return err
	}
	return s.waitSchedulerV2BucketReady(ctx, bucket)
}

func (s *SchedulerSnapshotService) waitSchedulerV2BucketReady(ctx context.Context, bucket domain.SchedulerBucket) error {
	cache, ok := s.cache.(ports.SchedulerV2Cache)
	if !ok {
		return ErrSchedulerCacheUnavailable
	}
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		_, hit, err := cache.GetCandidatePage(waitCtx, bucket, 0, appsettings.MinSchedulerCandidateFetchLimit)
		if err != nil {
			return ErrSchedulerCacheUnavailable
		}
		if hit {
			return nil
		}
		select {
		case <-waitCtx.Done():
			return ErrSchedulerCacheNotReady
		case <-ticker.C:
		}
	}
}

func (s *SchedulerSnapshotService) GetAccount(ctx context.Context, accountID int64) (*domain.Account, error) {
	if accountID <= 0 {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if domain.ImageIndependentSchedulingFromContext(ctx) && s.accountRepo != nil {
		readCtx, cancel := s.withFallbackTimeout(ctx)
		defer cancel()
		return s.accountRepo.GetByID(readCtx, accountID)
	}
	if s.cache != nil {
		account, err := s.cache.GetAccount(ctx, accountID)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if err != nil {
			logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] account cache read failed: id=%d err=%v", accountID, err)
		} else if account != nil {
			return account, nil
		}
	}

	if err := s.guardFallback(ctx); err != nil {
		return nil, err
	}
	fallbackCtx, cancel := s.withFallbackTimeout(ctx)
	defer cancel()
	return s.accountRepo.GetByID(fallbackCtx, accountID)
}

// GetGroupByID 获取分组信息（供调度器使用）
func (s *SchedulerSnapshotService) GetGroupByID(ctx context.Context, groupID int64) (*domain.Group, error) {
	if s.groupRepo == nil {
		return nil, nil
	}
	return s.groupRepo.GetByID(ctx, groupID)
}

// GetGroupByIDLite avoids the account-count aggregation for request-time policy reads.
func (s *SchedulerSnapshotService) GetGroupByIDLite(ctx context.Context, groupID int64) (*domain.Group, error) {
	if s.groupRepo == nil {
		return nil, nil
	}
	return s.groupRepo.GetByIDLite(ctx, groupID)
}

// UpdateAccountInCache 立即更新 Redis 中单个账号的数据（用于模型限流后立即生效）
func (s *SchedulerSnapshotService) UpdateAccountInCache(ctx context.Context, account *domain.Account) error {
	if s.cache == nil || account == nil {
		return nil
	}
	return s.cache.SetAccount(ctx, account)
}

func (s *SchedulerSnapshotService) runInitialRebuild() {
	if s.cache == nil {
		return
	}
	if s.schedulerV2Enabled(context.Background()) {
		s.activateSchedulerV2("startup")
		return
	}
	_ = s.coalesceFullRebuild(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := s.rebuildFullSnapshot(ctx, "startup"); err != nil {
			logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] rebuild startup failed: %v", err)
			return err
		}
		return nil
	})
}

func (s *SchedulerSnapshotService) runOutboxWorker(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	s.pollOutbox()
	for {
		select {
		case <-ticker.C:
			s.pollOutbox()
		case <-s.stopCh:
			return
		}
	}
}

func (s *SchedulerSnapshotService) runFullRebuildWorker(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if s.schedulerV2Enabled(context.Background()) && !s.schedulerV2FullRebuildDue(interval) {
				continue
			}
			if err := s.triggerFullRebuild("interval"); err != nil {
				logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] full rebuild failed: %v", err)
			}
		case <-s.stopCh:
			return
		}
	}
}

func (s *SchedulerSnapshotService) pollOutbox() {
	if s.outboxRepo == nil || s.cache == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	watermark, err := s.cache.GetOutboxWatermark(ctx)
	if err != nil {
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox watermark read failed: %v", err)
		return
	}

	events, err := s.outboxRepo.ListAfterAndReleaseDedup(ctx, watermark, 200)
	if err != nil {
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox poll failed: %v", err)
		return
	}
	if len(events) == 0 {
		// The outbox query itself proves there is no event after the watermark.
		// Clear degraded/retry state without adding two more repository queries to
		// the healthy one-second poll path.
		s.clearOutboxDegradedEpisode()
		return
	}

	seen := make(map[batchSeenKey]struct{})
	for _, event := range events {
		eventCtx, cancel := context.WithTimeout(context.Background(), outboxEventTimeout)
		err := s.handleOutboxEvent(eventCtx, event, seen)
		cancel()
		if err != nil {
			logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox handle failed: id=%d type=%s err=%v", event.ID, event.EventType, err)
			return
		}
	}

	lastID := events[len(events)-1].ID
	var wmErr error
	for i := range 3 {
		wmCtx, wmCancel := context.WithTimeout(context.Background(), 5*time.Second)
		wmErr = s.cache.SetOutboxWatermark(wmCtx, lastID)
		wmCancel()
		if wmErr == nil {
			break
		}
		if i < 2 {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if wmErr != nil {
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox watermark write failed: %v", wmErr)
		return
	}
	s.cleanupConsumedOutbox(lastID)

	// 只有 watermark 成功推进后，当前批次才算已消费。延迟必须按下一条待消费事件计算，
	// 否则本批次处理越慢，越容易误触发一次更慢的全量重建，形成正反馈。
	lagCtx, lagCancel := context.WithTimeout(context.Background(), 5*time.Second)
	s.checkOutboxLag(lagCtx, lastID)
	lagCancel()
}

func (s *SchedulerSnapshotService) cleanupConsumedOutbox(watermark int64) {
	if s == nil || s.outboxRepo == nil || watermark <= 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	lease, acquired, err := s.outboxRepo.TryAcquireCleanupLock(ctx)
	if err != nil {
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox cleanup lock failed: %v", err)
		return
	}
	if !acquired {
		return
	}
	defer lease.Release()

	for {
		deleted, err := s.outboxRepo.DeleteConsumedUpTo(ctx, watermark, schedulerOutboxCleanupBatch)
		if err != nil {
			logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox cleanup failed: watermark=%d err=%v", watermark, err)
			return
		}
		if deleted == 0 || deleted < schedulerOutboxCleanupBatch {
			return
		}
	}
}

func (s *SchedulerSnapshotService) handleOutboxEvent(ctx context.Context, event domain.SchedulerOutboxEvent, seen map[batchSeenKey]struct{}) error {
	switch event.EventType {
	case domain.SchedulerOutboxEventAccountLastUsed:
		return s.handleLastUsedEvent(ctx, event.Payload)
	case domain.SchedulerOutboxEventAccountBulkChanged:
		return s.handleBulkAccountEvent(ctx, event.Payload, seen)
	case domain.SchedulerOutboxEventAccountGroupsChanged, domain.SchedulerOutboxEventAccountChanged:
		return s.handleAccountEvent(ctx, event, seen)
	case domain.SchedulerOutboxEventGroupChanged:
		return s.handleGroupEvent(ctx, event.GroupID, seen)
	case domain.SchedulerOutboxEventFullRebuild:
		return s.triggerFullRebuild("outbox")
	default:
		return nil
	}
}

func (s *SchedulerSnapshotService) handleLastUsedEvent(ctx context.Context, payload map[string]any) error {
	if s.cache == nil || payload == nil {
		return nil
	}
	raw, ok := payload["last_used"].(map[string]any)
	if !ok || len(raw) == 0 {
		return nil
	}
	updates := make(map[int64]time.Time, len(raw))
	for key, value := range raw {
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		sec, ok := toInt64(value)
		if !ok || sec <= 0 {
			continue
		}
		updates[id] = time.Unix(sec, 0)
	}
	if len(updates) == 0 {
		return nil
	}
	if s.schedulerV2Enabled(ctx) {
		cache, ok := s.cache.(ports.SchedulerV2Cache)
		if !ok {
			return ErrSchedulerCacheUnavailable
		}
		return cache.UpdateCandidateLastUsed(ctx, updates)
	}
	return s.cache.UpdateLastUsed(ctx, updates)
}

func (s *SchedulerSnapshotService) handleBulkAccountEvent(ctx context.Context, payload map[string]any, seen map[batchSeenKey]struct{}) error {
	if payload == nil {
		return nil
	}
	if s.accountRepo == nil {
		return nil
	}

	rawIDs := parseInt64Slice(payload["account_ids"])
	if len(rawIDs) == 0 {
		return nil
	}

	ids := make([]int64, 0, len(rawIDs))
	seenIDs := make(map[int64]struct{}, len(rawIDs))
	for _, id := range rawIDs {
		if id <= 0 {
			continue
		}
		if _, exists := seenIDs[id]; exists {
			continue
		}
		seenIDs[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}

	preloadGroupIDs := parseInt64Slice(payload["group_ids"])
	accounts, err := s.accountRepo.GetByIDs(ctx, ids)
	if err != nil {
		return err
	}
	if s.schedulerV2Enabled(ctx) {
		cache, ok := s.cache.(ports.SchedulerV2Cache)
		if !ok {
			return ErrSchedulerCacheUnavailable
		}
		found := make(map[int64]struct{}, len(accounts))
		for _, account := range accounts {
			if account == nil || account.ID <= 0 {
				continue
			}
			found[account.ID] = struct{}{}
			if err := s.reconcileSchedulerV2Account(ctx, account); err != nil {
				return err
			}
		}
		for _, id := range ids {
			if _, exists := found[id]; exists {
				continue
			}
			if err := cache.DeleteCandidateAccount(ctx, id); err != nil {
				return err
			}
		}
		return nil
	}

	found := make(map[int64]struct{}, len(accounts))
	rebuildGroupSet := make(map[int64]struct{}, len(preloadGroupIDs))
	for _, gid := range preloadGroupIDs {
		if gid > 0 {
			rebuildGroupSet[gid] = struct{}{}
		}
	}

	for _, account := range accounts {
		if account == nil || account.ID <= 0 {
			continue
		}
		found[account.ID] = struct{}{}
		if s.cache != nil {
			if err := s.cache.SetAccount(ctx, account); err != nil {
				return err
			}
		}
		for _, gid := range account.GroupIDs {
			if gid > 0 {
				rebuildGroupSet[gid] = struct{}{}
			}
		}
	}

	allAccountsFound := true
	for _, id := range ids {
		if _, ok := found[id]; ok {
			continue
		}
		allAccountsFound = false
		if s.cache != nil {
			if err := s.cache.DeleteAccount(ctx, id); err != nil {
				return err
			}
		}
	}

	rebuildGroupIDs := make([]int64, 0, len(rebuildGroupSet))
	for gid := range rebuildGroupSet {
		rebuildGroupIDs = append(rebuildGroupIDs, gid)
	}

	// 缺失账户无法确定原平台，保留全平台重建以避免遗留旧快照。
	if !allAccountsFound {
		return s.rebuildByGroupIDs(ctx, rebuildGroupIDs, "account_bulk_change", seen)
	}

	platformGroupSets := make(map[string]map[int64]struct{}, len(accounts))
	addPlatformGroups := func(platform string, groupIDs []int64) {
		groupSet := platformGroupSets[platform]
		if groupSet == nil {
			groupSet = make(map[int64]struct{}, len(groupIDs))
			platformGroupSets[platform] = groupSet
		}
		for _, groupID := range groupIDs {
			groupSet[groupID] = struct{}{}
		}
	}
	for _, account := range accounts {
		if account == nil || account.ID <= 0 {
			continue
		}
		accountGroupIDs := s.normalizeGroupIDs(account.GroupIDs)
		switch account.Platform {
		case domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformOpenAI, domain.PlatformGrok,
			domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformTypeSafe, domain.PlatformOllamaCloud,
			domain.PlatformMultimodal:
			addPlatformGroups(account.Platform, accountGroupIDs)
		case domain.PlatformAntigravity:
			// 批量更新可能刚关闭 mixed_scheduling，仍需清理两个兼容平台的旧快照。
			addPlatformGroups(domain.PlatformAntigravity, accountGroupIDs)
			addPlatformGroups(domain.PlatformAnthropic, accountGroupIDs)
			addPlatformGroups(domain.PlatformGemini, accountGroupIDs)
		default:
			return s.rebuildByGroupIDs(ctx, rebuildGroupIDs, "account_bulk_change", seen)
		}
	}

	// payload 携带更新前的组；只扩散到本事件实际涉及的平台，避免平台间交叉重建。
	if len(preloadGroupIDs) > 0 {
		preloadGroupIDs = s.normalizeGroupIDs(preloadGroupIDs)
		for platform := range platformGroupSets {
			addPlatformGroups(platform, preloadGroupIDs)
		}
	}

	bucketCapacity := 0
	for _, groupSet := range platformGroupSets {
		bucketCapacity += len(groupSet) * 3
	}
	buckets := make([]domain.SchedulerBucket, 0, bucketCapacity)
	for _, platform := range schedulerSnapshotPlatforms() {
		groupSet, ok := platformGroupSets[platform]
		if !ok {
			continue
		}
		platformGroupIDs := make([]int64, 0, len(groupSet))
		for groupID := range groupSet {
			platformGroupIDs = append(platformGroupIDs, groupID)
		}
		sort.Slice(platformGroupIDs, func(i, j int) bool { return platformGroupIDs[i] < platformGroupIDs[j] })
		buckets = append(buckets, s.bucketsForPlatform(platform, platformGroupIDs, seen)...)
	}
	return s.rebuildBuckets(ctx, buckets, "account_bulk_change")
}

func (s *SchedulerSnapshotService) handleAccountEvent(ctx context.Context, event domain.SchedulerOutboxEvent, seen map[batchSeenKey]struct{}) error {
	accountID := event.AccountID
	if accountID == nil || *accountID <= 0 {
		return nil
	}
	if s.accountRepo == nil {
		return nil
	}

	var groupIDs []int64
	if event.Payload != nil {
		groupIDs = parseInt64Slice(event.Payload["group_ids"])
	}

	account, err := s.accountRepo.GetByID(ctx, *accountID)
	if err != nil {
		if errors.Is(err, domain.ErrAccountNotFound) {
			if s.schedulerV2Enabled(ctx) {
				cache, ok := s.cache.(ports.SchedulerV2Cache)
				if !ok {
					return ErrSchedulerCacheUnavailable
				}
				return cache.DeleteCandidateAccount(ctx, *accountID)
			}
			if s.cache != nil {
				if err := s.cache.DeleteAccount(ctx, *accountID); err != nil {
					return err
				}
			}
			return s.rebuildByGroupIDs(ctx, groupIDs, "account_miss", seen)
		}
		return err
	}
	if s.schedulerV2Enabled(ctx) {
		return s.reconcileSchedulerV2Account(ctx, account)
	}
	if s.cache != nil {
		if err := s.cache.SetAccount(ctx, account); err != nil {
			return err
		}
	}
	if len(groupIDs) == 0 {
		groupIDs = account.GroupIDs
	}
	// A membership change can move an account into or out of the ungrouped pool.
	rebuildUngrouped := event.EventType == domain.SchedulerOutboxEventAccountGroupsChanged && s.cfg.SimpleModeGroupIsolationEnabled()
	return s.rebuildByAccount(ctx, account, groupIDs, rebuildUngrouped, "account_change", seen)
}

func (s *SchedulerSnapshotService) reconcileSchedulerV2Account(ctx context.Context, account *domain.Account) error {
	cache, ok := s.cache.(ports.SchedulerV2Cache)
	if !ok {
		return ErrSchedulerCacheUnavailable
	}
	buckets := s.schedulerV2BucketsForAccount(account)
	return cache.ReplaceAccountCandidates(ctx, account, buckets)
}

func (s *SchedulerSnapshotService) schedulerV2BucketsForAccount(account *domain.Account) []domain.SchedulerBucket {
	if !schedulerV2PotentialAccount(account) {
		return nil
	}
	if s.cfg.UsesSharedSimpleModePool() || len(account.GroupIDs) == 0 {
		return schedulerV2BucketsForAccountGroup(account, 0, account.Platform)
	}
	buckets := make([]domain.SchedulerBucket, 0, len(account.GroupIDs)*3)
	for _, groupID := range account.GroupIDs {
		if groupID <= 0 {
			continue
		}
		platform := schedulerV2AccountGroupPlatform(account, groupID)
		if platform == "" {
			platform = account.Platform
		}
		buckets = append(buckets, schedulerV2BucketsForAccountGroup(account, groupID, platform)...)
	}
	return dedupeBuckets(buckets)
}

func schedulerV2BucketsForAccountGroup(account *domain.Account, groupID int64, groupPlatform string) []domain.SchedulerBucket {
	if account == nil {
		return nil
	}
	buckets := []domain.SchedulerBucket{
		{GroupID: groupID, Platform: account.Platform, Mode: appsettings.SchedulerModeForced},
	}
	if groupPlatform == account.Platform {
		buckets = append(buckets, domain.SchedulerBucket{GroupID: groupID, Platform: groupPlatform, Mode: appsettings.SchedulerModeSingle})
		if groupPlatform == domain.PlatformAnthropic || groupPlatform == domain.PlatformGemini {
			buckets = append(buckets, domain.SchedulerBucket{GroupID: groupID, Platform: groupPlatform, Mode: appsettings.SchedulerModeMixed})
		}
	}
	if account.Platform == domain.PlatformAntigravity && account.IsMixedSchedulingEnabled() &&
		(groupPlatform == domain.PlatformAnthropic || groupPlatform == domain.PlatformGemini) {
		buckets = append(buckets, domain.SchedulerBucket{GroupID: groupID, Platform: groupPlatform, Mode: appsettings.SchedulerModeMixed})
	}
	if groupID == 0 && account.Platform == domain.PlatformAntigravity && account.IsMixedSchedulingEnabled() {
		buckets = append(buckets,
			domain.SchedulerBucket{GroupID: 0, Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeMixed},
			domain.SchedulerBucket{GroupID: 0, Platform: domain.PlatformGemini, Mode: appsettings.SchedulerModeMixed},
		)
	}
	return dedupeBuckets(buckets)
}

func schedulerV2AccountGroupPlatform(account *domain.Account, groupID int64) string {
	if account == nil || groupID <= 0 {
		return ""
	}
	for _, membership := range account.AccountGroups {
		if membership.GroupID == groupID && membership.Group != nil {
			return membership.Group.Platform
		}
	}
	for _, group := range account.Groups {
		if group != nil && group.ID == groupID {
			return group.Platform
		}
	}
	return ""
}

func (s *SchedulerSnapshotService) handleGroupEvent(ctx context.Context, groupID *int64, seen map[batchSeenKey]struct{}) error {
	if groupID == nil || *groupID <= 0 || s.cfg.UsesSharedSimpleModePool() {
		return nil
	}
	if seen != nil {
		if _, ok := seen[batchSeenKey{groupID: *groupID, lifecycle: true}]; ok {
			return nil
		}
	}
	return s.reconcileGroupLifecycle(ctx, *groupID, seen)
}

func (s *SchedulerSnapshotService) reconcileGroupLifecycle(ctx context.Context, groupID int64, seen map[batchSeenKey]struct{}) error {
	plan, err := s.prepareGroupLifecycle(ctx, groupID, nil)
	if err != nil {
		return err
	}
	if plan.active {
		queries := newSchedulerAccountQueryCache(plan.tasks)
		for _, task := range plan.tasks {
			if err := s.rebuildBucketWithTokenPolicyAndQueryCache(ctx, task, "group_change", true, queries); err != nil {
				return err
			}
		}
	}
	markGroupLifecycleSeen(seen, groupID)
	return nil
}

// 生命周期决策必须在所有者安全的租约内读取 fresh 且完整的分组权威状态。
// active 仅 Reopen canonical bucket；missing/inactive 同时 Retire canonical 与已登记历史 bucket；
// group event 路径只有在权威决策和后续重建全部成功后才会标记 seen。
func (s *SchedulerSnapshotService) prepareGroupLifecycle(ctx context.Context, groupID int64, knownHistorical []domain.SchedulerBucket) (plan schedulerGroupLifecyclePlan, retErr error) {
	if groupID <= 0 || s.cfg.UsesSharedSimpleModePool() {
		return schedulerGroupLifecyclePlan{}, nil
	}
	if s.cache == nil || s.groupRepo == nil {
		return schedulerGroupLifecyclePlan{}, ErrSchedulerCacheNotReady
	}

	lifecycleCtx, cancel := context.WithTimeout(ctx, schedulerGroupLifecycleTimeout)
	defer cancel()
	lease, acquired, err := s.cache.TryAcquireGroupLifecycleLease(lifecycleCtx, groupID, schedulerGroupLifecycleLeaseTTL)
	if err != nil {
		return schedulerGroupLifecyclePlan{}, err
	}
	if !acquired {
		return schedulerGroupLifecyclePlan{}, fmt.Errorf("%w: group=%d", ErrSchedulerGroupLifecycleLeaseBusy, groupID)
	}
	leaseHeld := true
	defer func() {
		if leaseHeld {
			retErr = errors.Join(retErr, s.releaseGroupLifecycleLease(lease))
		}
	}()

	group, err := s.groupRepo.GetByIDLite(lifecycleCtx, groupID)
	missing := errors.Is(err, domain.ErrGroupNotFound)
	if err != nil && !missing {
		return schedulerGroupLifecyclePlan{}, err
	}
	if err == nil && (group == nil || group.ID != groupID || !group.Hydrated) {
		return schedulerGroupLifecyclePlan{}, fmt.Errorf("untrusted scheduler group lifecycle state: group=%d", groupID)
	}

	plan = schedulerGroupLifecyclePlan{active: !missing && group.IsActive()}
	if plan.active {
		buckets := schedulerBucketsForGroup(groupID)
		plan.tasks = make([]schedulerBucketWriteTask, 0, len(buckets))
		for _, bucket := range buckets {
			token, err := s.cache.ReopenBucket(lifecycleCtx, bucket)
			if err != nil {
				return schedulerGroupLifecyclePlan{}, err
			}
			plan.tasks = append(plan.tasks, schedulerBucketWriteTask{bucket: bucket, token: token})
		}
	} else {
		registered := knownHistorical
		if registered == nil {
			registered, err = s.cache.ListBuckets(lifecycleCtx)
			if err != nil {
				return schedulerGroupLifecyclePlan{}, err
			}
		}
		buckets := schedulerBucketsForGroup(groupID)
		for _, bucket := range registered {
			if bucket.GroupID == groupID {
				buckets = append(buckets, bucket)
			}
		}
		for _, bucket := range dedupeBuckets(buckets) {
			if err := s.cache.RetireBucket(lifecycleCtx, bucket); err != nil {
				return schedulerGroupLifecyclePlan{}, err
			}
		}
	}

	releaseErr := s.releaseGroupLifecycleLease(lease)
	leaseHeld = false
	if releaseErr != nil {
		return schedulerGroupLifecyclePlan{}, releaseErr
	}
	return plan, nil
}

func (s *SchedulerSnapshotService) releaseGroupLifecycleLease(lease domain.SchedulerGroupLifecycleLease) error {
	// 请求取消后仍需尝试释放自己的租约，因此使用独立且有界的后台上下文。
	releaseCtx, cancel := context.WithTimeout(context.Background(), schedulerGroupLifecycleReleaseTimeout)
	defer cancel()
	return s.cache.ReleaseGroupLifecycleLease(releaseCtx, lease)
}

func markGroupLifecycleSeen(seen map[batchSeenKey]struct{}, groupID int64) {
	if seen == nil {
		return
	}
	seen[batchSeenKey{groupID: groupID, lifecycle: true}] = struct{}{}
	for _, platform := range schedulerSnapshotPlatforms() {
		seen[batchSeenKey{groupID: groupID, platform: platform}] = struct{}{}
	}
}

func (s *SchedulerSnapshotService) rebuildByAccount(ctx context.Context, account *domain.Account, groupIDs []int64, rebuildUngrouped bool, reason string, seen map[batchSeenKey]struct{}) error {
	if account == nil {
		return nil
	}
	groupIDs = s.normalizeGroupIDs(groupIDs)
	if rebuildUngrouped && groupIDs[0] > 0 {
		groupIDs = append(groupIDs, 0)
	}

	buckets := s.bucketsForPlatform(account.Platform, groupIDs, seen)
	if account.Platform == domain.PlatformAntigravity && account.IsMixedSchedulingEnabled() {
		buckets = append(buckets, s.bucketsForPlatform(domain.PlatformAnthropic, groupIDs, seen)...)
		buckets = append(buckets, s.bucketsForPlatform(domain.PlatformGemini, groupIDs, seen)...)
	}
	return s.rebuildBuckets(ctx, buckets, reason)
}

func schedulerSnapshotPlatforms() [15]string {
	return [15]string{
		domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformOpenAI, domain.PlatformAntigravity, domain.PlatformGrok,
		domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformTypeSafe, domain.PlatformOllamaCloud,
		domain.PlatformMultimodal,
	}
}

// 生命周期辅助函数有意排除 group0；full rebuild 构造 group0 canonical 集时必须显式调用 canonical helper。
func schedulerBucketsForGroup(groupID int64) []domain.SchedulerBucket {
	if groupID <= 0 {
		return nil
	}
	return SchedulerCanonicalBuckets(groupID)
}

func schedulerCanonicalBucketCount() int {
	count := 0
	for _, platform := range schedulerSnapshotPlatforms() {
		count += 2
		if platform == domain.PlatformAnthropic || platform == domain.PlatformGemini {
			count++
		}
	}
	return count
}

func SchedulerCanonicalBuckets(groupID int64) []domain.SchedulerBucket {
	buckets := make([]domain.SchedulerBucket, 0, schedulerCanonicalBucketCount())
	for _, platform := range schedulerSnapshotPlatforms() {
		buckets = append(buckets,
			domain.SchedulerBucket{GroupID: groupID, Platform: platform, Mode: appsettings.SchedulerModeSingle},
			domain.SchedulerBucket{GroupID: groupID, Platform: platform, Mode: appsettings.SchedulerModeForced},
		)
		if platform == domain.PlatformAnthropic || platform == domain.PlatformGemini {
			buckets = append(buckets, domain.SchedulerBucket{GroupID: groupID, Platform: platform, Mode: appsettings.SchedulerModeMixed})
		}
	}
	return buckets
}

func (s *SchedulerSnapshotService) rebuildByGroupIDs(ctx context.Context, groupIDs []int64, reason string, seen map[batchSeenKey]struct{}) error {
	groupIDs = s.normalizeGroupIDs(groupIDs)
	if len(groupIDs) == 0 {
		return nil
	}
	buckets := make([]domain.SchedulerBucket, 0, len(groupIDs)*schedulerCanonicalBucketCount())
	for _, platform := range schedulerSnapshotPlatforms() {
		buckets = append(buckets, s.bucketsForPlatform(platform, groupIDs, seen)...)
	}
	return s.rebuildBuckets(ctx, buckets, reason)
}

func (s *SchedulerSnapshotService) bucketsForPlatform(platform string, groupIDs []int64, seen map[batchSeenKey]struct{}) []domain.SchedulerBucket {
	if platform == "" {
		return nil
	}
	buckets := make([]domain.SchedulerBucket, 0, len(groupIDs)*3)
	for _, gid := range groupIDs {
		// Within a single poll batch, skip (groupID, platform) pairs that were
		// already rebuilt. The first rebuild loads fresh DB data for all accounts
		// in the group, so subsequent rebuilds for the same group+platform within
		// the same batch are redundant.
		if seen != nil {
			key := batchSeenKey{groupID: gid, platform: platform}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
		}
		buckets = append(buckets, domain.SchedulerBucket{GroupID: gid, Platform: platform, Mode: appsettings.SchedulerModeSingle})
		buckets = append(buckets, domain.SchedulerBucket{GroupID: gid, Platform: platform, Mode: appsettings.SchedulerModeForced})
		if platform == domain.PlatformAnthropic || platform == domain.PlatformGemini {
			buckets = append(buckets, domain.SchedulerBucket{GroupID: gid, Platform: platform, Mode: appsettings.SchedulerModeMixed})
		}
	}
	return buckets
}

func (s *SchedulerSnapshotService) rebuildBuckets(ctx context.Context, buckets []domain.SchedulerBucket, reason string) error {
	tasks, firstErr := s.prepareBucketWriteTasks(ctx, buckets)
	queries := newSchedulerAccountQueryCache(tasks)
	if err := s.rebuildPreparedBucketTasks(ctx, tasks, reason, false, queries); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

func (s *SchedulerSnapshotService) prepareBucketWriteTasks(ctx context.Context, buckets []domain.SchedulerBucket) ([]schedulerBucketWriteTask, error) {
	if s.cache == nil {
		return nil, ErrSchedulerCacheNotReady
	}
	tasks := make([]schedulerBucketWriteTask, 0, len(buckets))
	var firstErr error
	for _, bucket := range buckets {
		token, err := s.cache.CaptureBucketWriteToken(ctx, bucket)
		if err != nil {
			if errors.Is(err, ErrSchedulerBucketRetired) || errors.Is(err, ErrSchedulerBucketWriteFenced) {
				continue
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		tasks = append(tasks, schedulerBucketWriteTask{bucket: bucket, token: token})
	}
	return tasks, firstErr
}

func (s *SchedulerSnapshotService) rebuildPreparedBucketTasks(
	ctx context.Context,
	tasks []schedulerBucketWriteTask,
	reason string,
	strict bool,
	queries *schedulerAccountQueryCache,
) error {
	var firstErr error
	for _, task := range tasks {
		if err := s.rebuildBucketWithTokenPolicyAndQueryCache(ctx, task, reason, strict, queries); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *SchedulerSnapshotService) rebuildBucketWithTokenPolicyAndQueryCache(
	ctx context.Context,
	task schedulerBucketWriteTask,
	reason string,
	strict bool,
	queries *schedulerAccountQueryCache,
) error {
	if queries != nil {
		defer queries.release(task.bucket)
	}
	if s.schedulerV2Enabled(ctx) {
		return s.rebuildSchedulerV2BucketWithToken(ctx, task, reason, strict, queries)
	}
	if s.cache == nil {
		return ErrSchedulerCacheNotReady
	}
	bucket := task.bucket
	ok, err := s.cache.TryLockBucket(ctx, bucket, 30*time.Second)
	if err != nil {
		return err
	}
	if !ok {
		if strict {
			return fmt.Errorf("%w: bucket=%s", ErrSchedulerBucketRebuildBusy, bucket.String())
		}
		return nil
	}
	defer func() {
		_ = s.cache.UnlockBucket(ctx, bucket)
	}()

	rebuildCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	accounts, err := s.loadAccountsForRebuild(rebuildCtx, bucket, queries)
	if err != nil {
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] rebuild failed: bucket=%s reason=%s err=%v", bucket.String(), reason, err)
		return err
	}
	if err := s.setRebuildSnapshot(rebuildCtx, task, accounts, queries); err != nil {
		if errors.Is(err, ErrSchedulerBucketRetired) || errors.Is(err, ErrSchedulerBucketWriteFenced) {
			slog.Debug("[Scheduler] rebuild fenced", "bucket", bucket.String(), "reason", reason)
			if strict {
				return err
			}
			return nil
		}
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] rebuild cache failed: bucket=%s reason=%s err=%v", bucket.String(), reason, err)
		return err
	}
	slog.Debug("[Scheduler] rebuild ok", "bucket", bucket.String(), "reason", reason, "size", len(accounts))
	return nil
}

func (s *SchedulerSnapshotService) rebuildBucket(ctx context.Context, bucket domain.SchedulerBucket, reason string) error {
	if s.cache == nil {
		return ErrSchedulerCacheNotReady
	}
	token, err := s.cache.CaptureBucketWriteToken(ctx, bucket)
	if err != nil {
		return err
	}
	return s.rebuildBucketWithTokenPolicyAndQueryCache(ctx, schedulerBucketWriteTask{
		bucket: bucket,
		token:  token,
	}, reason, false, nil)
}

func (s *SchedulerSnapshotService) setRebuildSnapshot(
	ctx context.Context,
	task schedulerBucketWriteTask,
	accounts []domain.Account,
	queries *schedulerAccountQueryCache,
) error {
	writer, ok := s.cache.(schedulerSnapshotAccountIDWriter)
	key, reusable := schedulerAccountQueryKeyForBucket(task.bucket)
	if !ok || queries == nil || !reusable {
		return s.cache.SetSnapshot(ctx, task.bucket, task.token, accounts)
	}

	if accountIDs, exists := queries.snapshotAccountIDs[key]; exists {
		return writer.SetSnapshotByAccountIDs(ctx, task.bucket, task.token, accountIDs)
	}
	if queries.remaining[key] <= 1 {
		return s.cache.SetSnapshot(ctx, task.bucket, task.token, accounts)
	}

	accountIDs, err := writer.SetSnapshotAndReturnAccountIDs(ctx, task.bucket, task.token, accounts)
	if err != nil {
		return err
	}
	if queries.remaining[key] > 1 {
		// 必须保存实际成功编码并写入的有序 ID，不能从原账号切片重新推导；
		// 否则不可编码账号会只出现在后续桶中，破坏两个快照的成员一致性。
		// 返回切片由当前批次独占，直接接管可避免 10k 账号场景再次复制。
		queries.snapshotAccountIDs[key] = accountIDs
	}
	return nil
}

func (s *SchedulerSnapshotService) rebuildSchedulerV2BucketWithToken(
	ctx context.Context,
	task schedulerBucketWriteTask,
	reason string,
	strict bool,
	queries *schedulerAccountQueryCache,
) error {
	cache, ok := s.cache.(ports.SchedulerV2Cache)
	if !ok {
		return ErrSchedulerCacheUnavailable
	}
	bucket := task.bucket
	locked, err := s.cache.TryLockBucket(ctx, bucket, 3*time.Minute)
	if err != nil {
		return err
	}
	if !locked {
		if strict {
			return fmt.Errorf("%w: bucket=%s", ErrSchedulerBucketRebuildBusy, bucket.String())
		}
		return nil
	}
	defer func() { _ = s.cache.UnlockBucket(context.Background(), bucket) }()

	rebuildCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	accounts, err := s.loadSchedulerV2CandidatesFromDB(rebuildCtx, bucket, queries)
	if err != nil {
		logger.LegacyPrintf("service.scheduler_snapshot", "[SchedulerV2] rebuild failed: bucket=%s reason=%s err=%v", bucket.String(), reason, err)
		return err
	}
	if err := cache.SetCandidateIndex(rebuildCtx, bucket, task.token, accounts); err != nil {
		if errors.Is(err, ErrSchedulerBucketRetired) || errors.Is(err, ErrSchedulerBucketWriteFenced) {
			slog.Debug("scheduler_v2_rebuild_fenced", "bucket", bucket.String(), "reason", reason)
			if strict {
				return err
			}
			return nil
		}
		logger.LegacyPrintf("service.scheduler_snapshot", "[SchedulerV2] cache write failed: bucket=%s reason=%s err=%v", bucket.String(), reason, err)
		return err
	}
	slog.Debug("scheduler_v2_rebuild_ok", "bucket", bucket.String(), "reason", reason, "size", len(accounts))
	return nil
}

func (s *SchedulerSnapshotService) activateSchedulerV2(reason string) {
	s.activationMu.Lock()
	defer s.activationMu.Unlock()
	cache, ok := s.cache.(ports.SchedulerV2Cache)
	if !ok {
		s.failSchedulerV2Activation(context.Background(), ErrSchedulerCacheUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	locked, err := s.cache.TryLockBucket(ctx, schedulerV2ActivationBucket, 16*time.Minute)
	if err != nil {
		s.failSchedulerV2Activation(context.Background(), err)
		return
	}
	if !locked {
		return
	}
	defer func() { _ = s.cache.UnlockBucket(context.Background(), schedulerV2ActivationBucket) }()

	initialState := s.SchedulerEngineState(ctx)
	if !initialState.V2Enabled() {
		return
	}
	building := appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusBuilding}
	if initialState.Status == appsettings.SchedulerEngineStatusActive {
		changed, err := cache.CompareAndSetSchedulerEngineState(ctx, appsettings.SchedulerEngineV2, appsettings.SchedulerEngineStatusActive, building)
		if err != nil {
			s.failSchedulerV2Activation(context.Background(), err)
			return
		}
		if !changed {
			s.refreshLocalSchedulerEngineState(ctx)
			return
		}
	} else if initialState.Status != appsettings.SchedulerEngineStatusBuilding {
		return
	}
	s.setLocalEngineState(building)

	err = s.coalesceFullRebuild(func() error {
		return s.rebuildFullSnapshot(ctx, "scheduler_v2_"+reason)
	})
	if err != nil {
		s.failSchedulerV2Activation(context.Background(), err)
		return
	}
	active := appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
	changed, err := cache.CompareAndSetSchedulerEngineState(ctx, appsettings.SchedulerEngineV2, appsettings.SchedulerEngineStatusBuilding, active)
	if err != nil {
		s.failSchedulerV2Activation(context.Background(), err)
		return
	}
	if !changed {
		s.refreshLocalSchedulerEngineState(ctx)
		return
	}
	s.setLocalEngineState(active)
	s.markSchedulerV2FullRebuild()
	slog.Info("scheduler_v2_activated", "reason", reason)
}

func (s *SchedulerSnapshotService) schedulerV2FullRebuildDue(configured time.Duration) bool {
	interval := configured
	if interval < schedulerV2FullRebuildFloor {
		interval = schedulerV2FullRebuildFloor
	}
	s.v2RebuildMu.Lock()
	defer s.v2RebuildMu.Unlock()
	return s.v2LastRebuild.IsZero() || time.Since(s.v2LastRebuild) >= interval
}

func (s *SchedulerSnapshotService) markSchedulerV2FullRebuild() {
	s.v2RebuildMu.Lock()
	s.v2LastRebuild = time.Now()
	s.v2RebuildMu.Unlock()
}

func (s *SchedulerSnapshotService) failSchedulerV2Activation(ctx context.Context, activationErr error) {
	if activationErr == nil {
		activationErr = ErrSchedulerCacheNotReady
	}
	state := appsettings.SchedulerEngineState{
		Engine:    appsettings.SchedulerEngineV2,
		Status:    appsettings.SchedulerEngineStatusFailed,
		LastError: activationErr.Error(),
	}
	if cache, ok := s.cache.(ports.SchedulerV2Cache); ok {
		changed, err := cache.CompareAndSetSchedulerEngineState(ctx, appsettings.SchedulerEngineV2, appsettings.SchedulerEngineStatusBuilding, state)
		if err != nil {
			s.setLocalEngineState(state)
			slog.Warn("scheduler_v2_activation_failed", "error", activationErr, "state_publish_error", err)
			return
		}
		if !changed {
			s.refreshLocalSchedulerEngineState(ctx)
			return
		}
	}
	s.setLocalEngineState(state)
	slog.Warn("scheduler_v2_activation_failed", "error", activationErr)
}

func (s *SchedulerSnapshotService) refreshLocalSchedulerEngineState(ctx context.Context) {
	cache, ok := s.cache.(ports.SchedulerV2Cache)
	if !ok {
		return
	}
	state, err := cache.GetSchedulerEngineState(ctx)
	if err == nil && (state.Engine == appsettings.SchedulerEngineLegacy || state.Engine == appsettings.SchedulerEngineV2) {
		s.setLocalEngineState(state)
	}
}

func (s *SchedulerSnapshotService) triggerFullRebuild(reason string) error {
	if s.cache == nil {
		return ErrSchedulerCacheNotReady
	}
	return s.coalesceFullRebuild(func() error {
		timeout := 2 * time.Minute
		if s.schedulerV2Enabled(context.Background()) {
			timeout = 15 * time.Minute
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := s.rebuildFullSnapshot(ctx, reason); err != nil {
			return err
		}
		cache, ok := s.cache.(ports.SchedulerV2Cache)
		if !ok {
			return nil
		}
		current, err := cache.GetSchedulerEngineState(ctx)
		if err != nil {
			return err
		}
		if !current.V2Enabled() {
			s.setLocalEngineState(current)
			return nil
		}
		state := appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
		changed, err := cache.CompareAndSetSchedulerEngineState(ctx, current.Engine, current.Status, state)
		if err != nil {
			return err
		}
		if !changed {
			s.refreshLocalSchedulerEngineState(ctx)
			return nil
		}
		s.setLocalEngineState(state)
		s.markSchedulerV2FullRebuild()
		return nil
	})
}

func (s *SchedulerSnapshotService) loadSchedulerV2CandidatesFromDB(
	ctx context.Context,
	bucket domain.SchedulerBucket,
	queries *schedulerAccountQueryCache,
) ([]domain.Account, error) {
	if s.accountRepo == nil {
		return nil, ErrSchedulerCacheNotReady
	}
	var accounts []domain.Account
	cached := false
	if queries != nil {
		accounts, cached = queries.v2Accounts[bucket.GroupID]
	}
	if !cached {
		var err error
		switch {
		case bucket.GroupID > 0 && !s.cfg.UsesSharedSimpleModePool():
			accounts, err = s.accountRepo.ListByGroup(ctx, bucket.GroupID)
		case s.cfg.UsesSharedSimpleModePool():
			accounts, err = s.accountRepo.ListActive(ctx)
		default:
			accounts, err = s.accountRepo.ListAllWithFilters(ctx, "", "", domain.StatusActive, "", AccountListGroupUngrouped, "")
		}
		if err != nil {
			return nil, err
		}
		if queries != nil && queries.v2Remaining[bucket.GroupID] > 1 {
			queries.v2Accounts[bucket.GroupID] = accounts
		}
	}
	filtered := make([]domain.Account, 0, len(accounts))
	for _, account := range accounts {
		if !schedulerV2PotentialAccount(&account) || !schedulerV2AccountBelongsToBucket(&account, bucket) {
			continue
		}
		filtered = append(filtered, account)
	}
	return filtered, nil
}

func schedulerV2PotentialAccount(account *domain.Account) bool {
	return account != nil && account.ID > 0 && account.IsActive() && account.Schedulable
}

func schedulerV2AccountBelongsToBucket(account *domain.Account, bucket domain.SchedulerBucket) bool {
	if account == nil {
		return false
	}
	if bucket.Mode == appsettings.SchedulerModeMixed && (bucket.Platform == domain.PlatformAnthropic || bucket.Platform == domain.PlatformGemini) {
		return account.Platform == bucket.Platform ||
			(account.Platform == domain.PlatformAntigravity && account.IsMixedSchedulingEnabled())
	}
	return account.Platform == bucket.Platform
}

func (s *SchedulerSnapshotService) rebuildFullSnapshot(ctx context.Context, reason string) error {
	if s.cache == nil {
		return ErrSchedulerCacheNotReady
	}

	// 当前模式所需的全局读取必须先成功：桶注册表始终必需，按分组调度还需活跃分组 ID；
	// 失败时不执行 Capture/Retire/Reopen 或 DB 查询。
	// 按分组调度时，历史桶须在租约内重新确认分组状态后才可退休。
	registered, err := s.cache.ListBuckets(ctx)
	if err != nil {
		return err
	}
	registered = dedupeBuckets(registered)

	if s.cfg.UsesSharedSimpleModePool() {
		canonical := SchedulerCanonicalBuckets(0)
		captured, err := s.captureFullRebuildCanonicalTasks(ctx, canonical)
		if err != nil {
			return err
		}
		ordinary := appendBucketsExcept(nil, registered, canonical)
		return s.prepareAndRebuildFullSnapshot(ctx, captured, nil, ordinary, reason)
	}

	activeGroupIDs, err := s.listActiveSchedulerGroupIDs(ctx)
	if err != nil {
		return err
	}
	activeGroups := make(map[int64]struct{}, len(activeGroupIDs))
	for _, groupID := range activeGroupIDs {
		activeGroups[groupID] = struct{}{}
	}

	registeredByGroup := make(map[int64][]domain.SchedulerBucket)
	for _, bucket := range registered {
		registeredByGroup[bucket.GroupID] = append(registeredByGroup[bucket.GroupID], bucket)
	}

	groupZeroCanonical := SchedulerCanonicalBuckets(0)
	capturedTasks, err := s.captureFullRebuildCanonicalTasks(ctx, groupZeroCanonical)
	if err != nil {
		return err
	}
	ordinaryBuckets := appendBucketsExcept(nil, registeredByGroup[0], groupZeroCanonical)
	for groupID, buckets := range registeredByGroup {
		if groupID < 0 {
			ordinaryBuckets = append(ordinaryBuckets, buckets...)
		}
	}

	reopenedTasks := make([]schedulerBucketWriteTask, 0)
	for _, groupID := range activeGroupIDs {
		canonical := schedulerBucketsForGroup(groupID)
		canonicalTasks, captureErr := s.captureFullRebuildCanonicalTasks(ctx, canonical)
		if captureErr == nil {
			capturedTasks = append(capturedTasks, canonicalTasks...)
			ordinaryBuckets = appendBucketsExcept(ordinaryBuckets, registeredByGroup[groupID], canonical)
			continue
		}
		if !errors.Is(captureErr, ErrSchedulerBucketRetired) && !errors.Is(captureErr, ErrSchedulerBucketWriteFenced) {
			return captureErr
		}

		// A prior full_rebuild event can observe the active state committed for a
		// later group_changed event. Recover here under fresh authority so the
		// earlier event cannot block the outbox watermark before that event runs.
		knownHistorical := registeredByGroup[groupID]
		if knownHistorical == nil {
			knownHistorical = []domain.SchedulerBucket{}
		}
		plan, err := s.prepareGroupLifecycle(ctx, groupID, knownHistorical)
		if err != nil {
			return err
		}
		if plan.active {
			reopenedTasks = append(reopenedTasks, plan.tasks...)
			ordinaryBuckets = appendBucketsExcept(ordinaryBuckets, registeredByGroup[groupID], canonical)
		}
	}

	staleGroupIDs := make([]int64, 0)
	for groupID := range registeredByGroup {
		if groupID <= 0 {
			continue
		}
		if _, active := activeGroups[groupID]; !active {
			staleGroupIDs = append(staleGroupIDs, groupID)
		}
	}
	sort.Slice(staleGroupIDs, func(i, j int) bool { return staleGroupIDs[i] < staleGroupIDs[j] })

	for _, groupID := range staleGroupIDs {
		plan, err := s.prepareGroupLifecycle(ctx, groupID, registeredByGroup[groupID])
		if err != nil {
			return err
		}
		if plan.active {
			reopenedTasks = append(reopenedTasks, plan.tasks...)
			ordinaryBuckets = appendBucketsExcept(ordinaryBuckets, registeredByGroup[groupID], schedulerBucketsForGroup(groupID))
		}
	}

	return s.prepareAndRebuildFullSnapshot(ctx, capturedTasks, reopenedTasks, ordinaryBuckets, reason)
}

func (s *SchedulerSnapshotService) listActiveSchedulerGroupIDs(ctx context.Context) ([]int64, error) {
	if s.groupRepo == nil {
		return nil, ErrSchedulerCacheNotReady
	}

	// 轻量接口一旦实现，其错误直接失败；只有仓储不支持该接口时才回退完整 ListActive。
	var groupIDs []int64
	if lister, ok := s.groupRepo.(schedulerActiveGroupIDLister); ok {
		ids, err := lister.ListActiveIDs(ctx)
		if err != nil {
			return nil, err
		}
		groupIDs = ids
	} else {
		groups, err := s.groupRepo.ListActive(ctx)
		if err != nil {
			return nil, err
		}
		groupIDs = make([]int64, 0, len(groups))
		for _, group := range groups {
			groupIDs = append(groupIDs, group.ID)
		}
	}

	seen := make(map[int64]struct{}, len(groupIDs))
	normalized := make([]int64, 0, len(groupIDs))
	for _, groupID := range groupIDs {
		if groupID <= 0 {
			continue
		}
		if _, ok := seen[groupID]; ok {
			continue
		}
		seen[groupID] = struct{}{}
		normalized = append(normalized, groupID)
	}
	sort.Slice(normalized, func(i, j int) bool { return normalized[i] < normalized[j] })
	return normalized, nil
}

func (s *SchedulerSnapshotService) prepareAndRebuildFullSnapshot(
	ctx context.Context,
	captured []schedulerBucketWriteTask,
	reopened []schedulerBucketWriteTask,
	ordinaryBuckets []domain.SchedulerBucket,
	reason string,
) error {
	// 首个 DB 查询前必须完成全部普通 bucket 的 token 预备；任何预备错误都不会留下部分发布。
	// fresh Reopen task 保持严格锁与 fencing 语义，普通 captured task 继续沿用 lock busy/fence 跳过语义。
	preparedBuckets := make(map[domain.SchedulerBucket]struct{}, len(captured)+len(reopened))
	for _, task := range captured {
		preparedBuckets[task.bucket] = struct{}{}
	}
	for _, task := range reopened {
		preparedBuckets[task.bucket] = struct{}{}
	}

	ordinaryBuckets = dedupeBuckets(ordinaryBuckets)
	toCapture := make([]domain.SchedulerBucket, 0, len(ordinaryBuckets))
	for _, bucket := range ordinaryBuckets {
		if _, ok := preparedBuckets[bucket]; !ok {
			toCapture = append(toCapture, bucket)
		}
	}
	ordinary, firstErr := s.prepareBucketWriteTasks(ctx, toCapture)
	if firstErr != nil {
		return firstErr
	}
	captured = append(captured, ordinary...)
	queries := newSchedulerAccountQueryCache(reopened, captured)
	if err := s.rebuildPreparedBucketTasks(ctx, reopened, reason, true, queries); err != nil {
		firstErr = err
	}
	if err := s.rebuildPreparedBucketTasks(ctx, captured, reason, false, queries); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

func (s *SchedulerSnapshotService) captureFullRebuildCanonicalTasks(ctx context.Context, buckets []domain.SchedulerBucket) ([]schedulerBucketWriteTask, error) {
	if s.cache == nil {
		return nil, ErrSchedulerCacheNotReady
	}
	tasks := make([]schedulerBucketWriteTask, 0, len(buckets))
	for _, bucket := range buckets {
		token, err := s.cache.CaptureBucketWriteToken(ctx, bucket)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, schedulerBucketWriteTask{bucket: bucket, token: token})
	}
	return tasks, nil
}

func appendBucketsExcept(dst, buckets, excluded []domain.SchedulerBucket) []domain.SchedulerBucket {
	excludedKeys := make(map[domain.SchedulerBucket]struct{}, len(excluded))
	for _, bucket := range excluded {
		excludedKeys[bucket] = struct{}{}
	}
	for _, bucket := range buckets {
		if _, ok := excludedKeys[bucket]; !ok {
			dst = append(dst, bucket)
		}
	}
	return dst
}

func (s *SchedulerSnapshotService) coalesceFullRebuild(run func() error) error {
	s.fullRebuildStateMu.Lock()
	s.fullRebuildRequested++
	requestID := s.fullRebuildRequested
	s.fullRebuildStateMu.Unlock()

	s.fullRebuildRunMu.Lock()
	defer s.fullRebuildRunMu.Unlock()

	s.fullRebuildStateMu.Lock()
	if s.fullRebuildCompleted >= requestID {
		err := s.fullRebuildLastErr
		s.fullRebuildStateMu.Unlock()
		return err
	}
	// 当前轮重建可能早于新 outbox 事件对应事务的提交，不能让后到请求直接复用当前轮。
	// 每轮开始前记录可覆盖的请求代次，执行期间登记的请求统一合并到下一轮。
	coveredThrough := s.fullRebuildRequested
	s.fullRebuildStateMu.Unlock()

	err := run()

	s.fullRebuildStateMu.Lock()
	s.fullRebuildCompleted = coveredThrough
	s.fullRebuildLastErr = err
	s.fullRebuildStateMu.Unlock()
	return err
}

func (s *SchedulerSnapshotService) checkOutboxLag(ctx context.Context, watermark int64) {
	if s.cfg == nil || s.outboxRepo == nil {
		return
	}
	now := time.Now()
	oldestCreatedAt, ok, err := s.outboxRepo.FirstCreatedAtAfter(ctx, watermark)
	if err != nil {
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox pending event read failed: %v", err)
		return
	}
	var lag time.Duration
	if ok && !oldestCreatedAt.IsZero() {
		lag = now.Sub(oldestCreatedAt)
	}
	lagSeconds := int(lag.Seconds())
	lagWarning := ok && !oldestCreatedAt.IsZero() &&
		s.cfg.Gateway.Scheduling.OutboxLagWarnSeconds > 0 &&
		lagSeconds >= s.cfg.Gateway.Scheduling.OutboxLagWarnSeconds

	lagDegraded := ok && !oldestCreatedAt.IsZero() &&
		s.cfg.Gateway.Scheduling.OutboxLagRebuildSeconds > 0 &&
		lagSeconds >= s.cfg.Gateway.Scheduling.OutboxLagRebuildSeconds

	backlogThreshold := s.cfg.Gateway.Scheduling.OutboxBacklogRebuildRows
	backlogKnown := true
	var backlog int64
	if backlogThreshold > 0 {
		maxID, maxErr := s.outboxRepo.MaxID(ctx)
		if maxErr != nil {
			backlogKnown = false
			if s.shouldLogOutboxMaxIDError(now) {
				logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox max id read failed: %v", maxErr)
			}
		} else {
			backlog = maxID - watermark
		}
	}
	backlogDegraded := backlogKnown && backlogThreshold > 0 && backlog >= int64(backlogThreshold)

	// A successful rebuild latches the degraded episode until recovery. A failed
	// rebuild remains retryable, but only after an exponentially backed-off
	// cooldown so a one-second poll cannot create a rebuild storm.
	logLagWarning := s.shouldLogOutboxLagWarning(lagWarning)
	s.lagMu.Lock()
	fullyRecovered := !lagDegraded && backlogKnown && !backlogDegraded
	if fullyRecovered {
		s.lagFailures = 0
		s.outboxRebuildLatched = false
		s.outboxRebuildFailures = 0
		s.outboxRebuildRetryAt = time.Time{}
		s.outboxRebuildRetryReason = ""
	}

	if s.outboxRebuildRetryReason != "" {
		retryReasonActive := (s.outboxRebuildRetryReason == "outbox_lag" && lagDegraded) ||
			(s.outboxRebuildRetryReason == "outbox_backlog" && (!backlogKnown || backlogDegraded))
		if !retryReasonActive {
			s.outboxRebuildFailures = 0
			s.outboxRebuildRetryAt = time.Time{}
			s.outboxRebuildRetryReason = ""
		}
	}

	lagRetryPending := s.outboxRebuildRetryReason == "outbox_lag" && !s.outboxRebuildRetryAt.IsZero()
	if lagDegraded {
		if !s.outboxRebuildLatched && !s.outboxRebuildRunning && !lagRetryPending {
			s.lagFailures++
		}
	} else {
		s.lagFailures = 0
	}
	failures := s.lagFailures
	lagReady := lagDegraded && failures >= s.cfg.Gateway.Scheduling.OutboxLagRebuildFailures
	retryDue := s.outboxRebuildRetryReason != "" &&
		!s.outboxRebuildRetryAt.IsZero() && !now.Before(s.outboxRebuildRetryAt)

	reason := ""
	lagCanPreemptRetry := lagReady && s.outboxRebuildRetryReason != "outbox_lag"
	if !s.outboxRebuildLatched && !s.outboxRebuildRunning &&
		(s.outboxRebuildRetryAt.IsZero() || retryDue || lagCanPreemptRetry) {
		switch {
		case lagReady || (retryDue && s.outboxRebuildRetryReason == "outbox_lag" && lagDegraded):
			if s.outboxRebuildRetryReason != "" && s.outboxRebuildRetryReason != "outbox_lag" {
				s.outboxRebuildFailures = 0
				s.outboxRebuildRetryAt = time.Time{}
				s.outboxRebuildRetryReason = ""
			}
			reason = "outbox_lag"
			s.lagFailures = 0
		case backlogDegraded && (s.outboxRebuildRetryReason == "" ||
			(retryDue && s.outboxRebuildRetryReason == "outbox_backlog")):
			reason = "outbox_backlog"
		}
		if reason != "" {
			s.outboxRebuildRunning = true
		}
	}
	s.lagMu.Unlock()

	if logLagWarning {
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox lag warning: %ds", lagSeconds)
	}

	if reason == "" {
		return
	}

	var rebuildErr error
	switch reason {
	case "outbox_lag":
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox lag rebuild triggered: lag=%s failures=%d", lag, failures)
		rebuildErr = s.triggerFullRebuild(reason)
	case "outbox_backlog":
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] outbox backlog rebuild triggered: backlog=%d", backlog)
		rebuildErr = s.triggerFullRebuild(reason)
	}

	s.lagMu.Lock()
	s.outboxRebuildRunning = false
	if rebuildErr == nil {
		s.outboxRebuildLatched = true
		s.outboxRebuildFailures = 0
		s.outboxRebuildRetryAt = time.Time{}
		s.outboxRebuildRetryReason = ""
	} else {
		s.outboxRebuildLatched = false
		s.outboxRebuildFailures++
		s.outboxRebuildRetryAt = time.Now().Add(outboxRebuildRetryDelay(s.outboxRebuildFailures))
		s.outboxRebuildRetryReason = reason
	}
	s.lagMu.Unlock()

	if rebuildErr != nil {
		logger.LegacyPrintf("service.scheduler_snapshot", "[Scheduler] %s rebuild failed: %v", reason, rebuildErr)
	}
}

func outboxRebuildRetryDelay(failures int) time.Duration {
	delay := outboxRebuildRetryBaseDelay
	for i := 1; i < failures && delay < outboxRebuildRetryMaxDelay; i++ {
		delay *= 2
		if delay >= outboxRebuildRetryMaxDelay {
			return outboxRebuildRetryMaxDelay
		}
	}
	return delay
}

func (s *SchedulerSnapshotService) clearOutboxDegradedEpisode() {
	if s == nil {
		return
	}
	s.lagMu.Lock()
	if s.lagFailures != 0 || s.outboxRebuildLatched || s.outboxRebuildRunning ||
		s.outboxRebuildFailures != 0 || !s.outboxRebuildRetryAt.IsZero() ||
		s.outboxRebuildRetryReason != "" || s.outboxLagWarningActive {
		s.lagFailures = 0
		s.outboxRebuildLatched = false
		s.outboxRebuildFailures = 0
		s.outboxRebuildRetryAt = time.Time{}
		s.outboxRebuildRetryReason = ""
		s.outboxLagWarningActive = false
	}
	s.lagMu.Unlock()
}

func (s *SchedulerSnapshotService) shouldLogOutboxMaxIDError(now time.Time) bool {
	s.lagMu.Lock()
	defer s.lagMu.Unlock()
	if !s.outboxMaxIDErrorLastLoggedAt.IsZero() && now.Sub(s.outboxMaxIDErrorLastLoggedAt) < outboxMaxIDErrorLogSampleInterval {
		return false
	}
	s.outboxMaxIDErrorLastLoggedAt = now
	return true
}

func (s *SchedulerSnapshotService) shouldLogOutboxLagWarning(active bool) bool {
	s.lagMu.Lock()
	defer s.lagMu.Unlock()
	shouldLog := active && !s.outboxLagWarningActive
	s.outboxLagWarningActive = active
	return shouldLog
}

func (s *SchedulerSnapshotService) loadAccountsForRebuild(
	ctx context.Context,
	bucket domain.SchedulerBucket,
	queries *schedulerAccountQueryCache,
) ([]domain.Account, error) {
	key, cacheable := schedulerAccountQueryKeyForBucket(bucket)
	if queries == nil || !cacheable {
		return s.loadAccountsFromDB(ctx, bucket, bucket.Mode == appsettings.SchedulerModeMixed)
	}

	if accounts, ok := queries.accounts[key]; ok {
		return accounts, nil
	}
	if queries.remaining[key] <= 1 {
		return s.loadAccountsFromDB(ctx, bucket, false)
	}
	accounts, err := s.loadAccountsFromDB(ctx, bucket, false)
	if err != nil {
		return nil, err
	}
	queries.accounts[key] = accounts
	return accounts, nil
}

func (s *SchedulerSnapshotService) bucketFor(groupID *int64, platform string, mode string) domain.SchedulerBucket {
	return domain.SchedulerBucket{
		GroupID:  s.normalizeGroupID(groupID),
		Platform: platform,
		Mode:     mode,
	}
}

func (s *SchedulerSnapshotService) normalizeGroupID(groupID *int64) int64 {
	if s.cfg.UsesSharedSimpleModePool() {
		return 0
	}
	if groupID == nil || *groupID <= 0 {
		return 0
	}
	return *groupID
}

func (s *SchedulerSnapshotService) normalizeGroupIDs(groupIDs []int64) []int64 {
	if s.cfg.UsesSharedSimpleModePool() {
		return []int64{0}
	}
	if len(groupIDs) == 0 {
		return []int64{0}
	}
	seen := make(map[int64]struct{}, len(groupIDs))
	out := make([]int64, 0, len(groupIDs))
	for _, id := range groupIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return []int64{0}
	}
	return out
}

func (s *SchedulerSnapshotService) resolveMode(platform string, hasForcePlatform bool) string {
	if hasForcePlatform {
		return appsettings.SchedulerModeForced
	}
	if platform == domain.PlatformAnthropic || platform == domain.PlatformGemini {
		return appsettings.SchedulerModeMixed
	}
	return appsettings.SchedulerModeSingle
}

func (s *SchedulerSnapshotService) guardFallback(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.cfg == nil || s.cfg.Gateway.Scheduling.DbFallbackEnabled {
		if s.fallbackLimit == nil || s.fallbackLimit.Allow() {
			return nil
		}
		return ErrSchedulerFallbackLimited
	}
	return ErrSchedulerCacheNotReady
}

func (s *SchedulerSnapshotService) withFallbackTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if s.cfg == nil || s.cfg.Gateway.Scheduling.DbFallbackTimeoutSeconds <= 0 {
		return context.WithCancel(ctx)
	}
	timeout := time.Duration(s.cfg.Gateway.Scheduling.DbFallbackTimeoutSeconds) * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return context.WithCancel(ctx)
		}
		if remaining < timeout {
			timeout = remaining
		}
	}
	return context.WithTimeout(ctx, timeout)
}

func (s *SchedulerSnapshotService) outboxPollInterval() time.Duration {
	if s.cfg == nil {
		return time.Second
	}
	sec := s.cfg.Gateway.Scheduling.OutboxPollIntervalSeconds
	if sec <= 0 {
		return time.Second
	}
	return time.Duration(sec) * time.Second
}

func (s *SchedulerSnapshotService) fullRebuildInterval() time.Duration {
	if s.cfg == nil {
		return 0
	}
	sec := s.cfg.Gateway.Scheduling.FullRebuildIntervalSeconds
	if sec <= 0 {
		return 0
	}
	return time.Duration(sec) * time.Second
}

func dedupeBuckets(in []domain.SchedulerBucket) []domain.SchedulerBucket {
	seen := make(map[string]struct{}, len(in))
	out := make([]domain.SchedulerBucket, 0, len(in))
	for _, bucket := range in {
		key := bucket.String()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, bucket)
	}
	return out
}

func parseInt64Slice(value any) []int64 {
	raw, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]int64, 0, len(raw))
	for _, item := range raw {
		if v, ok := toInt64(item); ok && v > 0 {
			out = append(out, v)
		}
	}
	return out
}

func toInt64(value any) (int64, bool) {
	switch v := value.(type) {
	case float64:
		return int64(v), true
	case int64:
		return v, true
	case int:
		return int64(v), true
	case json.Number:
		parsed, err := strconv.ParseInt(v.String(), 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

type fallbackLimiter struct {
	maxQPS int
	mu     sync.Mutex
	window time.Time
	count  int
}

func newFallbackLimiter(maxQPS int) *fallbackLimiter {
	if maxQPS <= 0 {
		return nil
	}
	return &fallbackLimiter{
		maxQPS: maxQPS,
		window: time.Now(),
	}
}

func (l *fallbackLimiter) Allow() bool {
	if l == nil || l.maxQPS <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	if now.Sub(l.window) >= time.Second {
		l.window = now
		l.count = 0
	}
	if l.count >= l.maxQPS {
		return false
	}
	l.count++
	return true
}
