//go:build unit

package admin

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type proxyLatencyCacheStub struct {
	items map[int64]*domain.ProxyLatencyInfo
}

func (s *proxyLatencyCacheStub) GetProxyLatencies(_ context.Context, ids []int64) (map[int64]*domain.ProxyLatencyInfo, error) {
	out := make(map[int64]*domain.ProxyLatencyInfo, len(ids))
	for _, id := range ids {
		if info, ok := s.items[id]; ok {
			out[id] = info
		}
	}
	return out, nil
}

func (s *proxyLatencyCacheStub) SetProxyLatency(context.Context, int64, *domain.ProxyLatencyInfo) error {
	return nil
}

func TestAdminProxy_AttachProxyLatencySetsCheckedAt(t *testing.T) {
	checkedAt := time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC)
	latency := int64(85)
	svc := &adminServiceImpl{
		proxyLatencyCache: &proxyLatencyCacheStub{
			items: map[int64]*domain.ProxyLatencyInfo{
				9: {Success: true, LatencyMs: &latency, IPAddress: "203.0.113.9", Region: "Tokyo", UpdatedAt: checkedAt},
			},
		},
	}
	proxies := []domain.ProxyWithAccountCount{{Proxy: domain.Proxy{ID: 9}}}
	svc.attachProxyLatency(context.Background(), proxies)
	require.NotNil(t, proxies[0].LatencyCheckedAt)
	require.True(t, proxies[0].LatencyCheckedAt.Equal(checkedAt))
	require.Equal(t, "203.0.113.9", proxies[0].IPAddress)
	require.Equal(t, "Tokyo", proxies[0].Region)
}
