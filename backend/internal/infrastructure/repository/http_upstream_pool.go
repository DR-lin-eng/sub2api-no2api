package repository

import (
	"container/heap"
	"strings"
	"time"

	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	"github.com/cespare/xxhash/v2"
)

// The map and idle heap change under the same lock. A full pool with no
// idle entry can reject a miss before constructing a transport. A replacement
// for a stale entry under the same key can still reuse its cache slot.
func (s *httpUpstreamService) lookupPooledClient(key, isolation, routeKey, poolKey string, mark, enforce bool) (*upstreamClientEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry := s.clients[key]
	if s.shouldReuseEntry(entry, isolation, routeKey, poolKey) {
		s.acquireClientLocked(entry, mark)
		return entry, nil
	}
	if enforce && entry == nil && len(s.clients) >= s.maxUpstreamClients() {
		s.idleMu.Lock()
		busy := len(s.idleClients) == 0
		s.idleMu.Unlock()
		if busy {
			return nil, errUpstreamClientLimitReached
		}
	}
	return nil, nil
}

// Only misses take the striped construction lock. A competing call must
// acquire its own reference, even when it shares an existing transport.
func (s *httpUpstreamService) buildPooledClient(key, isolation, routeKey, poolKey string, route platformegress.Route, mark, enforce bool, build func() (*upstreamClientEntry, error)) (*upstreamClientEntry, error) {
	var retired retiredClients
	defer retired.close()
	stripe := &s.buildLocks[xxhash.Sum64String(key)%uint64(len(s.buildLocks))]
	stripe.Lock()
	defer stripe.Unlock()
	if entry, err := s.lookupPooledClient(key, isolation, routeKey, poolKey, mark, enforce); entry != nil || err != nil {
		return entry, err
	}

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
			s.acquireClientLocked(entry, mark)
			return entry, nil
		}
		s.detachClientLocked(key, entry, &retired)
	}
	candidate.heapIndex = -1
	if mark {
		candidate.inFlight.Store(1)
	} else {
		candidate.lastUsed = time.Now().UnixNano()
	}
	if !s.reserveClientSlotLocked(time.Now(), &retired) {
		if enforce {
			retired.add(candidate)
			return nil, errUpstreamClientLimitReached
		}
		// Unbounded test/maintenance callers can use an uncached candidate.
		return candidate, nil
	}
	s.evictStaleAccountRoutesLocked(candidate.accountID, candidate.virtualClientKey, route, &retired)
	s.storeClientLocked(key, candidate)
	return candidate, nil
}

// Caller holds mu for at least reading. Only the first concurrent stream
// needs to remove the client from the heap. No writer can evict it meanwhile.
func (s *httpUpstreamService) acquireClientLocked(entry *upstreamClientEntry, mark bool) {
	if mark && entry.inFlight.Add(1) > 1 {
		return
	}
	s.idleMu.Lock()
	defer s.idleMu.Unlock()
	if entry.heapIndex < 0 {
		return // A preceding release has not yet published its idle entry.
	}
	if mark {
		heap.Remove(&s.idleClients, entry.heapIndex)
	} else {
		entry.lastUsed = time.Now().UnixNano()
		heap.Fix(&s.idleClients, entry.heapIndex)
	}
}

func (s *httpUpstreamService) releaseClient(entry *upstreamClientEntry) {
	if entry.inFlight.Add(-1) != 0 {
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	// A route/config change can detach an active client. Its late Close must
	// never reinsert it in place of the new transport.
	if s.clients[entry.cacheKey] != entry {
		return
	}
	s.idleMu.Lock()
	defer s.idleMu.Unlock()
	// Recheck both conditions: a newer acquire/release may have raced ahead.
	if entry.inFlight.Load() == 0 && entry.heapIndex < 0 {
		entry.lastUsed = time.Now().UnixNano()
		heap.Push(&s.idleClients, entry)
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
	if entry.heapIndex >= 0 {
		heap.Remove(&s.idleClients, entry.heapIndex)
	}
	delete(s.clients, key)
	s.removeClientIndexLocked(key, entry)
	retired.add(entry)
}

func (s *httpUpstreamService) storeClientLocked(key string, entry *upstreamClientEntry) {
	entry.cacheKey = key
	entry.heapIndex = -1
	if entry.inFlight.Load() == 0 {
		heap.Push(&s.idleClients, entry)
	}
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

// Only cached clients with no outstanding responses are indexed. lastUsed
// is the last release time (or the last untracked maintenance lookup).
type idleClientHeap []*upstreamClientEntry

func (h idleClientHeap) Len() int           { return len(h) }
func (h idleClientHeap) Less(i, j int) bool { return h[i].lastUsed < h[j].lastUsed }
func (h idleClientHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].heapIndex, h[j].heapIndex = i, j
}
func (h *idleClientHeap) Push(v any) {
	e, ok := v.(*upstreamClientEntry)
	if !ok || e == nil {
		panic("idleClientHeap requires a non-nil *upstreamClientEntry")
	}
	e.heapIndex = len(*h)
	*h = append(*h, e)
}
func (h *idleClientHeap) Pop() any {
	n := len(*h) - 1
	e := (*h)[n]
	(*h)[n] = nil
	*h = (*h)[:n]
	e.heapIndex = -1
	return e
}

func (s *httpUpstreamService) reserveClientSlotLocked(now time.Time, retired *retiredClients) bool {
	limit, ttl := s.maxUpstreamClients(), s.clientIdleTTL()
	cutoff := now.Add(-ttl).UnixNano()
	for len(s.idleClients) > 0 {
		oldest := s.idleClients[0]
		if len(s.clients) < limit && (ttl <= 0 || oldest.lastUsed > cutoff) {
			break
		}
		s.detachClientLocked(oldest.cacheKey, oldest, retired)
	}
	return len(s.clients) < limit
}
