package content

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/servertiming"
)

func NewContentModerationService(
	settingRepo ports.SettingRepository,
	repo ports.ContentModerationRepository,
	hashCache ports.ContentModerationHashCache,
	groupRepo ports.GroupRepository,
	userRepo ports.UserRepository,
	authCacheInvalidator ports.APIKeyAuthCacheInvalidator,
	emailService EmailSender,
) *ContentModerationService {
	lifecycleCtx, lifecycleCancel := context.WithCancel(context.Background())
	svc := &ContentModerationService{
		settingRepo:          settingRepo,
		repo:                 repo,
		hashCache:            hashCache,
		groupRepo:            groupRepo,
		userRepo:             userRepo,
		authCacheInvalidator: authCacheInvalidator,
		emailService:         emailService,
		httpClient:           servertiming.InstrumentClient(nil),
		asyncNotify:          make(chan struct{}, 1),
		lifecycleCtx:         lifecycleCtx,
		lifecycleCancel:      lifecycleCancel,
		workerCancels:        make(map[int]context.CancelFunc),
		keyHealth:            make(map[string]*contentModerationKeyHealth),
	}
	if settingRepo != nil && repo != nil {
		workerCount := domain.DefaultContentModerationWorkerCount
		loadCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if cfg, err := svc.loadConfig(loadCtx); err == nil && cfg != nil {
			workerCount = cfg.WorkerCount
		}
		cancel()
		svc.resizeWorkers(workerCount)
		svc.workerWG.Add(1)
		go svc.cleanupWorker(lifecycleCtx)
	}
	return svc
}

func ProvideContentModerationService(
	settingRepo ports.SettingRepository,
	repo ports.ContentModerationRepository,
	hashCache ports.ContentModerationHashCache,
	groupRepo ports.GroupRepository,
	userRepo ports.UserRepository,
	proxyRepo ports.ProxyRepository,
	authCacheInvalidator ports.APIKeyAuthCacheInvalidator,
	emailService EmailSender,
) *ContentModerationService {
	svc := NewContentModerationService(settingRepo, repo, hashCache, groupRepo, userRepo, authCacheInvalidator, emailService)
	svc.proxyRepo = proxyRepo
	return svc
}

func (s *ContentModerationService) resizeWorkers(count int) {
	if s == nil || s.stopped.Load() || s.asyncNotify == nil {
		return
	}
	if count <= 0 {
		count = domain.DefaultContentModerationWorkerCount
	}
	if count > domain.MaxContentModerationWorkerCount {
		count = domain.MaxContentModerationWorkerCount
	}

	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	if s.stopped.Load() {
		return
	}
	for id, cancel := range s.workerCancels {
		if id >= count {
			cancel()
			delete(s.workerCancels, id)
		}
	}
	for id := 0; id < count; id++ {
		if _, exists := s.workerCancels[id]; exists {
			continue
		}
		workerCtx, cancel := context.WithCancel(s.lifecycleCtx)
		s.workerCancels[id] = cancel
		s.workerWG.Add(1)
		go s.worker(workerCtx, id)
	}
}

// Stop releases all moderation workers and the periodic cleanup loop.
func (s *ContentModerationService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		s.stopped.Store(true)
		if s.lifecycleCancel != nil {
			s.lifecycleCancel()
		}
		s.workerMu.Lock()
		for id, cancel := range s.workerCancels {
			cancel()
			delete(s.workerCancels, id)
		}
		s.workerMu.Unlock()
		s.workerWG.Wait()
		s.asyncMu.Lock()
		s.asyncBuf = nil
		s.asyncHead = 0
		s.asyncSize = 0
		s.asyncMu.Unlock()
	})
}
