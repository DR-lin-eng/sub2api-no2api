package gateway

import (
	"container/list"
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"

	"golang.org/x/sync/singleflight"
)

const (
	// defaultModelAvailabilityDiagnosisCacheTTL bounds how stale a cached
	// "no available accounts" diagnosis may be. The diagnosis is read-only and
	// only chooses between 404 and 503, so a short TTL is safe: it keeps a
	// client retry storm from issuing one accounts-table query per request
	// (#5010) while a configuration fix becomes visible again within seconds.
	defaultModelAvailabilityDiagnosisCacheTTL = 5 * time.Second
	// modelAvailabilityDiagnosisCacheMaxEntries bounds memory even when
	// arbitrary, attacker-controlled model names reach the diagnosis path.
	modelAvailabilityDiagnosisCacheMaxEntries = 1024
)

// modelAvailabilityDiagnosisCacheKey identifies one cached diagnosis. The
// platform, group and model are mandatory: results for different pools or
// models must never be served from the same entry. contextKey is empty for
// context-independent diagnoses; it carries the request-scoped inputs that
// the generic (Anthropic/Gemini) support check reads, so a cached result is
// never reused under a different composite-route or thinking configuration.
type modelAvailabilityDiagnosisCacheKey struct {
	platform    string
	model       string
	groupID     int64
	noGroup     bool
	grouped     bool
	contextKey  string
	imageIntent bool
}

func (k modelAvailabilityDiagnosisCacheKey) singleflightKey() string {
	return strings.Join([]string{
		strconv.Quote(k.platform),
		strconv.Quote(k.model),
		strconv.Quote(k.contextKey),
		strconv.FormatInt(k.groupID, 10),
		strconv.FormatBool(k.noGroup),
		strconv.FormatBool(k.grouped),
		strconv.FormatBool(k.imageIntent),
	}, "|")
}

type modelAvailabilityDiagnosisCacheEntry struct {
	key       modelAvailabilityDiagnosisCacheKey
	diagnosis ModelAvailabilityDiagnosis
	expiresAt time.Time
}

// modelAvailabilityDiagnosisCache is an in-process, TTL-bounded cache with
// singleflight de-duplication for the "no available accounts" diagnosis.
// Concurrent misses for the same key share one database query instead of each
// issuing its own. The zero value is ready to use.
type modelAvailabilityDiagnosisCache struct {
	mu            sync.Mutex
	ttl           time.Duration
	entries       map[modelAvailabilityDiagnosisCacheKey]*list.Element
	lru           list.List
	cooldownBytes int
	sf            singleflight.Group
}

// getOrLoad returns the cached diagnosis for key, loading it through load()
// on a miss. load reports whether its result is cacheable: lookup failures
// must stay uncached so the caller keeps the conservative 503 fallback and
// the next request retries the database.
func (c *modelAvailabilityDiagnosisCache) getOrLoad(
	key modelAvailabilityDiagnosisCacheKey,
	load func() (ModelAvailabilityDiagnosis, bool),
) ModelAvailabilityDiagnosis {
	if load == nil {
		return ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: true}
	}
	if c == nil || len(key.model) > 512 || len(key.contextKey) > 2048 {
		diagnosis, _ := load()
		return cloneModelAvailabilityDiagnosis(diagnosis)
	}
	if diagnosis, ok := c.get(key, time.Now()); ok {
		return diagnosis
	}
	value, _, _ := c.sf.Do(key.singleflightKey(), func() (any, error) {
		now := time.Now()
		if diagnosis, ok := c.get(key, now); ok {
			return diagnosis, nil
		}
		diagnosis, cacheable := load()
		if cacheable {
			c.set(key, diagnosis, now)
		}
		return diagnosis, nil
	})
	if diagnosis, ok := value.(ModelAvailabilityDiagnosis); ok {
		return cloneModelAvailabilityDiagnosis(diagnosis)
	}
	diagnosis, _ := load()
	return diagnosis
}

func cloneModelAvailabilityDiagnosis(diagnosis ModelAvailabilityDiagnosis) ModelAvailabilityDiagnosis {
	if diagnosis.RecoveryRetryAt != nil {
		value := *diagnosis.RecoveryRetryAt
		diagnosis.RecoveryRetryAt = &value
	}
	if diagnosis.RateLimitResetAt != nil {
		reset := *diagnosis.RateLimitResetAt
		diagnosis.RateLimitResetAt = &reset
	}
	return diagnosis
}

