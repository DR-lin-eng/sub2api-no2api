package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type ProxyHealthRepository interface {
	ListDueProxyHealthChecks(ctx context.Context, cutoff, now time.Time, limit int) ([]domain.Proxy, error)
	RecordProxyHealthCheck(ctx context.Context, proxyID int64, checkedAt time.Time, success bool, message string, failureThreshold int) (deactivated bool, err error)
	RebalanceActiveProxyAccounts(ctx context.Context, now time.Time) (int64, error)
}
