//go:build unit

package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type createLimitRepoStub struct {
	testutil.ApiKeyRepoStub
	active  int64
	created int
}

func (r *createLimitRepoStub) Create(context.Context, *domain.APIKey) error {
	r.created++
	return nil
}

func (r *createLimitRepoStub) CountByUserID(context.Context, int64) (int64, error) {
	return r.active, nil
}

type lockedCreateRepoStub struct {
	createLimitRepoStub
	limits []int
}

func (r *lockedCreateRepoStub) CreateWithinUserLimit(ctx context.Context, _ *domain.APIKey, maxActive int, admit func(context.Context) error) error {
	r.limits = append(r.limits, maxActive)
	if r.active >= int64(maxActive) {
		return domain.ErrAPIKeyCountExceeded
	}
	if err := admit(ctx); err != nil {
		return err
	}
	r.created++
	return nil
}

type failingCreateCountCache struct{ apiKeyCacheStub }

func (*failingCreateCountCache) IncrementCreateCount(context.Context, int64, time.Duration) (int64, error) {
	return 0, errors.New("redis down")
}

func createLimitConfig(maxActive, maxPerHour int) *config.Config {
	return &config.Config{APIKeyCreate: config.APIKeyCreateConfig{MaxActivePerUser: maxActive, MaxPerUserPerHour: maxPerHour}}
}

func TestPersistNewAPIKeyActiveLimit(t *testing.T) {
	disabled := &createLimitRepoStub{active: 1000}
	svc := &APIKeyService{apiKeyRepo: disabled, cfg: createLimitConfig(0, 0)}
	require.NoError(t, svc.persistNewAPIKey(context.Background(), &domain.APIKey{UserID: 1}, false))
	require.Equal(t, 1, disabled.created)

	locked := &lockedCreateRepoStub{createLimitRepoStub: createLimitRepoStub{active: 2}}
	svc = &APIKeyService{apiKeyRepo: locked, cfg: createLimitConfig(2, 0)}
	require.ErrorIs(t, svc.persistNewAPIKey(context.Background(), &domain.APIKey{UserID: 1}, false), domain.ErrAPIKeyCountExceeded)
	require.Equal(t, []int{2}, locked.limits, "the repository enforces the limit under its lock")
	require.NoError(t, svc.persistNewAPIKey(context.Background(), &domain.APIKey{UserID: 1}, true), "Media Studio keys are exempt")
	require.Equal(t, 1, locked.created)

	fallback := &createLimitRepoStub{active: 2}
	svc = &APIKeyService{apiKeyRepo: fallback, cfg: createLimitConfig(2, 0)}
	require.ErrorIs(t, svc.persistNewAPIKey(context.Background(), &domain.APIKey{UserID: 1}, false), domain.ErrAPIKeyCountExceeded)
	fallback.active = 1
	require.NoError(t, svc.persistNewAPIKey(context.Background(), &domain.APIKey{UserID: 1}, false))
	require.Equal(t, 1, fallback.created)
}

func TestCheckAPIKeyCreateRate(t *testing.T) {
	cache := &apiKeyCacheStub{}
	svc := &APIKeyService{cache: cache, cfg: createLimitConfig(0, 2)}
	require.NoError(t, svc.checkAPIKeyCreateRate(context.Background(), 5))
	require.NoError(t, svc.checkAPIKeyCreateRate(context.Background(), 5))
	require.ErrorIs(t, svc.checkAPIKeyCreateRate(context.Background(), 5), domain.ErrAPIKeyCreateLimited)
	require.Equal(t, []int64{5, 5, 5}, cache.createCounts)

	unlimited := &apiKeyCacheStub{}
	svc = &APIKeyService{cache: unlimited, cfg: createLimitConfig(0, 0)}
	require.NoError(t, svc.checkAPIKeyCreateRate(context.Background(), 5))
	require.Empty(t, unlimited.createCounts, "a disabled limit must not touch Redis")

	svc = &APIKeyService{cache: &failingCreateCountCache{}, cfg: createLimitConfig(0, 1)}
	require.NoError(t, svc.checkAPIKeyCreateRate(context.Background(), 5), "Redis errors fail open")
}

func TestPersistNewAPIKeyChecksActiveLimitBeforeHourlyQuota(t *testing.T) {
	cache := &apiKeyCacheStub{}
	locked := &lockedCreateRepoStub{createLimitRepoStub: createLimitRepoStub{active: 1}}
	svc := &APIKeyService{apiKeyRepo: locked, cache: cache, cfg: createLimitConfig(1, 1)}
	require.ErrorIs(t, svc.persistNewAPIKey(context.Background(), &domain.APIKey{UserID: 3}, false), domain.ErrAPIKeyCountExceeded)
	require.Empty(t, cache.createCounts, "rejection at the active cap must not consume hourly quota")

	locked.active = 0
	require.NoError(t, svc.persistNewAPIKey(context.Background(), &domain.APIKey{UserID: 3}, false))
	require.ErrorIs(t, svc.persistNewAPIKey(context.Background(), &domain.APIKey{UserID: 3}, false), domain.ErrAPIKeyCreateLimited)
	require.Equal(t, 1, locked.created)

	fallback := &createLimitRepoStub{active: 1}
	svc = &APIKeyService{apiKeyRepo: fallback, cache: cache, cfg: createLimitConfig(1, 1)}
	require.ErrorIs(t, svc.persistNewAPIKey(context.Background(), &domain.APIKey{UserID: 4}, false), domain.ErrAPIKeyCountExceeded)
	require.Equal(t, []int64{3, 3}, cache.createCounts)

	exempt := &apiKeyCacheStub{}
	svc = &APIKeyService{apiKeyRepo: &createLimitRepoStub{}, cache: exempt, cfg: createLimitConfig(0, 1)}
	require.NoError(t, svc.persistNewAPIKey(context.Background(), &domain.APIKey{UserID: 5}, true))
	require.Empty(t, exempt.createCounts, "Media Studio keys do not consume hourly quota")
}
