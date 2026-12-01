//go:build unit

package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

type casStickyCache struct {
	bindings map[string]int64
	calls    int
}

func (c *casStickyCache) GetSessionAccountID(_ context.Context, _ int64, h string) (int64, error) {
	if id, ok := c.bindings[h]; ok {
		return id, nil
	}
	return 0, ErrStickySessionNotFound
}
func (c *casStickyCache) SetSessionAccountID(_ context.Context, _ int64, h string, id int64, _ time.Duration) error {
	c.bindings[h] = id
	return nil
}
func (c *casStickyCache) RefreshSessionTTL(context.Context, int64, string, time.Duration) error {
	return nil
}
func (c *casStickyCache) DeleteSessionAccountID(_ context.Context, _ int64, h string) error {
	delete(c.bindings, h)
	return nil
}
func (c *casStickyCache) DeleteSessionAccountIDIfBound(_ context.Context, _ int64, h string, id int64) (bool, error) {
	c.calls++
	if c.bindings[h] != id {
		return false, nil
	}
	delete(c.bindings, h)
	return true, nil
}

func runCompatStreamToEnd(t *testing.T, keepaliveInterval, maxWait, closeAfter time.Duration) error {
	t.Helper()
	svc := newAntigravityCompatService(config.GatewayConfig{
		MaxLineSize: defaultMaxLineSize, StreamDataIntervalTimeout: 30, StreamKeepaliveInterval: 0,
	}, nil)
	c, _ := newAntigravityCompatContext(http.MethodPost, "/v1/responses", nil)
	reader, pipeWriter := io.Pipe()
	defer func() { _ = reader.Close() }()
	resp := &http.Response{StatusCode: http.StatusOK, Body: reader}
	done := make(chan error, 1)
	go func() {
		_, err := svc.handleAntigravityCompatStreamWithKeepaliveInterval(
			c, resp, time.Now(), "gemini-4-hydrogen-high",
			newAntigravityResponsesStreamAdapter("gemini-4-hydrogen-high"), "test", keepaliveInterval, maxWait,
		)
		done <- err
	}()
	time.Sleep(closeAfter)
	_ = pipeWriter.Close()
	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("compat stream handler did not return")
		return nil
	}
}

func TestAntigravityCompatEmptyStreamAfterKeepaliveIsCommittedNoContent(t *testing.T) {
	err := runCompatStreamToEnd(t, 10*time.Millisecond, time.Second, 50*time.Millisecond)
	require.True(t, IsAntigravityCompatCommittedNoContent(err), "got %v", err)
}

func TestAntigravityCompatPreContentTimeoutAfterKeepaliveIsCommittedNoContent(t *testing.T) {
	err := runCompatStreamToEnd(t, 10*time.Millisecond, 40*time.Millisecond, 200*time.Millisecond)
	require.ErrorContains(t, err, "pre-content stream timeout")
	require.True(t, IsAntigravityCompatCommittedNoContent(err), "got %v", err)
}

func TestAntigravityCompatEmptyStreamBeforeKeepaliveStaysFailover(t *testing.T) {
	err := runCompatStreamToEnd(t, time.Second, 2*time.Second, 10*time.Millisecond)
	var failoverErr *UpstreamFailoverError
	require.True(t, errors.As(err, &failoverErr), "got %v", err)
	require.False(t, IsAntigravityCompatCommittedNoContent(err))
}

func TestReleaseStickySessionAfterCommittedNoContent(t *testing.T) {
	ctx := context.Background()
	groupID := int64(10)
	committed := newAntigravityCompatCommittedNoContentError("empty Antigravity compatibility stream after keepalive", nil)

	t.Run("unbinds only the failed account", func(t *testing.T) {
		cache := &casStickyCache{bindings: map[string]int64{"sess": 5}}
		require.True(t, (&GatewayService{cache: cache}).ReleaseStickySessionAfterCommittedNoContent(ctx, &groupID, "sess", 5, committed))
		require.NotContains(t, cache.bindings, "sess")
	})
	t.Run("keeps a binding that moved to another account", func(t *testing.T) {
		cache := &casStickyCache{bindings: map[string]int64{"sess": 6}}
		require.False(t, (&GatewayService{cache: cache}).ReleaseStickySessionAfterCommittedNoContent(ctx, &groupID, "sess", 5, committed))
		require.Equal(t, int64(6), cache.bindings["sess"])
	})
	t.Run("ignores other errors and empty hash", func(t *testing.T) {
		cache := &casStickyCache{bindings: map[string]int64{"sess": 5}}
		svc := &GatewayService{cache: cache}
		require.False(t, svc.ReleaseStickySessionAfterCommittedNoContent(ctx, &groupID, "sess", 5, errors.New("stream data interval timeout")))
		require.False(t, svc.ReleaseStickySessionAfterCommittedNoContent(ctx, &groupID, "", 5, committed))
		require.Zero(t, cache.calls)
		require.Equal(t, int64(5), cache.bindings["sess"])
	})
	t.Run("read error keeps cause", func(t *testing.T) {
		cause := errors.New("connection reset")
		err := newAntigravityCompatCommittedNoContentError("stream read error", cause)
		require.ErrorIs(t, err, cause)
		require.Equal(t, "stream read error: connection reset", err.Error())
	})
}
