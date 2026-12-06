package cluster

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/google/uuid"
)

const (
	clusterRuntimeMaintenanceInterval = 10 * time.Minute
	clusterRuntimeRetention           = 7 * 24 * time.Hour
	clusterRuntimeTaskHistoryLimit    = 10_000
)

type ClusterHealthChecker interface {
	RedisHealthy(ctx context.Context) bool
}

type ClusterService struct {
	repo      ports.ClusterRepository
	cfg       *config.Config
	health    ClusterHealthChecker
	buildInfo domain.BuildInfo

	nodeID    string
	nodeName  string
	runnerID  string
	startedAt time.Time

	ctx             context.Context
	cancel          context.CancelFunc
	startOnce       sync.Once
	stopOnce        sync.Once
	wg              sync.WaitGroup
	maintenanceMu   sync.Mutex
	lastMaintenance time.Time
	loadSampler     clusterLoadSampler
	requestLoadMu   sync.RWMutex
	requestLoad     clusterRequestLoadSource
	billingLoadMu   sync.RWMutex
	billingLoad     ports.UsageBillingQueueLoadSource
}

func NewClusterService(repo ports.ClusterRepository, cfg *config.Config, health ClusterHealthChecker, buildInfo domain.BuildInfo) *ClusterService {
	nodeID := "sub2api-node"
	if cfg != nil && strings.TrimSpace(cfg.Deployment.NodeID) != "" {
		nodeID = strings.TrimSpace(cfg.Deployment.NodeID)
	} else if cfg != nil && strings.TrimSpace(cfg.Deployment.NodeName) != "" {
		nodeID = strings.TrimSpace(cfg.Deployment.NodeName)
	}
	return newClusterService(repo, cfg, health, buildInfo, nodeID)
}

func newClusterService(repo ports.ClusterRepository, cfg *config.Config, health ClusterHealthChecker, buildInfo domain.BuildInfo, nodeID string) *ClusterService {
	ctx, cancel := context.WithCancel(context.Background())
	nodeName := "sub2api-node"
	if cfg != nil && strings.TrimSpace(cfg.Deployment.NodeName) != "" {
		nodeName = strings.TrimSpace(cfg.Deployment.NodeName)
	}
	return &ClusterService{
		repo:        repo,
		cfg:         cfg,
		health:      health,
		buildInfo:   buildInfo,
		nodeID:      nodeID,
		nodeName:    nodeName,
		runnerID:    fmt.Sprintf("%s-%s", nodeID, uuid.NewString()),
		startedAt:   time.Now().UTC(),
		loadSampler: newDefaultClusterLoadSampler(),
		ctx:         ctx,
		cancel:      cancel,
	}
}

func ProvideClusterService(repo ports.ClusterRepository, cfg *config.Config, health ClusterHealthChecker, buildInfo domain.BuildInfo) (*ClusterService, error) {
	if cfg == nil || !cfg.Deployment.IsMultiInstance() {
		svc := NewClusterService(repo, cfg, health, buildInfo)
		svc.Start()
		return svc, nil
	}
	nodeID, err := resolveClusterNodeID(cfg)
	if err != nil {
		return nil, err
	}
	svc := newClusterService(repo, cfg, health, buildInfo, nodeID)
	svc.Start()
	return svc, nil
}

func (s *ClusterService) Start() {
	if s == nil || s.repo == nil {
		return
	}
	s.startOnce.Do(func() {
		s.reportWithLog()
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			interval := s.heartbeatInterval()
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-s.ctx.Done():
					return
				case <-ticker.C:
					s.reportWithLog()
				}
			}
		}()
	})
}

func (s *ClusterService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		s.cancel()
		s.wg.Wait()
		if s.repo != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = s.repo.MarkInstanceStopped(ctx, s.runnerID, time.Now().UTC())
		}
	})
}

func (s *ClusterService) WorkerEnabled() bool {
	return s != nil && s.cfg != nil && s.cfg.Deployment.WorkerEnabledResolved()
}

func (s *ClusterService) NodeName() string {
	if s == nil {
		return ""
	}
	return s.nodeName
}

func (s *ClusterService) NodeID() string {
	if s == nil {
		return ""
	}
	return s.nodeID
}

func (s *ClusterService) RunnerID() string {
	if s == nil {
		return ""
	}
	return s.runnerID
}

