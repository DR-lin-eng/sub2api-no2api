package repository

import (
	"container/heap"
	"strings"
	"sync/atomic"
	"time"

	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/cespare/xxhash/v2"
)

// Only misses take the striped construction lock. A competing call must
// acquire its own reference, even when it shares an existing transport.
func (s *httpUpstreamService) buildPooledClient(key, isolation, routeKey, poolKey string, route platformegress.Route, mark, enforce bool, build func() (*upstreamClientEntry, error)) (*upstreamClientEntry, error) {
	var retired retiredClients
	defer retired.close()
	stripe := &s.buildLocks[xxhash.Sum64String(key)%uint64(len(s.buildLocks))]
	stripe.Lock()
	defer stripe.Unlock()
	s.mu.RLock()
	current := s.clients[key]
	if s.shouldReuseEntry(current, isolation, routeKey, poolKey) {
		current.acquire(mark)
		s.mu.RUnlock()
		return current, nil
	}
	s.mu.RUnlock()

	candidate, err := build()
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	// Check again at publication. Other routes may have evicted this account
	// during construction, and unrelated clients may now occupy every slot.
	if entry := s.clients[key]; entry != nil {
		if s.shouldReuseEntry(entry, isolation, routeKey, poolKey) {
			retired.add(candidate)
			entry.acquire(mark)
			return entry, nil
		}
		s.detachClientLocked(key, entry, &retired)
	}
	if !s.reserveClientSlotLocked(time.Now(), &retired) {
		if enforce {
			retired.add(candidate)
			return nil, errUpstreamClientLimitReached
		}
		// Unbounded test/maintenance callers can use an uncached candidate.
		candidate.acquire(mark)
		return candidate, nil
	}
	s.evictStaleAccountRoutesLocked(candidate.accountID, candidate.virtualClientKey, route, &retired)
	candidate.acquire(mark)
	s.storeClientLocked(key, candidate)
	return candidate, nil
}

func (entry *upstreamClientEntry) acquire(mark bool) {
	atomic.StoreInt64(&entry.lastUsed, time.Now().UnixNano())
	if mark {
		atomic.AddInt64(&entry.inFlight, 1)
	}
}

// The common case retires at most one transport and needs no slice allocation.
type retiredClients struct {
	first *upstreamClientEntry
	more  []*upstreamClientEntry
}

func (r *retiredClients) add(e *upstreamClientEntry) {
	if r.first == nil {
		r.first = e
		return
	}
	r.more = append(r.more, e)
}

func (r *retiredClients) close() {
	if r.first != nil {
		r.first.closeIdle()
	}
	for _, e := range r.more {
		e.closeIdle()
	}
}

func (entry *upstreamClientEntry) closeIdle() {
	if entry.client != nil {
		entry.client.CloseIdleConnections()
	}
	if c := entry.experimentalReqClient; c != nil && c.GetClient() != nil {
		c.GetClient().CloseIdleConnections()
	}
}

func (s *httpUpstreamService) detachClientLocked(key string, entry *upstreamClientEntry, retired *retiredClients) {
	heap.Remove(&s.clientAge, entry.heapIndex)
	delete(s.clients, key)
	s.removeClientIndexLocked(key, entry)
	retired.add(entry)
}

func (s *httpUpstreamService) storeClientLocked(key string, entry *upstreamClientEntry) {
	entry.cacheKey = key
	entry.observedUse = atomic.LoadInt64(&entry.lastUsed)
	heap.Push(&s.clientAge, entry)
	s.clients[key] = entry
	if entry.accountID > 0 {
		if s.accountClients == nil {
			s.accountClients = make(map[int64]map[string]struct{})
		}
		if s.accountClients[entry.accountID] == nil {
			s.accountClients[entry.accountID] = make(map[string]struct{})
		}
		s.accountClients[entry.accountID][key] = struct{}{}
	}
	if virtual := strings.TrimSpace(entry.virtualClientKey); virtual != "" {
		if s.virtualClients == nil {
			s.virtualClients = make(map[string]map[string]struct{})
		}
		if s.virtualClients[virtual] == nil {
			s.virtualClients[virtual] = make(map[string]struct{})
		}
		s.virtualClients[virtual][key] = struct{}{}
	}
}

func (s *httpUpstreamService) removeClientIndexLocked(key string, entry *upstreamClientEntry) {
	if entry.accountID > 0 {
		delete(s.accountClients[entry.accountID], key)
		if len(s.accountClients[entry.accountID]) == 0 {
			delete(s.accountClients, entry.accountID)
		}
	}
	if virtual := strings.TrimSpace(entry.virtualClientKey); virtual != "" {
		delete(s.virtualClients[virtual], key)
		if len(s.virtualClients[virtual]) == 0 {
			delete(s.virtualClients, virtual)
		}
	}
}

