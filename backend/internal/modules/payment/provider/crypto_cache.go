package provider

import (
	"context"
	"errors"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// Providers are reconstructed from encrypted configuration on each lookup.
// Share only short-lived, immutable upstream data across those instances.
// The caller supplies a bounded key (never a raw credential) and a deadline.
// Payment decisions and balances are deliberately never cached.
type cryptoFetchCache[T any] struct {
	mu      sync.Mutex
	entries map[string]cryptoCacheEntry[T]
	group   singleflight.Group
}

type cryptoCacheEntry[T any] struct {
	value   *T
	err     error
	expires time.Time
}

func (c *cryptoFetchCache[T]) fetch(ctx context.Context, key string, ttl, timeout time.Duration, load func(context.Context) (*T, error)) (*T, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil {
		return load(ctx)
	}
	ch := c.group.DoChan(key, func() (any, error) {
		c.mu.Lock()
		entry, found := c.entries[key]
		c.mu.Unlock()
		if found && time.Now().Before(entry.expires) {
			return entry.value, entry.err
		}
		// One browser closing must not cancel a refresh for all other checkouts.
		fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
		defer cancel()
		value, err := load(fetchCtx)
		if err != nil {
			ttl = 5 * time.Second
		}
		now := time.Now()
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.entries == nil {
			c.entries = make(map[string]cryptoCacheEntry[T])
		}
		const maxEntries = 64
		if len(c.entries) >= maxEntries {
			var oldest string
			var oldestAt time.Time
			for k, e := range c.entries {
				if !now.Before(e.expires) {
					delete(c.entries, k)
					continue
				}
				if oldestAt.IsZero() || e.expires.Before(oldestAt) {
					oldest, oldestAt = k, e.expires
				}
			}
			if len(c.entries) >= maxEntries {
				delete(c.entries, oldest)
			}
		}
		c.entries[key] = cryptoCacheEntry[T]{value: value, err: err, expires: now.Add(ttl)}
		return value, err
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-ch:
		if result.Err != nil {
			return nil, result.Err
		}
		value, ok := result.Val.(*T)
		if !ok || value == nil {
			return nil, errors.New("invalid payment cache entry")
		}
		return value, nil
	}
}
