package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type ProxyLatencyCache interface {
	GetProxyLatencies(ctx context.Context, proxyIDs []int64) (map[int64]*domain.ProxyLatencyInfo, error)
	SetProxyLatency(ctx context.Context, proxyID int64, info *domain.ProxyLatencyInfo) error
}
