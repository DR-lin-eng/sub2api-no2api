package ports

import (
	"context"
	"time"
)

// OpenAICodexSessionCache atomically keeps the first UUIDv7 for a virtual
// conversation. Ordinary get/set cannot preserve its creation time when two
// replicas see the conversation concurrently for the first time.
type OpenAICodexSessionCache interface {
	GetOrCreateCodexSessionID(ctx context.Context, key, candidate string, ttl time.Duration) (string, error)
}
