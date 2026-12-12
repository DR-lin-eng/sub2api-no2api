package billing

import (
	"context"
	"fmt"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/cachelimit"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	gocache "github.com/patrickmn/go-cache"
	"golang.org/x/sync/singleflight"
)

type UserGroupRateResolver struct {
	admission    cachelimit.Window
	repo         ports.UserGroupRateRepository
	cache        *gocache.Cache
	cacheTTL     time.Duration
	sf           *singleflight.Group
	logComponent string
}

const userGroupRateCacheMaxEntries = 4096

func NewUserGroupRateResolver(repo ports.UserGroupRateRepository, cache *gocache.Cache, cacheTTL time.Duration, sf *singleflight.Group, logComponent string) *UserGroupRateResolver {
	if cacheTTL <= 0 {
		cacheTTL = DefaultUserGroupRateCacheTTL
	}
	if cache == nil {
		cache = gocache.New(cacheTTL, time.Minute)
	}
	if logComponent == "" {
		logComponent = "service.gateway"
	}
	if sf == nil {
		sf = &singleflight.Group{}
	}

	return &UserGroupRateResolver{
		repo:         repo,
		cache:        cache,
		cacheTTL:     cacheTTL,
		sf:           sf,
		logComponent: logComponent,
	}
}

// RateForKey preserves the per-request (or per-turn) price across detached workers.
func RateForKey(ctx context.Context, key *domain.APIKey, userID, groupID int64, fallback float64, lookup func(context.Context, int64, int64, float64) float64) float64 {
	if rate, ok := key.BillingRate(userID, groupID); ok {
		return rate
	}
	if lookup == nil {
		return fallback
	}
	return lookup(ctx, userID, groupID, fallback)
}

// noUserRate is a negative lookup, never the default from the first caller.
type noUserRate struct{}

type rateGeneration interface {
	RateCacheGeneration() uint64
}

func (r *UserGroupRateResolver) cached(key string) (any, bool) {
	if r.cache != nil {
		if value, ok := r.cache.Get(key); ok {
			switch value.(type) {
			case float64, noUserRate:
				UserGroupRateCacheHitTotal.Add(1)
				return value, true
			}
		}
	}
	return nil, false
}

func resolvedRate(v any, fallback float64) float64 {
	if rate, ok := v.(float64); ok {
		return rate
	}
	return fallback
}

func (r *UserGroupRateResolver) store(key string, value any) {
	r.admission.Set(r.cache, userGroupRateCacheMaxEntries, key, value, r.cacheTTL)
}

func (r *UserGroupRateResolver) Resolve(ctx context.Context, userID, groupID int64, groupDefaultMultiplier float64) float64 {
	if r == nil || userID <= 0 || groupID <= 0 {
		return groupDefaultMultiplier
	}
	key := fmt.Sprintf("%d:%d", userID, groupID)
	// A late result can only populate the old generation, including singleflight.
	if gen, ok := r.repo.(rateGeneration); ok {
		key += fmt.Sprintf(":%d", gen.RateCacheGeneration())
	}
	if v, ok := r.cached(key); ok {
		return resolvedRate(v, groupDefaultMultiplier)
	}
	if r.repo == nil {
		return groupDefaultMultiplier
	}
	UserGroupRateCacheMissTotal.Add(1)
	value, err, shared := r.sf.Do(key, func() (any, error) {
		if v, ok := r.cached(key); ok {
			return v, nil
		}
		UserGroupRateCacheLoadTotal.Add(1)
		rate, err := r.repo.GetByUserAndGroup(ctx, userID, groupID)
		if err != nil {
			return nil, err
		}
		var result any = noUserRate{}
		if rate != nil {
			result = *rate
		}
		r.store(key, result)
		return result, nil
	})
	if shared {
		UserGroupRateCacheSFSharedTotal.Add(1)
	}
	if err != nil {
		UserGroupRateCacheFallbackTotal.Add(1)
		logger.LegacyPrintf(r.logComponent, "get user group rate failed, fallback to group default: user=%d group=%d err=%v", userID, groupID, err)
		return groupDefaultMultiplier
	}
	return resolvedRate(value, groupDefaultMultiplier)
}
