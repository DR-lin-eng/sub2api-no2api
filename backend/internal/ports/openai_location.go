package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// OpenAILocationOffsetRepository fixes the first offset atomically across replicas.
// A failed persistence attempt must not submit a temporary, unstable location.
type OpenAILocationOffsetRepository interface {
	GetOrCreateOpenAILocationOffset(context.Context, int64, domain.OpenAILocationOffset) (domain.OpenAILocationOffset, error)
}

// OpenAILocationCache shares one fixed ten-minute sample across replicas.
type OpenAILocationCache interface {
	GetOrCreateOpenAILocation(context.Context, string, string, time.Duration) (string, time.Duration, error)
}
