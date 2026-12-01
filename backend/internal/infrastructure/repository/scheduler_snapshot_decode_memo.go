package repository

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	moduleegress "github.com/DR-lin-eng/sub2api-no2api/internal/modules/egress"
)

// defaultSchedulerDecodeMemoMaxBytes bounds the raw metadata payload bytes kept
// by the decode memo. Decoded masters cost roughly 2-4x their payload size.
const defaultSchedulerDecodeMemoMaxBytes = 32 << 20

// schedulerDecodeMemo is a content-addressed cache of decoded scheduler
// metadata payloads. A master is reused only when the payload just read from
// Redis is byte-identical to the payload it was decoded from, so the memo never
// returns data older than Redis and needs no revision keys from other writers.
// Masters are immutable after insertion; callers always receive deep copies.
type schedulerDecodeMemo struct {
	mu       sync.RWMutex
	entries  map[int64]*schedulerDecodedAccount
	bytes    int
	maxBytes int
}

type schedulerDecodedAccount struct {
	payload string
	master  service.Account
}

func newSchedulerDecodeMemo(maxBytes int) *schedulerDecodeMemo {
	if maxBytes <= 0 {
		return nil
	}
	return &schedulerDecodeMemo{entries: make(map[int64]*schedulerDecodedAccount), maxBytes: maxBytes}
}

func schedulerCachePayload(value any) (string, error) {
	switch raw := value.(type) {
	case string:
		return raw, nil
	case []byte:
		return string(raw), nil
	default:
		return "", fmt.Errorf("unexpected account cache type: %T", value)
	}
}

// decodeInto fills out[i] with a private copy of every payload. All lookups
// share one read lock and all inserts share one write lock per call.
func (m *schedulerDecodeMemo) decodeInto(out []service.Account, payloads []string, ids []int64) error {
	misses := make([]int, 0)
	if m != nil {
		m.mu.RLock()
		for i, payload := range payloads {
			if entry := m.entries[ids[i]]; entry != nil && entry.payload == payload {
				out[i] = cloneSchedulerSnapshotAccount(&entry.master)
				continue
			}
			misses = append(misses, i)
		}
		m.mu.RUnlock()
	} else {
		for i := range payloads {
			misses = append(misses, i)
		}
	}
	if len(misses) == 0 {
		return nil
	}
	decoded := make([]*schedulerDecodedAccount, 0, len(misses))
	for _, i := range misses {
		entry := &schedulerDecodedAccount{payload: payloads[i]}
		if err := json.Unmarshal([]byte(payloads[i]), &entry.master); err != nil {
			return err
		}
		out[i] = cloneSchedulerSnapshotAccount(&entry.master)
		if m != nil && entry.master.ID == ids[i] && len(entry.payload) <= m.maxBytes/16 {
			decoded = append(decoded, entry)
		}
	}
	if m != nil && len(decoded) > 0 {
		m.store(decoded)
	}
	return nil
}

func (m *schedulerDecodeMemo) store(decoded []*schedulerDecodedAccount) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, entry := range decoded {
		if previous := m.entries[entry.master.ID]; previous != nil {
			m.bytes -= len(previous.payload)
		}
		m.entries[entry.master.ID] = entry
		m.bytes += len(entry.payload)
	}
	if m.bytes <= m.maxBytes {
		return
	}
	// Map iteration order is randomized, which gives random eviction in O(evicted).
	target := m.maxBytes - m.maxBytes/8
	for id, entry := range m.entries {
		if m.bytes <= target {
			break
		}
		m.bytes -= len(entry.payload)
		delete(m.entries, id)
	}
}

func (m *schedulerDecodeMemo) forget(accountID int64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if entry := m.entries[accountID]; entry != nil {
		m.bytes -= len(entry.payload)
		delete(m.entries, accountID)
	}
	m.mu.Unlock()
}

func (m *schedulerDecodeMemo) stats() (entries, bytes int) {
	if m == nil {
		return 0, 0
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.entries), m.bytes
}

