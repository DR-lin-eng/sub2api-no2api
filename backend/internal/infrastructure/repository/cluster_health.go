package repository

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/cluster"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/redis/go-redis/v9"
)

type clusterHealthChecker struct {
	rdb *redis.Client
}

func NewClusterHealthChecker(rdb *redis.Client) cluster.ClusterHealthChecker {
	return &clusterHealthChecker{rdb: rdb}
}

func (c *clusterHealthChecker) RedisHealthy(ctx context.Context) bool {
	return c != nil && c.rdb != nil && c.rdb.Ping(ctx).Err() == nil
}

func (c *clusterHealthChecker) ClusterConnectionStats() domain.ClusterConnectionStats {
	if c == nil || c.rdb == nil {
		return domain.ClusterConnectionStats{}
	}
	stats := c.rdb.PoolStats()
	active := int(stats.TotalConns) - int(stats.IdleConns)
	if active < 0 {
		active = 0
	}
	return domain.ClusterConnectionStats{
		Active: active,
		Idle:   int(stats.IdleConns),
		Max:    c.rdb.Options().PoolSize,
	}
}

var _ cluster.ClusterHealthChecker = (*clusterHealthChecker)(nil)