func (s *ClusterService) SetRequestLoadSource(source clusterRequestLoadSource) {
	if s == nil {
		return
	}
	s.requestLoadMu.Lock()
	s.requestLoad = source
	s.requestLoadMu.Unlock()
}

func (s *ClusterService) SetUsageBillingQueueLoadSource(source ports.UsageBillingQueueLoadSource) {
	if s == nil {
		return
	}
	s.billingLoadMu.Lock()
	s.billingLoad = source
	s.billingLoadMu.Unlock()
}

func (s *ClusterService) Version() string {
	if s == nil {
		return ""
	}
	return s.buildInfo.Version
}

func (s *ClusterService) RenameNode(ctx context.Context, nodeID, displayName string) error {
	if s == nil || s.repo == nil {
		return errors.New("cluster service is unavailable")
	}
	nodeID = strings.TrimSpace(nodeID)
	displayName = strings.TrimSpace(displayName)
	if nodeID == "" || displayName == "" || len(displayName) > 128 {
		return domain.ErrClusterNodeNameInvalid
	}
	for _, char := range displayName {
		if char < 0x20 || char == 0x7f {
			return domain.ErrClusterNodeNameInvalid
		}
	}
	return s.repo.RenameNode(ctx, nodeID, displayName)
}

func (s *ClusterService) heartbeatInterval() time.Duration {
	seconds := 30
	if s != nil && s.cfg != nil && s.cfg.Deployment.HeartbeatIntervalSeconds > 0 {
		seconds = s.cfg.Deployment.HeartbeatIntervalSeconds
	}
	return time.Duration(seconds) * time.Second
}

func (s *ClusterService) staleAfter() time.Duration {
	seconds := 90
	if s != nil && s.cfg != nil && s.cfg.Deployment.StaleAfterSeconds > 0 {
		seconds = s.cfg.Deployment.StaleAfterSeconds
	}
	return time.Duration(seconds) * time.Second
}

func (s *ClusterService) taskLeaseTTL() time.Duration {
	seconds := 60
	if s != nil && s.cfg != nil && s.cfg.Deployment.TaskLeaseSeconds > 0 {
		seconds = s.cfg.Deployment.TaskLeaseSeconds
	}
	return time.Duration(seconds) * time.Second
}

func (s *ClusterService) currentInstance(ctx context.Context) domain.ClusterInstance {
	hostname, _ := os.Hostname()
	redisOK := false
	if s.health != nil {
		pingCtx, cancel := context.WithTimeout(ctx, time.Second)
		redisOK = s.health.RedisHealthy(pingCtx)
		cancel()
	}
	mode := config.DeploymentModeStandalone
	workerMode := config.WorkerModeAuto
	workerEnabled := true
	if s.cfg != nil {
		mode = s.cfg.Deployment.Mode
		workerMode = s.cfg.Deployment.WorkerMode()
		workerEnabled = s.cfg.Deployment.WorkerEnabledResolved()
	}
	return domain.ClusterInstance{
		NodeID:         s.nodeID,
		RunnerID:       s.runnerID,
		NodeName:       s.nodeName,
		DeploymentMode: mode,
		WorkerMode:     workerMode,
		WorkerEnabled:  workerEnabled,
		Version:        s.buildInfo.Version,
		Hostname:       hostname,
		ProcessID:      os.Getpid(),
		DatabaseOK:     true,
		RedisOK:        redisOK,
		StartedAt:      s.startedAt,
		LastSeenAt:     time.Now().UTC(),
		Status:         domain.ClusterInstanceStatusOnline,
		Current:        true,
		Load:           s.currentLoad(ctx),
	}
}

