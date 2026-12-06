package billing

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type inflightReservationCacheStub struct {
	testutil.BillingCacheWorkerStub
	mu       sync.Mutex
	balance  float64
	entries  map[string]float64
	released []time.Duration
	err      error
	reserves int
}

func (c *inflightReservationCacheStub) GetUserBalance(context.Context, int64) (float64, error) {
	return c.balance, nil
}

func (c *inflightReservationCacheStub) ReserveInflight(_ context.Context, _ int64, token string, amount, balance float64, _ time.Duration, maxEntries int) (domain.InflightReservationResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reserves++
	if c.err != nil {
		return domain.InflightReservationResult{}, c.err
	}
	sum := 0.0
	for _, v := range c.entries {
		sum += v
	}
	if len(c.entries) >= maxEntries {
		return domain.InflightReservationResult{AtCapacity: true, Inflight: sum}, nil
	}
	if len(c.entries) > 0 && balance-sum < amount {
		return domain.InflightReservationResult{Inflight: sum}, nil
	}
	c.entries[token] = amount
	return domain.InflightReservationResult{Allowed: true, Inflight: sum + amount}, nil
}

func (c *inflightReservationCacheStub) ReleaseInflight(_ context.Context, _ int64, token string, grace time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, token)
	c.released = append(c.released, grace)
	return nil
}

func newInflightReservationTestService(cache *inflightReservationCacheStub, cfg config.InflightReservationConfig) *BillingCacheService {
	return &BillingCacheService{cache: cache, cfg: &config.Config{Billing: config.BillingConfig{InflightReservation: cfg}}}
}

func TestReserveInflightBalanceDisabledByDefault(t *testing.T) {
	cache := &inflightReservationCacheStub{balance: 1, entries: map[string]float64{}}
	svc := newInflightReservationTestService(cache, config.InflightReservationConfig{})
	release, err := svc.ReserveInflightBalance(context.Background(), &domain.User{ID: 1}, nil, nil)
	require.NoError(t, err)
	release()
	require.Zero(t, cache.reserves)

	svc = newInflightReservationTestService(cache, config.InflightReservationConfig{Enabled: true})
	_, err = svc.ReserveInflightBalance(context.Background(), &domain.User{ID: 1}, nil, nil)
	require.NoError(t, err)
	require.Zero(t, cache.reserves, "amount 0 keeps reservation off")
}

func TestReserveInflightBalanceRejectsOverdraftAndReleasesOnce(t *testing.T) {
	cache := &inflightReservationCacheStub{balance: 2, entries: map[string]float64{}}
	svc := newInflightReservationTestService(cache, config.InflightReservationConfig{Enabled: true, AmountUSD: 1, ReleaseGraceSeconds: 3})
	user := &domain.User{ID: 7}

	r1, err := svc.ReserveInflightBalance(context.Background(), user, nil, nil)
	require.NoError(t, err)
	r2, err := svc.ReserveInflightBalance(context.Background(), user, nil, nil)
	require.NoError(t, err)
	_, err = svc.ReserveInflightBalance(context.Background(), user, nil, nil)
	require.ErrorIs(t, err, ErrBalanceHoldInsufficientBalance)

	r1()
	r1()
	require.Equal(t, []time.Duration{3 * time.Second}, cache.released)
	r2()
	require.Empty(t, cache.entries)
}

func TestReserveInflightBalanceCapacityAndFailOpen(t *testing.T) {
	cache := &inflightReservationCacheStub{balance: 100, entries: map[string]float64{}}
	svc := newInflightReservationTestService(cache, config.InflightReservationConfig{Enabled: true, AmountUSD: 1, MaxPerUser: 1})
	_, err := svc.ReserveInflightBalance(context.Background(), &domain.User{ID: 1}, nil, nil)
	require.NoError(t, err)
	_, err = svc.ReserveInflightBalance(context.Background(), &domain.User{ID: 1}, nil, nil)
	require.ErrorIs(t, err, ErrInflightReservationLimit)

	cache.err = errors.New("redis down")
	release, err := svc.ReserveInflightBalance(context.Background(), &domain.User{ID: 2}, nil, nil)
	require.NoError(t, err, "redis failure keeps current admission")
	release()
}

func TestReserveInflightBalanceSkipsSubscriptionMode(t *testing.T) {
	cache := &inflightReservationCacheStub{balance: 0, entries: map[string]float64{}}
	svc := newInflightReservationTestService(cache, config.InflightReservationConfig{Enabled: true, AmountUSD: 1})
	group := &domain.Group{SubscriptionType: domain.SubscriptionTypeSubscription}
	_, err := svc.ReserveInflightBalance(context.Background(), &domain.User{ID: 1}, group, &domain.UserSubscription{})
	require.NoError(t, err)
	require.Zero(t, cache.reserves)
}

func TestReserveInflightBalanceConcurrent(t *testing.T) {
	cache := &inflightReservationCacheStub{balance: 5, entries: map[string]float64{}}
	svc := newInflightReservationTestService(cache, config.InflightReservationConfig{Enabled: true, AmountUSD: 1})
	var wg sync.WaitGroup
	var mu sync.Mutex
	admitted := 0
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.ReserveInflightBalance(context.Background(), &domain.User{ID: 3}, nil, nil); err == nil {
				mu.Lock()
				admitted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	require.Equal(t, 5, admitted)
}