// cloneSchedulerSnapshotAccount returns a copy that shares no mutable memory
// with src. Unexported hot-path caches are reset so they are rebuilt per copy.
func cloneSchedulerSnapshotAccount(src *service.Account) service.Account {
	return service.Account{
		ID:                      src.ID,
		Name:                    src.Name,
		Notes:                   clonePtr(src.Notes),
		Platform:                src.Platform,
		Type:                    src.Type,
		Credentials:             cloneJSONMap(src.Credentials),
		Extra:                   cloneJSONMap(src.Extra),
		ProxyID:                 clonePtr(src.ProxyID),
		ProxyFallbackOriginID:   clonePtr(src.ProxyFallbackOriginID),
		ProxyFallbackOriginName: clonePtr(src.ProxyFallbackOriginName),
		EgressMode:              src.EgressMode,
		EgressBinding:           cloneEgressBinding(src.EgressBinding),
		Concurrency:             src.Concurrency,
		Priority:                src.Priority,
		RateMultiplier:          clonePtr(src.RateMultiplier),
		LoadFactor:              clonePtr(src.LoadFactor),
		Status:                  src.Status,
		ErrorMessage:            src.ErrorMessage,
		LastUsedAt:              clonePtr(src.LastUsedAt),
		ExpiresAt:               clonePtr(src.ExpiresAt),
		AutoPauseOnExpired:      src.AutoPauseOnExpired,
		CreatedAt:               src.CreatedAt,
		UpdatedAt:               src.UpdatedAt,
		Schedulable:             src.Schedulable,
		RateLimitedAt:           clonePtr(src.RateLimitedAt),
		RateLimitResetAt:        clonePtr(src.RateLimitResetAt),
		OverloadUntil:           clonePtr(src.OverloadUntil),
		TempUnschedulableUntil:  clonePtr(src.TempUnschedulableUntil),
		TempUnschedulableReason: src.TempUnschedulableReason,
		SessionWindowStart:      clonePtr(src.SessionWindowStart),
		SessionWindowEnd:        clonePtr(src.SessionWindowEnd),
		SessionWindowStatus:     src.SessionWindowStatus,
		ParentAccountID:         clonePtr(src.ParentAccountID),
		QuotaDimension:          src.QuotaDimension,
		Proxy:                   cloneSchedulerProxy(src.Proxy),
		AccountGroups:           cloneSchedulerAccountGroups(src.AccountGroups),
		GroupIDs:                slices.Clone(src.GroupIDs),
		Groups:                  cloneSchedulerGroups(src.Groups),
	}
}

func clonePtr[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func cloneEgressBinding(binding *moduleegress.Binding) *moduleegress.Binding {
	if binding == nil {
		return nil
	}
	copied := *binding
	copied.RotatedAt = clonePtr(binding.RotatedAt)
	return &copied
}

// Metadata payloads never carry Proxy or expanded Groups; JSON payloads that do
// are still copied by value so a decoded master cannot leak through them.
func cloneSchedulerProxy(proxy *service.Proxy) *service.Proxy {
	if proxy == nil {
		return nil
	}
	var copied service.Proxy
	if raw, err := json.Marshal(proxy); err == nil && json.Unmarshal(raw, &copied) == nil {
		return &copied
	}
	return nil
}

func cloneSchedulerGroups(groups []*service.Group) []*service.Group {
	if groups == nil {
		return nil
	}
	out := make([]*service.Group, len(groups))
	for i, group := range groups {
		if group == nil {
			continue
		}
		var copied service.Group
		if raw, err := json.Marshal(group); err == nil && json.Unmarshal(raw, &copied) == nil {
			out[i] = &copied
		}
	}
	return out
}

func cloneSchedulerAccountGroups(groups []service.AccountGroup) []service.AccountGroup {
	if groups == nil {
		return nil
	}
	out := make([]service.AccountGroup, len(groups))
	for i, group := range groups {
		out[i] = service.AccountGroup{
			AccountID: group.AccountID,
			GroupID:   group.GroupID,
			Priority:  group.Priority,
			CreatedAt: group.CreatedAt,
		}
		if group.Group != nil {
			out[i].Group = cloneSchedulerGroups([]*service.Group{group.Group})[0]
		}
		if group.Account != nil {
			copied := cloneSchedulerSnapshotAccount(group.Account)
			out[i].Account = &copied
		}
	}
	return out
}

func cloneJSONMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	out := make(map[string]any, len(value))
	for key, item := range value {
		out[key] = cloneJSONValue(item)
	}
	return out
}

func cloneJSONValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneJSONMap(typed)
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = cloneJSONValue(item)
		}
		return out
	case map[string]string:
		return maps.Clone(typed)
	case []string:
		return slices.Clone(typed)
	case *time.Time:
		return clonePtr(typed)
	default:
		// encoding/json only produces strings, float64, bool, nil, json.Number
		// and the containers above, all of which are immutable scalars here.
		return typed
	}
}