func (s *ClusterService) currentLoad(ctx context.Context) *domain.ClusterInstanceLoad {
	load := domain.ClusterInstanceLoad{CollectedAt: time.Now().UTC()}
	if s.loadSampler != nil {
		load = s.loadSampler.Sample(ctx)
	}
	s.requestLoadMu.RLock()
	requestLoad := s.requestLoad
	s.requestLoadMu.RUnlock()
	if requestLoad != nil {
		load.InFlightRequests = requestLoad.InFlightRequests()
	}
	s.billingLoadMu.RLock()
	billingLoad := s.billingLoad
	s.billingLoadMu.RUnlock()
	if billingLoad != nil {
		stats := billingLoad.UsageBillingQueueNodeStats()
		load.UsageBilling = &stats
	}
	if statsProvider, ok := s.repo.(clusterConnectionStatsProvider); ok {
		stats := statsProvider.ClusterConnectionStats()
		load.DBConnectionsActive = stats.Active
		load.DBConnectionsIdle = stats.Idle
		load.DBConnectionsMax = stats.Max
	}
	if statsProvider, ok := s.health.(clusterConnectionStatsProvider); ok {
		stats := statsProvider.ClusterConnectionStats()
		load.RedisConnectionsActive = stats.Active
		load.RedisConnectionsIdle = stats.Idle
		load.RedisConnectionsMax = stats.Max
	}
	if s.cfg != nil {
		if load.DBConnectionsMax <= 0 {
			load.DBConnectionsMax = s.cfg.Database.MaxOpenConns
		}
		if load.RedisConnectionsMax <= 0 {
			load.RedisConnectionsMax = s.cfg.Redis.PoolSize
		}
	}
	return &load
}

func (s *ClusterService) reportWithLog() {
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	defer cancel()
	if err := s.repo.UpsertInstance(ctx, s.currentInstance(ctx)); err != nil {
		logger.LegacyPrintf("service.cluster", "[Cluster] heartbeat failed node=%s: %v", s.nodeName, err)
		return
	}
	now := time.Now().UTC()
	if !s.beginMaintenance(now) {
		return
	}
	if err := s.repo.ExpireStaleTasks(ctx, now); err != nil {
		logger.LegacyPrintf("service.cluster", "[Cluster] expire stale tasks failed: %v", err)
	}
	if err := s.repo.PruneRuntime(
		ctx,
		now.Add(-clusterRuntimeRetention),
		now.Add(-clusterRuntimeRetention),
		clusterRuntimeTaskHistoryLimit,
	); err != nil {
		logger.LegacyPrintf("service.cluster", "[Cluster] prune runtime history failed: %v", err)
	}
}

func (s *ClusterService) beginMaintenance(now time.Time) bool {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	if !s.lastMaintenance.IsZero() && now.Sub(s.lastMaintenance) < clusterRuntimeMaintenanceInterval {
		return false
	}
	s.lastMaintenance = now
	return true
}

func (s *ClusterService) GetStatus(ctx context.Context) (*domain.ClusterStatus, error) {
	if s == nil || s.repo == nil {
		return nil, errors.New("cluster service is unavailable")
	}
	if err := s.repo.UpsertInstance(ctx, s.currentInstance(ctx)); err != nil {
		return nil, fmt.Errorf("refresh current cluster instance: %w", err)
	}
	now := time.Now().UTC()
	_ = s.repo.ExpireStaleTasks(ctx, now)
	instances, err := s.repo.ListInstances(ctx)
	if err != nil {
		return nil, fmt.Errorf("list cluster instances: %w", err)
	}
	tasks, err := s.repo.ListTaskRuns(ctx, 100)
	if err != nil {
		return nil, fmt.Errorf("list cluster tasks: %w", err)
	}
	activeTasksByRunner := make(map[string]int)
	for i := range tasks {
		if tasks[i].Status == domain.ClusterTaskStatusRunning {
			activeTasksByRunner[tasks[i].RunnerID]++
		}
	}

	deployment := config.DeploymentConfig{
		Mode:                     config.DeploymentModeStandalone,
		WorkerEnabled:            config.WorkerModeAuto,
		HeartbeatIntervalSeconds: 30,
		StaleAfterSeconds:        90,
		TaskLeaseSeconds:         60,
	}
	if s.cfg != nil {
		deployment = s.cfg.Deployment
	}
	status := &domain.ClusterStatus{
		Deployment: domain.ClusterDeploymentStatus{
			Mode:                       deployment.Mode,
			NodeID:                     s.nodeID,
			NodeName:                   s.nodeName,
			RunnerID:                   s.runnerID,
			WorkerMode:                 deployment.WorkerMode(),
			WorkerEnabled:              deployment.WorkerEnabledResolved(),
			FrontendEnabled:            true,
			HeartbeatIntervalSeconds:   deployment.HeartbeatIntervalSeconds,
			StaleAfterSeconds:          deployment.StaleAfterSeconds,
			TaskLeaseSeconds:           deployment.TaskLeaseSeconds,
			UpdateDriver:               config.DeploymentUpdateDriverBinary,
			RolloutPollSeconds:         deployment.RolloutPollSeconds,
			RolloutDrainGraceSeconds:   deployment.RolloutDrainGraceSeconds,
			RolloutDrainTimeoutSeconds: deployment.RolloutDrainTimeoutSeconds,
			RolloutVerifyHeartbeats:    deployment.RolloutVerifyHeartbeats,
		},
		Instances:  instances,
		Tasks:      tasks,
		ObservedAt: now,
	}
	staleBefore := now.Add(-s.staleAfter())
	for i := range status.Instances {
		instance := &status.Instances[i]
		if instance.Load != nil {
			if instance.Load.CollectedAt.Before(instance.LastSeenAt.Add(-2 * s.heartbeatInterval())) {
				instance.Load = nil
			} else {
				instance.Load.ActiveTasks = activeTasksByRunner[instance.RunnerID]
			}
		}
		instance.Current = instance.RunnerID == s.runnerID
		if instance.Current {
			status.Deployment.NodeName = instance.NodeName
		}
		switch {
		case instance.StoppedAt != nil:
			instance.Status = domain.ClusterInstanceStatusStopped
			status.Summary.StoppedNodes++
		case instance.LastSeenAt.Before(staleBefore):
			instance.Status = domain.ClusterInstanceStatusStale
			status.Summary.StaleNodes++
		default:
			instance.Status = domain.ClusterInstanceStatusOnline
			status.Summary.OnlineNodes++
			if instance.WorkerEnabled {
				status.Summary.WorkerNodes++
			}
			if !instance.DatabaseOK || !instance.RedisOK {
				status.Summary.UnhealthyNodes++
			}
		}
	}
	for i := range status.Tasks {
		if status.Tasks[i].Status == domain.ClusterTaskStatusRunning {
			status.Summary.ActiveTasks++
		}
	}
	return status, nil
}

