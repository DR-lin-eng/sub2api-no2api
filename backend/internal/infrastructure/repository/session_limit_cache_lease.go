package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/redis/go-redis/v9"
)

// 失败释放租约：session_limit_lease:account:{accountID} HASH(field=sessionUUID, value=leaseToken)。
// 只有新建会话的请求持有 token；任何后续注册/刷新都会 HDEL 该字段，使创建者失去释放权。
const (
	sessionLimitLeaseKeyPrefix   = "session_limit_lease:account:"
	sessionLimitLeaseCleanupScan = 64
)

var _ service.SessionLimitLeaseCache = (*sessionLimitCache)(nil)

var (
	// KEYS[1] = session_limit:account:{id}; KEYS[2] = session_limit_lease:account:{id}
	// ARGV[1] = maxSessions; ARGV[2] = idleTimeout 秒; ARGV[3] = sessionUUID; ARGV[4] = leaseToken; ARGV[5] = 清理上限
	// 返回: 0 拒绝, 1 已存在（租约撤销）, 2 新建并记录租约
	registerSessionLeaseScript = redis.NewScript(`
		redis.replicate_commands()
		local key = KEYS[1]
		local leaseKey = KEYS[2]
		local maxSessions = tonumber(ARGV[1])
		local idleTimeout = tonumber(ARGV[2])
		local sessionUUID = ARGV[3]
		local token = ARGV[4]
		local cleanup = tonumber(ARGV[5])

		local timeResult = redis.call('TIME')
		local now = tonumber(timeResult[1])
		local expireBefore = now - idleTimeout

		local expired = redis.call('ZRANGEBYSCORE', key, '-inf', expireBefore, 'LIMIT', 0, cleanup)
		if #expired > 0 then
			redis.call('HDEL', leaseKey, unpack(expired))
		end
		redis.call('ZREMRANGEBYSCORE', key, '-inf', expireBefore)

		if redis.call('ZSCORE', key, sessionUUID) ~= false then
			redis.call('ZADD', key, now, sessionUUID)
			redis.call('EXPIRE', key, idleTimeout + 60)
			redis.call('HDEL', leaseKey, sessionUUID)
			return 1
		end

		if redis.call('ZCARD', key) < maxSessions then
			redis.call('ZADD', key, now, sessionUUID)
			redis.call('EXPIRE', key, idleTimeout + 60)
			redis.call('HSET', leaseKey, sessionUUID, token)
			redis.call('EXPIRE', leaseKey, idleTimeout + 60)
			return 2
		end
		return 0
	`)

	// KEYS[1] = session_limit:account:{id}; KEYS[2] = session_limit_lease:account:{id}
	// ARGV[1] = sessionUUID; ARGV[2] = leaseToken
	releaseSessionLeaseScript = redis.NewScript(`
		if redis.call('HGET', KEYS[2], ARGV[1]) == ARGV[2] then
			redis.call('HDEL', KEYS[2], ARGV[1])
			redis.call('ZREM', KEYS[1], ARGV[1])
			return 1
		end
		return 0
	`)
)

func sessionLimitLeaseKey(accountID int64) string {
	return fmt.Sprintf("%s%d", sessionLimitLeaseKeyPrefix, accountID)
}

// RegisterSessionLease 注册会话并在新建时记录释放租约。
func (c *sessionLimitCache) RegisterSessionLease(ctx context.Context, accountID int64, sessionUUID string, maxSessions int, idleTimeout time.Duration, leaseToken string) (bool, bool, error) {
	if sessionUUID == "" || maxSessions <= 0 {
		return true, false, nil
	}
	if leaseToken == "" {
		allowed, err := c.RegisterSession(ctx, accountID, sessionUUID, maxSessions, idleTimeout)
		return allowed, false, err
	}
	idleTimeoutSeconds := int(idleTimeout.Seconds())
	if idleTimeoutSeconds <= 0 {
		idleTimeoutSeconds = int(c.defaultIdleTimeout.Seconds())
	}
	result, err := registerSessionLeaseScript.Run(ctx, c.rdb,
		[]string{sessionLimitKey(accountID), sessionLimitLeaseKey(accountID)},
		maxSessions, idleTimeoutSeconds, sessionUUID, leaseToken, sessionLimitLeaseCleanupScan,
	).Int()
	if err != nil {
		return true, false, err
	}
	return result > 0, result == 2, nil
}

// ReleaseSessionLease compare-and-delete：仅租约仍属于 leaseToken 时删除会话。
func (c *sessionLimitCache) ReleaseSessionLease(ctx context.Context, accountID int64, sessionUUID string, leaseToken string) (bool, error) {
	if sessionUUID == "" || leaseToken == "" {
		return false, nil
	}
	result, err := releaseSessionLeaseScript.Run(ctx, c.rdb,
		[]string{sessionLimitKey(accountID), sessionLimitLeaseKey(accountID)},
		sessionUUID, leaseToken,
	).Int()
	if err != nil {
		return false, err
	}
	return result == 1, nil
}
