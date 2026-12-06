//go:build unit

package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type stickyCASStubCache struct {
	stubGatewayCache
	casCalled bool
	current   int64
}

func (c *stickyCASStubCache) CompareAndSetSessionAccountID(_ context.Context, _ int64, _ string, accountID int64, failedOver []int64, _ time.Duration) (bool, error) {
	c.casCalled = true
	if c.current == 0 || c.current == accountID {
		c.current = accountID
		return true, nil
	}
	for _, f := range failedOver {
		if f == c.current {
			c.current = accountID
			return true, nil
		}
	}
	return false, nil
}

func TestGatewayService_BindStickySessionUnlessRebound(t *testing.T) {
	groupID := int64(5)
	cache := &stickyCASStubCache{current: 300}
	svc := &GatewayService{cache: cache}

	// Rebound to 300 by another request -> does not overwrite with 100.
	require.NoError(t, svc.BindStickySessionUnlessRebound(context.Background(), &groupID, "sess", 100, []int64{99}))
	require.True(t, cache.casCalled)
	require.Equal(t, int64(300), cache.current)

	// Failed over from 300 -> updates to 400.
	require.NoError(t, svc.BindStickySessionUnlessRebound(context.Background(), &groupID, "sess", 400, []int64{300}))
	require.Equal(t, int64(400), cache.current)
}