func (c *modelAvailabilityDiagnosisCache) get(key modelAvailabilityDiagnosisCacheKey, now time.Time) (ModelAvailabilityDiagnosis, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.entries[key]
	if !ok {
		return ModelAvailabilityDiagnosis{}, false
	}
	// All list values are inserted by set with this private concrete type.
	entry, _ := item.Value.(modelAvailabilityDiagnosisCacheEntry)
	if !now.Before(entry.expiresAt) {
		c.cooldownBytes -= entry.diagnosis.cooldownBytes
		delete(c.entries, key)
		c.lru.Remove(item)
		return ModelAvailabilityDiagnosis{}, false
	}
	c.lru.MoveToFront(item)
	return cloneModelAvailabilityDiagnosis(entry.diagnosis), true
}

func (c *modelAvailabilityDiagnosisCache) set(key modelAvailabilityDiagnosisCacheKey, diagnosis ModelAvailabilityDiagnosis, now time.Time) {
	// Enforce a byte budget as well as the entry limit. A large pool
	// must not multiply by the full number of cached model names.
	const maxCooldownBytes = 8 << 20
	if diagnosis.cooldownBytes > maxCooldownBytes {
		return
	}
	ttl := c.ttl
	if ttl <= 0 {
		ttl = defaultModelAvailabilityDiagnosisCacheTTL
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[modelAvailabilityDiagnosisCacheKey]*list.Element)
	}
	entry := modelAvailabilityDiagnosisCacheEntry{key: key, diagnosis: cloneModelAvailabilityDiagnosis(diagnosis), expiresAt: now.Add(ttl)}
	if item := c.entries[key]; item != nil {
		old, _ := item.Value.(modelAvailabilityDiagnosisCacheEntry)
		c.cooldownBytes -= old.diagnosis.cooldownBytes
		delete(c.entries, key)
		c.lru.Remove(item)
	}
	for len(c.entries) >= modelAvailabilityDiagnosisCacheMaxEntries || c.cooldownBytes+diagnosis.cooldownBytes > maxCooldownBytes {
		oldest := c.lru.Back()
		old, _ := oldest.Value.(modelAvailabilityDiagnosisCacheEntry)
		c.cooldownBytes -= old.diagnosis.cooldownBytes
		delete(c.entries, old.key)
		c.lru.Remove(oldest)
	}
	c.cooldownBytes += diagnosis.cooldownBytes
	c.entries[key] = c.lru.PushFront(entry)
}

// modelAvailabilityDiagnosisContextKey captures the request-scoped inputs that
// GatewayService's model-support check reads. Keeping them in the cache key
// prevents a result computed under one composite route or thinking flag from
// being reused under another.
func modelAvailabilityDiagnosisContextKey(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	var b strings.Builder
	if source, ok := routing.CompositeRouteSourceFromContext(ctx); ok {
		_, _ = b.WriteString("source=")
		_, _ = b.WriteString(source)
	}
	if model, ok := routing.RequestedPublicModelFromContext(ctx); ok {
		_, _ = b.WriteString(";public_model=")
		_, _ = b.WriteString(model)
	}
	if required, ok := ctx.Value(ctxkey.CompositeRequiredClaimStrength).(domain.CompositeClaimStrength); ok {
		_, _ = b.WriteString(";claim_tier=")
		_, _ = b.WriteString(strconv.Itoa(int(required)))
	}
	if enabled, ok := domain.ThinkingEnabledFromContext(ctx); ok {
		_, _ = b.WriteString(";thinking=")
		_, _ = b.WriteString(strconv.FormatBool(enabled))
	}
	if pool := activeCompositePoolPlatformsForDiagnosis(ctx); len(pool) > 0 {
		_, _ = b.WriteString(";pool=")
		_, _ = b.WriteString(strings.Join(pool, ","))
	}
	return b.String()
}

func activeCompositePoolPlatformsForDiagnosis(ctx context.Context) []string {
	candidates := routing.CompositeCandidatePlatformsFromContext(ctx)
	if len(candidates) == 0 {
		return nil
	}
	out := make([]string, 0, len(candidates))
	for _, platform := range candidates {
		if routing.CompositePoolPlatformDenied(ctx, platform) {
			continue
		}
		out = append(out, platform)
	}
	return out
}
