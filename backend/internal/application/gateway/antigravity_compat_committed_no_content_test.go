//go:build unit

package gateway

import (
	"context"
	"errors"
	"testing"
	"time"

	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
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

func TestReleaseStickySessionAfterCommittedNoContent(t *testing.T) {
	ctx := context.Background()
	groupID := int64(10)
	committed := antigravityupstream.NewAntigravityCompatCommittedNoContentError("empty Antigravity compatibility stream after keepalive", nil)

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
		err := antigravityupstream.NewAntigravityCompatCommittedNoContentError("stream read error", cause)
		require.ErrorIs(t, err, cause)
		require.Equal(t, "stream read error: connection reset", err.Error())
	})
}
