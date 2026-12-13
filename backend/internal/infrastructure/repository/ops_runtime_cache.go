package repository

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const opsScheduledReportLastRunKeyPrefix = "ops:scheduled_reports:last_run:"

type opsRuntimeCache struct {
	rdb *redis.Client
}

func NewOpsRuntimeCache(rdb *redis.Client) *opsRuntimeCache {
	if rdb == nil {
		return nil
	}
	return &opsRuntimeCache{rdb: rdb}
}

// Do not prepend the generic leader key prefix. Existing installations
// coordinate Ops jobs using the exact names supplied by the application.
func (c *opsRuntimeCache) TryAcquireLeaderLock(ctx context.Context, key, owner string, ttl time.Duration) (bool, error) {
	return c.rdb.SetNX(ctx, key, owner, ttl).Result()
}

func (c *opsRuntimeCache) ReleaseLeaderLock(ctx context.Context, key, owner string) error {
	return leaderLockReleaseScript.Run(ctx, c.rdb, []string{key}, owner).Err()
}

func (c *opsRuntimeCache) Ping(ctx context.Context) error {
	return c.rdb.Ping(ctx).Err()
}

func (c *opsRuntimeCache) PoolStats() (total, idle int, ok bool) {
	stats := c.rdb.PoolStats()
	if stats == nil {
		return 0, 0, false
	}
	return int(stats.TotalConns), int(stats.IdleConns), true
}

func (c *opsRuntimeCache) LastReportRun(ctx context.Context, kind string) (time.Time, error) {
	value, err := c.rdb.Get(ctx, opsScheduledReportLastRunKeyPrefix+kind).Result()
	if err != nil {
		return time.Time{}, err
	}
	sec, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || sec <= 0 {
		return time.Time{}, err
	}
	return time.Unix(sec, 0).UTC(), nil
}

func (c *opsRuntimeCache) SaveLastReportRun(ctx context.Context, kind string, at time.Time) error {
	return c.rdb.Set(ctx, opsScheduledReportLastRunKeyPrefix+kind, at.Unix(), 14*24*time.Hour).Err()
}
