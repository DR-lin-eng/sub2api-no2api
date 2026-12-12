package identity

import (
	"context"
	"log/slog"
)

// Rate events carry no user data. Older readers simply evict a nonexistent key.
// SHA-256("billing:rates:invalidate"), also emitted by migration 388.
const rateInvalidationEvent = "6fcc054f6d810d1b0bc1127ebf991abd52304e515e2d804ae970c1cbd34e8e44"

func (s *APIKeyService) invalidateUserRates() {
	if cache, ok := s.userGroupRateRepo.(interface{ InvalidateUserRates() }); ok {
		cache.InvalidateUserRates()
	}
}

func (s *APIKeyService) PublishUserRateChange(ctx context.Context) {
	s.invalidateUserRates()
	if s.cache != nil {
		if err := s.cache.PublishAuthCacheInvalidation(ctx, rateInvalidationEvent); err != nil {
			slog.WarnContext(ctx, "immediate rate invalidation failed, awaiting outbox replay", "error", err)
		}
	}
}

// InvalidateAuthCacheByKey 清除指定 API Key 的认证缓存
func (s *APIKeyService) InvalidateAuthCacheByKey(ctx context.Context, key string) {
	if key == "" {
		return
	}
	cacheKey := s.authCacheKey(key)
	s.deleteAuthCache(ctx, cacheKey)
}

// InvalidateAuthCacheByUserID 清除用户相关的 API Key 认证缓存
func (s *APIKeyService) InvalidateAuthCacheByUserID(ctx context.Context, userID int64) {
	if userID <= 0 {
		return
	}
	keys, err := s.apiKeyRepo.ListKeysByUserID(ctx, userID)
	if err != nil {
		return
	}
	s.deleteAuthCacheByKeys(ctx, keys)
}

// InvalidateAuthCacheByGroupID 清除分组相关的 API Key 认证缓存
func (s *APIKeyService) InvalidateAuthCacheByGroupID(ctx context.Context, groupID int64) {
	if groupID <= 0 {
		return
	}
	keys, err := s.apiKeyRepo.ListKeysByGroupID(ctx, groupID)
	if err != nil {
		return
	}
	s.deleteAuthCacheByKeys(ctx, keys)
}

func (s *APIKeyService) deleteAuthCacheByKeys(ctx context.Context, keys []string) {
	if len(keys) == 0 {
		return
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		s.deleteAuthCache(ctx, s.authCacheKey(key))
	}
}
