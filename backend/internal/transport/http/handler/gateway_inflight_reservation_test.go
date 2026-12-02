//go:build unit

package handler

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

type inflightReserveCacheStub struct {
	service.BillingCache
	mu      sync.Mutex
	balance float64
	entries map[string]float64
}

func (m *inflightReserveCacheStub) GetUserBalance(context.Context, int64) (float64, error) {
	return m.balance, nil
}

func (m *inflightReserveCacheStub) InvalidateUserBalance(context.Context, int64) error { return nil }

func (m *inflightReserveCacheStub) ReserveInflight(_ context.Context, _ int64, token string, amount, balance float64, _ time.Duration, _ int) (service.InflightReservationResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sum := 0.0
	for _, v := range m.entries {
		sum += v
	}
	if len(m.entries) > 0 && balance-sum < amount {
		return service.InflightReservationResult{Inflight: sum}, nil
	}
	m.entries[token] = amount
	return service.InflightReservationResult{Allowed: true, Inflight: sum + amount}, nil
}

func (m *inflightReserveCacheStub) ReleaseInflight(_ context.Context, _ int64, token string, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, token)
	return nil
}

func (m *inflightReserveCacheStub) amounts() []float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]float64, 0, len(m.entries))
	for _, v := range m.entries {
		out = append(out, v)
	}
	return out
}

func TestOpenAIResponsesWebSocketReleasesFirstReservationBeforeNextTurn(t *testing.T) {
	for _, mode := range []string{service.OpenAIWSIngressModePassthrough, service.OpenAIWSIngressModeCtxPool} {
		t.Run(mode, func(t *testing.T) {
			cache := &inflightReserveCacheStub{balance: 10, entries: make(map[string]float64)}
			runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
				firstPayload:     `{"type":"response.create","model":"gpt-5.4","stream":false}`,
				secondPayload:    `{"type":"response.create","model":"gpt-5.4","stream":false}`,
				ingressMode:      mode,
				reservationCache: cache,
				userRepo:         &userHandlerRepoStub{},
				afterFirstUpstreamRequest: func(*service.ChannelService) error {
					if len(cache.amounts()) != 1 {
						return errors.New("the first request must hold a balance reservation")
					}
					return nil
				},
				afterFirstDownstream: func() {
					require.Eventually(t, func() bool { return len(cache.amounts()) == 0 }, time.Second, 10*time.Millisecond,
						"the reservation must be released while the websocket waits for its next turn")
				},
			})
		})
	}
}

type inflightEstimatorStub struct {
	amount float64
	priced bool
	calls  int
	last   service.InflightEstimateRequest
}

func (e *inflightEstimatorStub) EstimateInflightReservation(_ context.Context, _ *service.APIKey, req service.InflightEstimateRequest) (float64, bool) {
	e.calls++
	e.last = req
	return e.amount, e.priced
}

func newInflightReserveTestBilling(cache *inflightReserveCacheStub, cfg config.InflightReservationConfig) *service.BillingCacheService {
	return service.NewBillingCacheService(cache, nil, nil, nil, nil, nil, &config.Config{Billing: config.BillingConfig{InflightReservation: cfg}}, nil)
}

func TestRequestMaxOutputTokens(t *testing.T) {
	require.Equal(t, 10, requestMaxOutputTokens([]byte(`{"max_tokens":10}`)))
	require.Equal(t, 20, requestMaxOutputTokens([]byte(`{"max_completion_tokens":20}`)))
	require.Equal(t, 30, requestMaxOutputTokens([]byte(`{"max_output_tokens":30}`)))
	require.Equal(t, 40, requestMaxOutputTokens([]byte(`{"generationConfig":{"maxOutputTokens":40}}`)))
	require.Zero(t, requestMaxOutputTokens([]byte(`{"max_tokens":"10"}`)))
	require.Zero(t, requestMaxOutputTokens(nil))
}

