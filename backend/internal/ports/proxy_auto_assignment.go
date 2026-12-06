package ports

import (
	"context"
	"time"
)

// ProxyAutoAssignmentRepository is the narrow transactional capability used by
// the proxy pool. Keeping it separate avoids widening read-only proxy adapters.
type ProxyAutoAssignmentRepository interface {
	SelectLeastLoadedActiveProxy(ctx context.Context, now time.Time) (*int64, error)
	RebalanceActiveProxyAccounts(ctx context.Context, now time.Time) (int64, error)
}
