package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// BillingInflightReservationCache 是可选的 BillingCache 能力：按用户保存有界的在途余额预留。
// 预留只用于准入，不产生扣费；真实扣费仍走 PostgreSQL 持久结算。
type BillingInflightReservationCache interface {
	ReserveInflight(ctx context.Context, userID int64, token string, amount, balance float64, ttl time.Duration, maxEntries int) (domain.InflightReservationResult, error)
	ReleaseInflight(ctx context.Context, userID int64, token string, grace time.Duration) error
}
