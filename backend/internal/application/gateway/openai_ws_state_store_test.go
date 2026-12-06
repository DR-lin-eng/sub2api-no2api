package gateway

import (
	"context"
	"sync"
	"testing"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

type openAIWSSharedStateValue struct {
	value     string
	expiresAt time.Time
}

type stubOpenAIWSSharedCache struct {
	stubGatewayCache

	mu        sync.Mutex
	states    map[string]openAIWSSharedStateValue
	setErr    error
	getErr    error
	deleteErr error
}

func (c *stubOpenAIWSSharedCache) SetOpenAIWSState(_ context.Context, key, value string, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.setErr != nil {
		return c.setErr
	}
	if c.states == nil {
		c.states = make(map[string]openAIWSSharedStateValue)
	}
	c.states[key] = openAIWSSharedStateValue{value: value, expiresAt: time.Now().Add(ttl)}
	return nil
}

func (c *stubOpenAIWSSharedCache) GetOpenAIWSState(_ context.Context, key string) (string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.getErr != nil {
		return "", false, c.getErr
	}
	value, ok := c.states[key]
	if !ok || time.Now().After(value.expiresAt) {
		delete(c.states, key)
		return "", false, nil
	}
	return value.value, true, nil
}

func (c *stubOpenAIWSSharedCache) DeleteOpenAIWSState(_ context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.deleteErr != nil {
		return c.deleteErr
	}
	delete(c.states, key)
	return nil
}

func TestOpenAIWSPoolScheduledCleanupPrunesEmptyRCCBindings(t *testing.T) {
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 2
	cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 2
	pool := openaiws.NewOpenAIWSConnPool(cfg)
	t.Cleanup(pool.Close)

	const accountID int64 = 73
	pool.SetClientDialerForTest(&openAIWSFakeDialer{})
	account := &domain.Account{ID: accountID, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Concurrency: 2}
	req := openaiws.OpenAIWSAcquireRequest{Account: account, WSURL: "wss://example.com/v1/responses"}
	liveLease, err := pool.Acquire(context.Background(), req)
	require.NoError(t, err)
	staleLease, err := pool.Acquire(context.Background(), req)
	require.NoError(t, err)
	liveID, staleID := liveLease.ConnID(), staleLease.ConnID()
	liveLease.Release()
	staleLease.Release()

	store := openaiws.NewOpenAIWSStateStore(nil)
	service := &OpenAIGatewayService{
		cfg:                cfg,
		openaiWSPool:       pool,
		openaiWSStateStore: store,
	}
	require.Same(t, pool, service.getOpenAIWSConnPool())

	store.BindResponseConn("resp_live", liveID, time.Hour)
	store.BindSessionConn(7, "session_live", liveID, time.Hour)
	store.BindResponseConn("resp_stale", staleID, time.Hour)
	store.BindSessionConn(7, "session_stale", staleID, time.Hour)
	pool.EvictConn(accountID, staleID)

	pool.RunBackgroundCleanupSweep(time.Now())

	gotLive, ok := store.GetResponseConn("resp_live")
	require.True(t, ok)
	require.Equal(t, liveID, gotLive)
	gotLive, ok = store.GetSessionConn(7, "session_live")
	require.True(t, ok)
	require.Equal(t, liveID, gotLive)
	_, ok = store.GetResponseConn("resp_stale")
	require.False(t, ok, "scheduled cleanup must remove RCC links to an evicted connection")
	_, ok = store.GetSessionConn(7, "session_stale")
	require.False(t, ok, "scheduled cleanup must remove session links to an evicted connection")
}