func TestReserveInflightBalanceModes(t *testing.T) {
	apiKey := &service.APIKey{User: &service.User{ID: 1}}
	body := []byte(`{"model":"m","max_tokens":64}`)
	ctx := context.Background()

	t.Run("disabled never estimates", func(t *testing.T) {
		cache := &inflightReserveCacheStub{balance: 10, entries: map[string]float64{}}
		est := &inflightEstimatorStub{amount: 1, priced: true}
		release, err := reserveInflightBalance(ctx, newInflightReserveTestBilling(cache, config.InflightReservationConfig{Mode: config.InflightReservationModeModel}), est, apiKey, nil, tokenInflightEstimate("m", body))
		require.NoError(t, err)
		release()
		require.Zero(t, est.calls)
		require.Empty(t, cache.amounts())
	})

	t.Run("fixed mode keeps amount_usd", func(t *testing.T) {
		cache := &inflightReserveCacheStub{balance: 10, entries: map[string]float64{}}
		est := &inflightEstimatorStub{amount: 5, priced: true}
		release, err := reserveInflightBalance(ctx, newInflightReserveTestBilling(cache, config.InflightReservationConfig{Enabled: true, AmountUSD: 1}), est, apiKey, nil, tokenInflightEstimate("m", body))
		require.NoError(t, err)
		require.Zero(t, est.calls)
		require.Equal(t, []float64{1}, cache.amounts())
		release()
		require.Empty(t, cache.amounts())
	})

	t.Run("model mode reserves the estimate and rejects overdraft", func(t *testing.T) {
		cache := &inflightReserveCacheStub{balance: 10, entries: map[string]float64{}}
		est := &inflightEstimatorStub{amount: 6, priced: true}
		billing := newInflightReserveTestBilling(cache, config.InflightReservationConfig{Enabled: true, Mode: config.InflightReservationModeModel})
		release, err := reserveInflightBalance(ctx, billing, est, apiKey, nil, tokenInflightEstimate("m", body))
		require.NoError(t, err)
		require.Equal(t, []float64{6}, cache.amounts())
		require.Equal(t, service.InflightEstimateRequest{Model: "m", BodyBytes: len(body), MaxTokens: 64}, est.last)

		_, err = reserveInflightBalance(ctx, billing, est, apiKey, nil, tokenInflightEstimate("m", body))
		require.ErrorIs(t, err, service.ErrBalanceHoldInsufficientBalance)
		release()
		release()
		require.Empty(t, cache.amounts())
	})

	t.Run("unpriced falls back to amount_usd, then fail-open or fail-closed", func(t *testing.T) {
		cache := &inflightReserveCacheStub{balance: 10, entries: map[string]float64{}}
		est := &inflightEstimatorStub{}
		cfg := config.InflightReservationConfig{Enabled: true, Mode: config.InflightReservationModeModel, AmountUSD: 2}
		_, err := reserveInflightBalance(ctx, newInflightReserveTestBilling(cache, cfg), est, apiKey, nil, tokenInflightEstimate("m", body))
		require.NoError(t, err)
		require.Equal(t, []float64{2}, cache.amounts())

		cache = &inflightReserveCacheStub{balance: 10, entries: map[string]float64{}}
		cfg.AmountUSD = 0
		_, err = reserveInflightBalance(ctx, newInflightReserveTestBilling(cache, cfg), est, apiKey, nil, tokenInflightEstimate("m", body))
		require.NoError(t, err)
		require.Empty(t, cache.amounts())

		cfg.FailClosedOnUnpriced = true
		_, err = reserveInflightBalance(ctx, newInflightReserveTestBilling(cache, cfg), est, apiKey, nil, tokenInflightEstimate("m", body))
		require.ErrorIs(t, err, service.ErrBalanceHoldInsufficientBalance)
	})

	t.Run("unmetered request is not reserved", func(t *testing.T) {
		cache := &inflightReserveCacheStub{balance: 10, entries: map[string]float64{}}
		est := &inflightEstimatorStub{priced: true}
		cfg := config.InflightReservationConfig{Enabled: true, Mode: config.InflightReservationModeModel, AmountUSD: 2, FailClosedOnUnpriced: true}
		_, err := reserveInflightBalance(ctx, newInflightReserveTestBilling(cache, cfg), est, apiKey, nil, grokMediaInflightEstimate(service.GrokMediaEndpointVideoStatus, "v", service.GrokMediaRequestInfo{}, 0))
		require.NoError(t, err)
		require.Empty(t, cache.amounts())
		require.Empty(t, est.last.Model)
	})

	t.Run("subscription mode skips", func(t *testing.T) {
		cache := &inflightReserveCacheStub{balance: 0, entries: map[string]float64{}}
		est := &inflightEstimatorStub{amount: 1, priced: true}
		key := &service.APIKey{User: &service.User{ID: 1}, Group: &service.Group{SubscriptionType: service.SubscriptionTypeSubscription}}
		_, err := reserveInflightBalance(ctx, newInflightReserveTestBilling(cache, config.InflightReservationConfig{Enabled: true, Mode: config.InflightReservationModeModel}), est, key, &service.UserSubscription{}, tokenInflightEstimate("m", body))
		require.NoError(t, err)
		require.Zero(t, est.calls)
	})
}

func TestGrokMediaInflightEstimate(t *testing.T) {
	info := service.GrokMediaRequestInfo{N: 2, Resolution: "720p", DurationSeconds: 8}
	img := grokMediaInflightEstimate(service.GrokMediaEndpointImagesGenerations, "img", info, 12)()
	require.Equal(t, service.InflightEstimateRequest{Model: "img", BodyBytes: 12, Kind: service.InflightEstimateImage, Units: 2}, img)
	vid := grokMediaInflightEstimate(service.GrokMediaEndpointVideosGenerations, "vid", info, 12)()
	require.Equal(t, service.InflightEstimateRequest{Model: "vid", BodyBytes: 12, Kind: service.InflightEstimateVideo, Units: 1, VideoResolution: "720p", VideoDurationSeconds: 8}, vid)
}