func (s *ClusterService) RunTask(ctx context.Context, taskKey string, metadata map[string]any, fn func(context.Context) (map[string]any, error)) (bool, error) {
	if s == nil || s.repo == nil || fn == nil {
		return false, errors.New("cluster task coordinator is unavailable")
	}
	if !s.WorkerEnabled() {
		return false, nil
	}
	taskKey = strings.TrimSpace(taskKey)
	if taskKey == "" {
		return false, errors.New("cluster task key is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now().UTC()
	task := domain.ClusterTaskRun{
		RunID:       uuid.NewString(),
		TaskKey:     taskKey,
		Status:      domain.ClusterTaskStatusRunning,
		NodeName:    s.nodeName,
		RunnerID:    s.runnerID,
		Metadata:    metadata,
		Result:      map[string]any{},
		StartedAt:   now,
		HeartbeatAt: now,
		LeaseUntil:  now.Add(s.taskLeaseTTL()),
	}
	acquired, err := s.repo.TryAcquireTask(ctx, task)
	if err != nil || !acquired {
		return acquired, err
	}

	taskCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	heartbeatErr := make(chan error, 1)
	ttl := s.taskLeaseTTL()
	interval := ttl / 3
	if interval < time.Second {
		interval = time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-taskCtx.Done():
				return
			case <-ticker.C:
				renewCtx, renewCancel := context.WithTimeout(context.Background(), 3*time.Second)
				err := s.repo.RenewTaskLease(renewCtx, task.RunID, s.runnerID, time.Now().UTC().Add(ttl))
				renewCancel()
				if err != nil {
					select {
					case heartbeatErr <- err:
					default:
					}
					cancel()
					return
				}
			}
		}
	}()

	result, runErr := fn(taskCtx)
	close(done)
	select {
	case leaseErr := <-heartbeatErr:
		if runErr == nil {
			runErr = fmt.Errorf("%w: %v", domain.ErrClusterTaskLeaseLost, leaseErr)
		}
	default:
	}
	status := domain.ClusterTaskStatusSucceeded
	errorMessage := ""
	if runErr != nil {
		status = domain.ClusterTaskStatusFailed
		errorMessage = runErr.Error()
	}
	finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
	finishErr := s.repo.FinishTask(finishCtx, task.RunID, s.runnerID, status, result, errorMessage)
	finishCancel()
	if runErr != nil {
		return true, runErr
	}
	if finishErr != nil {
		return true, finishErr
	}
	return true, nil
}
