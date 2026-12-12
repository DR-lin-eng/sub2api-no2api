// Package cachelimit bounds admission to TTL caches without scanning on misses.
package cachelimit

import (
	"sync"
	"time"

	gocache "github.com/patrickmn/go-cache"
)

// Window tracks at most capacity insertions in FIFO order. Use one per cache
// and route all inserts through it. Lookups and explicit deletes stay native.
// Expiry and explicit invalidation leave cheap, harmless tombstones in the ring.
type Window struct {
	mu      sync.Mutex
	keys    []string
	present map[string]struct{}
	next    int
}

func (w *Window) Set(cache *gocache.Cache, capacity int, key string, value any, ttl time.Duration) {
	if cache == nil || capacity < 1 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.present == nil {
		w.present = make(map[string]struct{})
	}
	if _, exists := w.present[key]; exists {
		cache.Set(key, value, ttl)
		return
	}
	if len(w.keys) < capacity {
		w.keys = append(w.keys, key)
	} else {
		previous := w.keys[w.next]
		cache.Delete(previous)
		delete(w.present, previous)
		w.keys[w.next] = key
		w.next = (w.next + 1) % capacity
	}
	w.present[key] = struct{}{}
	cache.Set(key, value, ttl)
}
