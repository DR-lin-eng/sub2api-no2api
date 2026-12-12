package billing

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

func TestNewUserGroupRateResolver_Defaults(t *testing.T) {
	resolver := NewUserGroupRateResolver(nil, nil, 0, nil, "")

	require.NotNil(t, resolver)
	require.NotNil(t, resolver.cache)
	require.Equal(t, DefaultUserGroupRateCacheTTL, resolver.cacheTTL)
	require.NotNil(t, resolver.sf)
	require.Equal(t, "service.gateway", resolver.logComponent)
}

func TestUserGroupRateResolverResolve_FallbackForNilResolverAndInvalidIDs(t *testing.T) {
	var nilResolver *UserGroupRateResolver
	require.Equal(t, 1.4, nilResolver.Resolve(context.Background(), 101, 202, 1.4))

	resolver := NewUserGroupRateResolver(nil, nil, time.Second, nil, "service.test")
	require.Equal(t, 1.4, resolver.Resolve(context.Background(), 0, 202, 1.4))
	require.Equal(t, 1.4, resolver.Resolve(context.Background(), 101, 0, 1.4))
}

type changingRateRepo struct {
	ports.UserGroupRateRepository
	version atomic.Uint64
	calls   atomic.Int64
	lookup  func(int64) (*float64, error)
}

func (r *changingRateRepo) RateCacheGeneration() uint64 { return r.version.Load() }
func (r *changingRateRepo) GetByUserAndGroup(context.Context, int64, int64) (*float64, error) {
	return r.lookup(r.calls.Add(1))
}

func TestUserGroupRatePerRequestDefaultAndRetry(t *testing.T) {
	repo := &changingRateRepo{lookup: func(n int64) (*float64, error) {
		if n == 1 {
			return nil, errors.New("unavailable")
		}
		return nil, nil
	}}
	res := NewUserGroupRateResolver(repo, nil, time.Minute, nil, "")
	for _, want := range []float64{7, 1, 2, 1} {
		require.Equal(t, want, res.Resolve(t.Context(), 1, 2, want))
	}
	require.EqualValues(t, 2, repo.calls.Load())
	repo.version.Add(1)
	results := make(chan bool, 32)
	for j := range cap(results) {
		go func() { d := float64(j + 1); results <- res.Resolve(t.Context(), 1, 2, d) == d }()
	}
	for range cap(results) {
		require.True(t, <-results)
	}
	require.EqualValues(t, 3, repo.calls.Load())
}

func TestUserGroupRateLateReadDoesNotPoisonNewGeneration(t *testing.T) {
	started, resume := make(chan struct{}), make(chan struct{})
	repo := &changingRateRepo{lookup: func(n int64) (*float64, error) {
		if n == 1 {
			close(started)
			<-resume
		}
		rate := float64(n)
		return &rate, nil
	}}
	res := NewUserGroupRateResolver(repo, nil, time.Minute, nil, "")
	old := make(chan float64, 1)
	go func() { old <- res.Resolve(t.Context(), 1, 2, 5) }()
	<-started
	repo.version.Add(1)
	require.Equal(t, 2., res.Resolve(t.Context(), 1, 2, 5))
	close(resume)
	require.Equal(t, 1., <-old)
	require.Equal(t, 2., res.Resolve(t.Context(), 1, 2, 5))
	require.EqualValues(t, 2, repo.calls.Load())
}
