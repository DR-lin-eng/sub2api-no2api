package identity

import (
	"context"
	"crypto/sha256"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

type apiKeyAuthBloom struct {
	cache     ports.APIKeyAuthBloomCache
	repo      ports.APIKeyAuthBloomRepository
	start     sync.Once
	stop      sync.Once
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	rejected  atomic.Uint64
	fallbacks atomic.Uint64
	rebuilds  atomic.Uint64
	failures  atomic.Uint64
}

func (s *APIKeyService) initAuthBloom(cfg *config.Config) {
	if cfg == nil || !cfg.APIKeyAuth.Bloom.Enabled {
		return
	}
	cache, cacheOK := s.cache.(ports.APIKeyAuthBloomCache)
	repo, repoOK := s.apiKeyRepo.(ports.APIKeyAuthBloomRepository)
	if !cacheOK || !repoOK {
		return
	}
	repo.SetAuthKeyBloomCache(cache)
	s.authBloom = &apiKeyAuthBloom{cache: cache, repo: repo}
}

func (s *APIKeyService) authBloomRejects(ctx context.Context, digest [sha256.Size]byte) bool {
	b := s.authBloom
	if b == nil {
		return false
	}
	checkCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	maybe, err := b.cache.MayContainAuthKey(checkCtx, digest)
	if err != nil {
		b.fallbacks.Add(1)
		return false
	}
	if !maybe {
		b.rejected.Add(1)
		return true
	}
	return false
}

func (s *APIKeyService) startAuthBloom(ctx context.Context) {
	b := s.authBloom
	if b == nil {
		return
	}
	b.start.Do(func() {
		workerCtx, cancel := context.WithCancel(ctx)
		b.cancel = cancel
		b.wg.Add(1)
		go func() {
			defer b.wg.Done()
			timer := time.NewTimer(0)
			defer timer.Stop()
			for {
				select {
				case <-workerCtx.Done():
					return
				case <-timer.C:
				}
				buildCtx, buildCancel := context.WithTimeout(workerCtx, 2*time.Minute)
				err := b.cache.InitializeAuthKeyBloom(buildCtx, b.repo.WalkAuthKeyDigests)
				buildCancel()
				if err != nil {
					b.failures.Add(1)
				} else {
					b.rebuilds.Add(1)
				}
				// At most one scan per node per interval, with a shared build lease.
				timer.Reset(30 * time.Second)
			}
		}()
	})
}

func (s *APIKeyService) stopAuthBloom() {
	if b := s.authBloom; b != nil {
		b.stop.Do(func() {
			if b.cancel != nil {
				b.cancel()
			}
			b.wg.Wait()
		})
	}
}

func (s *APIKeyService) AuthBloomHealth() domain.APIKeyAuthBloomHealth {
	if s == nil || s.authBloom == nil {
		return domain.APIKeyAuthBloomHealth{}
	}
	b := s.authBloom
	return domain.APIKeyAuthBloomHealth{Enabled: true, Rejected: b.rejected.Load(), Fallbacks: b.fallbacks.Load(), Rebuilds: b.rebuilds.Load(), Failures: b.failures.Load()}
}
