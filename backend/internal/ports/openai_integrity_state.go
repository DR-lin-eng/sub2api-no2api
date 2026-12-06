package ports

import (
	"context"
	"time"
)

// OpenAIIntegrityStateCache is authoritative when supplied. CAS must be atomic
// across replicas; a read followed by an unconditional SET is insufficient.
type OpenAIIntegrityStateCache interface {
	GetOpenAIIntegrityState(context.Context, string) (string, bool, error)
	CompareAndSwapOpenAIIntegrityState(context.Context, string, string, string, time.Duration) (bool, error)
}
