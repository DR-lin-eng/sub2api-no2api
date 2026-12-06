package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// OpenAISessionIDAdmissionCache is implemented by the Redis gateway cache.
// It is deliberately narrow so scheduler code does not depend on Redis types.
type OpenAISessionIDAdmissionCache interface {
	AdmitOpenAISessionID(ctx context.Context, accountID int64, sessionHash string, maxPerMinute int) (domain.OpenAISessionIDAdmissionDecision, error)
}