// evictStaleAccountRoutesLocked examines only the client's account or virtual
// client index. Traditional proxy pools remain cached across route changes.
func (s *httpUpstreamService) evictStaleAccountRoutesLocked(accountID int64, virtualClientKey string, route platformegress.Route, retired *retiredClients) {
	routeKey := route.CacheKey()
	virtualClientKey = strings.TrimSpace(virtualClientKey)
	if (accountID <= 0 && virtualClientKey == "") || strings.TrimSpace(routeKey) == "" {
		return
	}
	clientKeys := s.accountClients[accountID]
	if virtualClientKey != "" {
		clientKeys = s.virtualClients[virtualClientKey]
	}
	for key := range clientKeys {
		entry := s.clients[key]
		if entry == nil || entry.routeKey == routeKey {
			continue
		}
		if route.Mode != platformegress.ModeIPv6Pool && entry.routeMode != platformegress.ModeIPv6Pool {
			continue
		}
		s.detachClientLocked(key, entry, retired)
	}
}

// Hits only advance lastUsed. The heap keeps a lower bound so the next
// eviction only repairs entries that actually reach the front of the queue.
type clientAgeHeap []*upstreamClientEntry

func (h clientAgeHeap) Len() int           { return len(h) }
func (h clientAgeHeap) Less(i, j int) bool { return h[i].observedUse < h[j].observedUse }
func (h clientAgeHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].heapIndex, h[j].heapIndex = i, j
}
func (h *clientAgeHeap) Push(v any) {
	e, ok := v.(*upstreamClientEntry)
	if !ok || e == nil {
		panic("clientAgeHeap requires a non-nil *upstreamClientEntry")
	}
	e.heapIndex = len(*h)
	*h = append(*h, e)
}
func (h *clientAgeHeap) Pop() any {
	n := len(*h) - 1
	e := (*h)[n]
	(*h)[n] = nil
	*h = (*h)[:n]
	e.heapIndex = -1
	return e
}

// Active clients never qualify for TTL/LRU eviction. Temporarily skip an
// active root and restore it before releasing the lock. A release stamps
// lastUsed before decrementing inFlight, even on upstream failure.
func (s *httpUpstreamService) reserveClientSlotLocked(now time.Time, retired *retiredClients) bool {
	limit, ttl := s.maxUpstreamClients(), s.clientIdleTTL()
	cutoff := now.Add(-ttl).UnixNano()
	var busy []*upstreamClientEntry
	defer func() {
		for _, entry := range busy {
			heap.Push(&s.clientAge, entry)
		}
	}()
	for len(s.clientAge) > 0 {
		entry := s.clientAge[0]
		full := limit > 0 && len(s.clients) >= limit
		if !full && (ttl <= 0 || entry.observedUse > cutoff) {
			return true
		}
		if atomic.LoadInt64(&entry.inFlight) != 0 {
			// Bound heap churn if most or all clients are busy.
			if len(busy) >= 32 {
				return s.reserveFromBusyPoolLocked(limit, cutoff, retired)
			}
			heap.Pop(&s.clientAge)
			busy = append(busy, entry)
			continue
		}
		if last := atomic.LoadInt64(&entry.lastUsed); last != entry.observedUse {
			entry.observedUse = last
			heap.Fix(&s.clientAge, 0)
			continue
		}
		s.detachClientLocked(entry.cacheKey, entry, retired)
	}
	return limit <= 0 || len(s.clients) < limit
}

// Walk the remaining heap only in the saturated case. Entries temporarily
// popped by reserveClientSlotLocked are still referenced by active calls.
func (s *httpUpstreamService) reserveFromBusyPoolLocked(limit int, cutoff int64, retired *retiredClients) bool {
	for {
		var oldest *upstreamClientEntry
		var earliest int64
		for i := 0; i < len(s.clientAge); {
			e := s.clientAge[i]
			if atomic.LoadInt64(&e.inFlight) == 0 {
				last := atomic.LoadInt64(&e.lastUsed)
				if last <= cutoff {
					s.detachClientLocked(e.cacheKey, e, retired)
					continue
				}
				if oldest == nil || last < earliest {
					oldest, earliest = e, last
				}
			}
			i++
		}
		if limit <= 0 || len(s.clients) < limit {
			return true
		}
		if oldest == nil {
			return false
		}
		s.detachClientLocked(oldest.cacheKey, oldest, retired)
	}
}
