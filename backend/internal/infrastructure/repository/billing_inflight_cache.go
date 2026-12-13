package repository

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/redis/go-redis/v9"
)

// 在途预留按用户使用两个同 hash tag 的 key：
//   - ZSET billing:inflight:{uid}      member=token, score=过期毫秒
//   - HASH billing:inflight_amt:{uid}  token->金额，"__sum" 为运行合计
//
// 合计在增删时增量维护，准入判断 O(1)；过期清理每次最多处理 64 条，条目数受 max_per_user 约束。
const (
	billingInflightKeyPrefix    = "billing:inflight:"
	billingInflightAmtKeyPrefix = "billing:inflight_amt:"
	billingInflightCleanupScan  = 64
)

func billingInflightKeys(userID int64) []string {
	tag := "{" + strconv.FormatInt(userID, 10) + "}"
	return []string{billingInflightKeyPrefix + tag, billingInflightAmtKeyPrefix + tag}
}

var (
	// ARGV: now_ms, expire_ms, token, amount, balance, max_entries, key_ttl_ms, cleanup_scan
	reserveInflightScript = redis.NewScript(`
local expired = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'LIMIT', 0, tonumber(ARGV[8]))
for _, m in ipairs(expired) do
  local a = redis.call('HGET', KEYS[2], m)
  if a then
    redis.call('HDEL', KEYS[2], m)
    redis.call('HINCRBYFLOAT', KEYS[2], '__sum', -tonumber(a))
  end
  redis.call('ZREM', KEYS[1], m)
end
local count = redis.call('ZCARD', KEYS[1])
local sum = 0
if count == 0 then
  redis.call('DEL', KEYS[2])
else
  sum = tonumber(redis.call('HGET', KEYS[2], '__sum') or '0') or 0
  if sum < 0 then sum = 0 end
end
if redis.call('HEXISTS', KEYS[2], ARGV[3]) == 1 then
  return {1, tostring(sum)}
end
if count >= tonumber(ARGV[6]) then
  return {2, tostring(sum)}
end
if count > 0 and tonumber(ARGV[5]) - sum < tonumber(ARGV[4]) then
  return {0, tostring(sum)}
end
redis.call('ZADD', KEYS[1], ARGV[2], ARGV[3])
redis.call('HSET', KEYS[2], ARGV[3], ARGV[4])
local total = redis.call('HINCRBYFLOAT', KEYS[2], '__sum', ARGV[4])
redis.call('PEXPIRE', KEYS[1], ARGV[7])
redis.call('PEXPIRE', KEYS[2], ARGV[7])
return {1, tostring(total)}
`)

	// ARGV: token, release_at_ms（<=0 立即删除，否则保留到该时刻后由清理移除）
	releaseInflightScript = redis.NewScript(`
local a = redis.call('HGET', KEYS[2], ARGV[1])
if not a then
  redis.call('ZREM', KEYS[1], ARGV[1])
  return 0
end
if tonumber(ARGV[2]) > 0 then
  redis.call('ZADD', KEYS[1], 'XX', ARGV[2], ARGV[1])
  return 1
end
redis.call('HDEL', KEYS[2], ARGV[1])
redis.call('ZREM', KEYS[1], ARGV[1])
if redis.call('ZCARD', KEYS[1]) == 0 then
  redis.call('DEL', KEYS[2])
else
  redis.call('HINCRBYFLOAT', KEYS[2], '__sum', -tonumber(a))
end
return 1
`)
)

var _ ports.BillingInflightReservationCache = (*billingCache)(nil)

func (c *billingCache) ReserveInflight(ctx context.Context, userID int64, token string, amount, balance float64, ttl time.Duration, maxEntries int) (domain.InflightReservationResult, error) {
	now := time.Now()
	keyTTL := ttl + time.Minute
	res, err := reserveInflightScript.Run(ctx, c.rdb, billingInflightKeys(userID),
		now.UnixMilli(), now.Add(ttl).UnixMilli(), token,
		strconv.FormatFloat(amount, 'f', -1, 64), strconv.FormatFloat(balance, 'f', -1, 64),
		maxEntries, keyTTL.Milliseconds(), billingInflightCleanupScan,
	).Slice()
	if err != nil {
		return domain.InflightReservationResult{}, err
	}
	if len(res) != 2 {
		return domain.InflightReservationResult{}, fmt.Errorf("unexpected inflight reservation reply: %v", res)
	}
	code, _ := res[0].(int64)
	sumText, _ := res[1].(string)
	inflight, _ := strconv.ParseFloat(sumText, 64)
	return domain.InflightReservationResult{
		Allowed:    code == 1,
		AtCapacity: code == 2,
		Inflight:   inflight,
	}, nil
}

func (c *billingCache) ReleaseInflight(ctx context.Context, userID int64, token string, grace time.Duration) error {
	releaseAt := int64(0)
	if grace > 0 {
		releaseAt = time.Now().Add(grace).UnixMilli()
	}
	return releaseInflightScript.Run(ctx, c.rdb, billingInflightKeys(userID), token, releaseAt).Err()
}
