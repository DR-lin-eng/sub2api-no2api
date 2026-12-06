//go:build unit

package identity

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

type invalidAuthEdgeBlockerStub struct {
	keys      []string
	expiresAt []time.Time
	health    domain.InvalidAuthEdgeHealth
}

func (s *invalidAuthEdgeBlockerStub) EnqueueBlock(clientKey string, expiresAt time.Time) bool {
	s.keys = append(s.keys, clientKey)
	s.expiresAt = append(s.expiresAt, expiresAt)
	return true
}

func (s *invalidAuthEdgeBlockerStub) Health() domain.InvalidAuthEdgeHealth { return s.health }

func (s *invalidAuthEdgeBlockerStub) Stop() {}

func newInvalidAuthLimiterForTest(threshold, capacity int) *invalidAuthAbuseLimiter {
	cfg := &config.Config{APIKeyAuth: config.APIKeyAuthCacheConfig{
		InvalidAbuse: config.InvalidAuthAbuseConfig{
			Enabled: true, Threshold: threshold, WindowSeconds: 60, BlockSeconds: 10, Capacity: capacity,
		},
	}}
	return newInvalidAuthAbuseLimiter(cfg)
}

func TestInvalidAuthAbuseLimiterBlocksAndExpires(t *testing.T) {
	l := newInvalidAuthLimiterForTest(3, 16)
	now := time.Date(2026, 7, 17, 0, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }

	for range 3 {
		l.record("203.0.113.1")
	}
	retry, blocked := l.check("203.0.113.1")
	require.True(t, blocked)
	require.Equal(t, 10*time.Second, retry)

	now = now.Add(11 * time.Second)
	_, blocked = l.check("203.0.113.1")
	require.False(t, blocked)
	now = now.Add(61 * time.Second)
	_, blocked = l.check("203.0.113.1")
	require.False(t, blocked)
	require.Zero(t, l.health().Tracked)
}

func TestInvalidAuthAbuseLimiterEnqueuesEdgeBlockOnlyOnTransition(t *testing.T) {
	cfg := &config.Config{APIKeyAuth: config.APIKeyAuthCacheConfig{
		InvalidAbuse: config.InvalidAuthAbuseConfig{
			Enabled: true, Threshold: 3, WindowSeconds: 60, BlockSeconds: 10, Capacity: 16,
		},
	}}
	service := NewAPIKeyService(nil, nil, nil, nil, nil, nil, cfg)
	now := time.Date(2026, 8, 17, 0, 0, 0, 0, time.UTC)
	service.invalidAuthAbuse.now = func() time.Time { return now }
	edge := &invalidAuthEdgeBlockerStub{health: domain.InvalidAuthEdgeHealth{Enabled: true, ActiveRules: 1}}
	service.SetInvalidAuthEdgeBlocker(edge)

	for range 4 {
		service.RecordInvalidAuthFailure("203.0.113.40")
	}
	require.Equal(t, []string{"203.0.113.40"}, edge.keys)
	require.Equal(t, now.Add(10*time.Second), edge.expiresAt[0])
	require.True(t, service.InvalidAuthAbuseHealth().Cloudflare.Enabled)
	require.Equal(t, 1, service.InvalidAuthAbuseHealth().Cloudflare.ActiveRules)
}

func TestInvalidAuthAbuseLimiterCapacityUsesBoundedOverflowProtection(t *testing.T) {
	l := newInvalidAuthLimiterForTest(2, 2)
	now := time.Now()
	l.now = func() time.Time { return now }
	l.record("198.51.100.1")
	l.record("198.51.100.2")
	l.record("198.51.100.3")
	l.record("198.51.100.4")

	_, blocked := l.check("198.51.100.5")
	require.True(t, blocked)
	_, trackedBlocked := l.check("198.51.100.1")
	require.False(t, trackedBlocked, "global overflow protection should spare existing tracked NATs")
	health := l.health()
	require.Equal(t, int64(2), health.Tracked)
	require.Equal(t, uint64(2), health.Overflowed)
	require.Equal(t, uint64(1), health.GlobalBlocked)
}

func TestInvalidAuthAbuseLimiterConcurrentCapacityIsBounded(t *testing.T) {
	const capacity = 64
	l := newInvalidAuthLimiterForTest(1000, capacity)
	var wg sync.WaitGroup
	for i := range 1000 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			l.record(fmt.Sprintf("198.51.100.%d", i))
		}(i)
	}
	wg.Wait()
	health := l.health()
	require.LessOrEqual(t, health.Tracked, int64(capacity))
	require.Equal(t, uint64(1000), health.Recorded)
	require.Equal(t, uint64(1000-capacity), health.Overflowed)
}

func TestInvalidAuthAbuseLimiterReclaimsExpiredCapacity(t *testing.T) {
	const capacity = 16
	l := newInvalidAuthLimiterForTest(100, capacity)
	now := time.Now()
	l.now = func() time.Time { return now }
	for i := range capacity {
		l.record(fmt.Sprintf("source-%d", i))
	}
	require.Equal(t, int64(capacity), l.health().Tracked)

	now = now.Add(61 * time.Second)
	for i := range invalidAuthAbuseShardCount {
		l.check(fmt.Sprintf("new-source-%d", i))
		now = now.Add(101 * time.Millisecond)
	}
	require.Less(t, l.health().Tracked, int64(capacity))
	l.record("fresh-source")
	require.LessOrEqual(t, l.health().Tracked, int64(capacity))
}
