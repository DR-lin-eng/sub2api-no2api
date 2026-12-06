package ports

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// InvalidAuthEdgeBlocker receives newly triggered local blocks without delaying the request path.
type InvalidAuthEdgeBlocker interface {
	EnqueueBlock(clientKey string, expiresAt time.Time) bool
	Health() domain.InvalidAuthEdgeHealth
	Stop()
}
