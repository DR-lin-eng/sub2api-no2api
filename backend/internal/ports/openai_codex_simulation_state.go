package ports

import (
	"context"
	"time"
)

// OpenAIWSAtomicGenerationCache is an optional Redis capability used for
// idempotent Compact window advancement. Keeping it separate from
// OpenAIWSSharedStateCache preserves compatibility with lightweight test and
// fallback caches that only implement get/set/delete.
type OpenAIWSAtomicGenerationCache interface {
	AdvanceOpenAIWSGeneration(ctx context.Context, key string, expected, next uint64, ttl time.Duration) (uint64, error)
}
