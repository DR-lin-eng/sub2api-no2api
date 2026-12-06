package ports

import (
	"context"
	"crypto/sha256"
)

// APIKeyAuthBloomCache shares an append-only membership filter between nodes.
// Unknown/unavailable state must return an error, never a definitive negative.
type APIKeyAuthBloomCache interface {
	MayContainAuthKey(context.Context, [sha256.Size]byte) (bool, error)
	RegisterAuthKey(context.Context, string) error
	InitializeAuthKeyBloom(context.Context, func(context.Context, func([][sha256.Size]byte) error) error) error
}

// APIKeyAuthBloomRepository registers credentials before making them visible.
// The scan must include every non-deleted key, including disabled/expired keys.
type APIKeyAuthBloomRepository interface {
	SetAuthKeyBloomCache(APIKeyAuthBloomCache)
	WalkAuthKeyDigests(context.Context, func([][sha256.Size]byte) error) error
}
