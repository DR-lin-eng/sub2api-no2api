package service

import (
	"context"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/google/uuid"
)

// ErrInflightReservationLimit 表示用户在途预留条目已达上限；预留状态必须有界，不能无限追加。
var ErrInflightReservationLimit = infraerrors.New(http.StatusTooManyRequests, "INFLIGHT_RESERVATION_LIMIT", "too many in-flight balance reservations")

const (
	billingInflightReservationTimeout = 2 * time.Second
	defaultInflightReservationTTL     = 10 * time.Minute
	defaultInflightReservationMax     = 256
)

// InflightReservationResult 是一次在途预留尝试的结果。
type InflightReservationResult struct {
	Allowed    bool
	AtCapacity bool
	Inflight   float64
}

// BillingInflightReservationCache 是可选的 BillingCache 能力：按用户保存有界的在途余额预留。
// 预留只用于准入，不产生扣费；真实扣费仍走 PostgreSQL 持久结算。
type BillingInflightReservationCache interface {
	ReserveInflight(ctx context.Context, userID int64, token string, amount, balance float64, ttl time.Duration, maxEntries int) (InflightReservationResult, error)
	ReleaseInflight(ctx context.Context, userID int64, token string, grace time.Duration) error
}

func noopInflightRelease() {}

// InflightReservationSettings 返回生效的在途预留配置；关闭或简易模式时 ok=false。
func (s *BillingCacheService) InflightReservationSettings() (config.InflightReservationConfig, bool) {
	if s == nil || s.cfg == nil {
		return config.InflightReservationConfig{}, false
	}
	cfg := s.cfg.Billing.InflightReservation
	return cfg, cfg.Enabled && s.cfg.RunMode != config.RunModeSimple
}

// ReserveInflightBalance 在余额模式下为本次请求登记固定金额（amount_usd）的在途预留，返回幂等释放函数。
// 默认关闭；关闭、简易/订阅模式、缓存不支持、余额或 Redis 读取失败时都不改变现有准入。
// 只有 Redis 明确判定已有在途请求且 余额 - 在途合计 < 本次预留 时才拒绝，首个请求仍按现有资格检查放行。
func (s *BillingCacheService) ReserveInflightBalance(ctx context.Context, user *User, group *Group, subscription *UserSubscription) (func(), error) {
	if s == nil || s.cfg == nil {
		return noopInflightRelease, nil
	}
	return s.ReserveInflightAmount(ctx, user, group, subscription, s.cfg.Billing.InflightReservation.AmountUSD)
}

// ReserveInflightAmount 与 ReserveInflightBalance 相同，但预留金额由调用方给出（按模型估价）。
// amount 受 max_reservation_usd 约束；amount<=0 时不预留。
func (s *BillingCacheService) ReserveInflightAmount(ctx context.Context, user *User, group *Group, subscription *UserSubscription, amount float64) (func(), error) {
	if s == nil || s.cfg == nil || user == nil {
		return noopInflightRelease, nil
	}
	cfg := s.cfg.Billing.InflightReservation
	if limit := cfg.MaxReservationUSD; limit > 0 && amount > limit {
		amount = limit
	}
	if !cfg.Enabled || amount <= 0 || math.IsNaN(amount) || math.IsInf(amount, 0) || s.cfg.RunMode == config.RunModeSimple {
		return noopInflightRelease, nil
	}
	if group != nil && group.IsSubscriptionType() && subscription != nil {
		return noopInflightRelease, nil
	}
	cache, ok := s.cache.(BillingInflightReservationCache)
	if !ok {
		return noopInflightRelease, nil
	}
	balance, err := s.GetUserBalance(ctx, user.ID)
	if err != nil {
		logger.LegacyPrintf("service.billing_cache", "Warning: inflight reservation balance read failed for user %d: %v", user.ID, err)
		return noopInflightRelease, nil
	}
	ttl := time.Duration(cfg.TTLSeconds) * time.Second
	if ttl <= 0 {
		ttl = defaultInflightReservationTTL
	}
	maxEntries := cfg.MaxPerUser
	if maxEntries <= 0 {
		maxEntries = defaultInflightReservationMax
	}
	grace := time.Duration(cfg.ReleaseGraceSeconds) * time.Second
	token := uuid.NewString()

	reserveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), billingInflightReservationTimeout)
	result, err := cache.ReserveInflight(reserveCtx, user.ID, token, amount, balance, ttl, maxEntries)
	cancel()
	if err != nil {
		logger.LegacyPrintf("service.billing_cache", "Warning: inflight reservation failed open for user %d: %v", user.ID, err)
		return noopInflightRelease, nil
	}
	if !result.Allowed {
		if result.AtCapacity {
			return noopInflightRelease, ErrInflightReservationLimit
		}
		return noopInflightRelease, ErrBalanceHoldInsufficientBalance
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), billingInflightReservationTimeout)
			defer cancel()
			if err := cache.ReleaseInflight(releaseCtx, user.ID, token, grace); err != nil {
				logger.LegacyPrintf("service.billing_cache", "Warning: inflight reservation release failed for user %d (expires by ttl): %v", user.ID, err)
			}
		})
	}, nil
}
