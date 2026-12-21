package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	rand "math/rand/v2"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"

	"github.com/dgraph-io/ristretto"
)

const apiKeyAuthSnapshotVersion = 30 // group image_price_8k, including secondary bindings

type apiKeyAuthCacheConfig struct {
	l1Size        int
	l1TTL         time.Duration
	l2TTL         time.Duration
	negativeTTL   time.Duration
	jitterPercent int
	singleflight  bool
}

type apiKeyAuthHotCacheEntry struct {
	digest    [sha256.Size]byte
	entry     *domain.APIKeyAuthCacheEntry
	apiKey    *domain.APIKey
	expiresAt int64
}

func newAPIKeyAuthCacheConfig(cfg *config.Config) apiKeyAuthCacheConfig {
	if cfg == nil {
		return apiKeyAuthCacheConfig{}
	}
	auth := cfg.APIKeyAuth
	return apiKeyAuthCacheConfig{
		l1Size:        auth.L1Size,
		l1TTL:         time.Duration(auth.L1TTLSeconds) * time.Second,
		l2TTL:         time.Duration(auth.L2TTLSeconds) * time.Second,
		negativeTTL:   time.Duration(auth.NegativeTTLSeconds) * time.Second,
		jitterPercent: auth.JitterPercent,
		singleflight:  auth.Singleflight,
	}
}

func (c apiKeyAuthCacheConfig) l1Enabled() bool {
	return c.l1Size > 0 && c.l1TTL > 0
}

func (c apiKeyAuthCacheConfig) l2Enabled() bool {
	return c.l2TTL > 0
}

func (c apiKeyAuthCacheConfig) negativeEnabled() bool {
	return c.negativeTTL > 0
}

// jitterTTL 为缓存 TTL 添加抖动，避免多个请求在同一时刻同时过期触发集中回源。
// 这里直接使用 rand/v2 的顶层函数：并发安全，无需全局互斥锁。
func (c apiKeyAuthCacheConfig) jitterTTL(ttl time.Duration) time.Duration {
	if ttl <= 0 {
		return ttl
	}
	if c.jitterPercent <= 0 {
		return ttl
	}
	percent := c.jitterPercent
	if percent > 100 {
		percent = 100
	}
	delta := float64(percent) / 100
	randVal := rand.Float64()
	factor := 1 - delta + randVal*(2*delta)
	if factor <= 0 {
		return ttl
	}
	return time.Duration(float64(ttl) * factor)
}

func (s *APIKeyService) initAuthCache(cfg *config.Config) {
	s.authCfg = newAPIKeyAuthCacheConfig(cfg)
	if s.authCfg.negativeEnabled() {
		negativeSize := defaultNegativeAuthCacheSize
		if s.authCfg.l1Size > 0 && s.authCfg.l1Size < negativeSize {
			negativeSize = s.authCfg.l1Size
		}
		cache, err := ristretto.NewCache(&ristretto.Config{
			NumCounters: int64(negativeSize) * 10,
			MaxCost:     int64(negativeSize),
			BufferItems: 64,
		})
		if err == nil {
			s.authNegativeCacheL1 = cache
		}
	}
	if s.authCfg.l1Enabled() {
		cache, err := ristretto.NewCache(&ristretto.Config{
			NumCounters: int64(s.authCfg.l1Size) * 10,
			MaxCost:     int64(s.authCfg.l1Size),
			BufferItems: 64,
		})
		if err == nil {
			s.authCacheL1 = cache
		}
	}
}

// StartAuthCacheInvalidationSubscriber starts the Pub/Sub subscriber for L1 cache invalidation.
// This should be called after the service is fully initialized.
func (s *APIKeyService) StartAuthCacheInvalidationSubscriber(ctx context.Context) {
	s.startAuthBloom(ctx)
	if s.cache == nil || (s.authCacheL1 == nil && s.authNegativeCacheL1 == nil && s.userGroupRateRepo == nil) {
		return
	}
	s.authInvalidationStart.Do(func() {
		subscriberCtx, cancel := context.WithCancel(ctx)
		subscriberCtx = withAuthCacheSubscriptionReady(subscriberCtx, func() {
			s.authInvalidationConnected.Store(true)
		})
		s.authInvalidationCancel = cancel
		s.authInvalidationWG.Add(1)
		go func() {
			defer s.authInvalidationWG.Done()
			backoff := time.Second
			for {
				err := s.cache.SubscribeAuthCacheInvalidation(subscriberCtx, func(cacheKey string) {
					s.invalidateLocalAuthCache(cacheKey)
				})
				wasConnected := s.authInvalidationConnected.Swap(false)
				if subscriberCtx.Err() != nil {
					return
				}
				if wasConnected {
					backoff = time.Second
				}
				s.authInvalidationFailures.Add(1)
				if err == nil {
					err = errors.New("auth cache invalidation subscription closed")
				}
				slog.Warn("failed to start auth cache invalidation subscriber; retrying", "error", err, "retry_in", backoff)
				timer := time.NewTimer(backoff)
				select {
				case <-subscriberCtx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
				if backoff < 30*time.Second {
					backoff *= 2
					if backoff > 30*time.Second {
						backoff = 30 * time.Second
					}
				}
			}
		}()
	})
}

// Keys are SHA-256 hex. Stripe collisions only suppress a concurrent fill.
func (s *APIKeyService) authEpochIndex(key string) uint8 {
	if len(key) < 2 {
		return 0
	}
	return key[0]*31 + key[1]
}

func (s *APIKeyService) invalidateLocalAuthCache(cacheKey string) {
	if s == nil {
		return
	}
	if cacheKey == rateInvalidationEvent {
		s.invalidateUserRates()
	}
	s.authEpoch[s.authEpochIndex(cacheKey)].Add(1)
	if s.authCacheL1 != nil {
		s.authCacheL1.Del(cacheKey)
	}
	if s.authNegativeCacheL1 != nil {
		s.authNegativeCacheL1.Del(cacheKey)
	}
	s.clearAuthHotCacheEntry(cacheKey)
}

func (s *APIKeyService) AuthCacheInvalidationSubscriberHealth() domain.AuthCacheInvalidationSubscriberHealth {
	if s == nil {
		return domain.AuthCacheInvalidationSubscriberHealth{}
	}
	return domain.AuthCacheInvalidationSubscriberHealth{
		Connected: s.authInvalidationConnected.Load(),
		Failures:  s.authInvalidationFailures.Load(),
	}
}

func (s *APIKeyService) StopAuthCacheInvalidationSubscriber() {
	if s == nil {
		return
	}
	s.stopAuthBloom()
	s.authInvalidationStop.Do(func() {
		if s.authInvalidationCancel != nil {
			s.authInvalidationCancel()
		}
		s.authInvalidationWG.Wait()
	})
}

func (s *APIKeyService) authCacheKey(key string) string {
	return authCacheKeyFromDigest(authCacheDigest(key))
}

func authCacheDigest(key string) [sha256.Size]byte {
	return sha256.Sum256([]byte(key))
}

func authCacheKeyFromDigest(digest [sha256.Size]byte) string {
	return hex.EncodeToString(digest[:])
}

func (s *APIKeyService) getAuthHotCacheEntry(digest [sha256.Size]byte, now time.Time) (*apiKeyAuthHotCacheEntry, bool) {
	if s == nil {
		return nil, false
	}
	hot := s.authHotCache.Load()
	if hot == nil || hot.digest != digest || hot.entry == nil {
		return nil, false
	}
	if hot.expiresAt <= now.UnixNano() {
		s.authHotCache.CompareAndSwap(hot, nil)
		return nil, false
	}
	return hot, true
}

func (s *APIKeyService) setAuthHotCacheEntry(digest [sha256.Size]byte, key string, entry *domain.APIKeyAuthCacheEntry) {
	if s == nil || entry == nil || entry.NotFound || entry.Snapshot == nil || entry.Snapshot.Version != apiKeyAuthSnapshotVersion {
		return
	}
	now := time.Now()
	current := s.authHotCache.Load()
	if current != nil && current.expiresAt > now.UnixNano() {
		// Keep the current hot key stable. Replacing it on every ordinary L1 hit
		// would turn mixed-key traffic into allocation and cache-line churn.
		return
	}
	ttl := s.authCfg.l1TTL
	if !s.authCfg.l1Enabled() {
		return
	}
	if ttl <= 0 {
		return
	}
	prototype := s.authCacheRuntimeAPIKey(entry)
	if prototype == nil {
		return
	}
	clone := *prototype
	clone.Key = key
	ttl = s.authCfg.jitterTTL(ttl)
	hot := &apiKeyAuthHotCacheEntry{
		digest:    digest,
		entry:     entry,
		apiKey:    &clone,
		expiresAt: now.Add(ttl).UnixNano(),
	}
	if current == nil {
		s.authHotCache.CompareAndSwap(nil, hot)
		return
	}
	s.authHotCache.CompareAndSwap(current, hot)
}

func (s *APIKeyService) applyAuthHotCacheEntry(key string, hot *apiKeyAuthHotCacheEntry) (*domain.APIKey, bool, error) {
	if hot == nil || hot.entry == nil {
		return nil, false, nil
	}
	entry := hot.entry
	if entry.NotFound {
		return nil, true, domain.ErrAPIKeyNotFound
	}
	if entry.Snapshot == nil || entry.Snapshot.Version != apiKeyAuthSnapshotVersion {
		return nil, false, nil
	}
	if hot.apiKey == nil || hot.apiKey.Key != key {
		return s.ApplyAuthCacheEntry(key, entry)
	}
	return hot.apiKey, true, nil
}

func (s *APIKeyService) clearAuthHotCacheEntry(cacheKey string) {
	if s == nil || len(cacheKey) != sha256.Size*2 {
		return
	}
	decoded, err := hex.DecodeString(cacheKey)
	if err != nil || len(decoded) != sha256.Size {
		return
	}
	var digest [sha256.Size]byte
	copy(digest[:], decoded)
	for {
		hot := s.authHotCache.Load()
		if hot == nil || hot.digest != digest {
			return
		}
		if s.authHotCache.CompareAndSwap(hot, nil) {
			return
		}
	}
}

func (s *APIKeyService) getLocalAuthCacheEntry(cacheKey string) (*domain.APIKeyAuthCacheEntry, bool) {
	if s.authCacheL1 != nil {
		if val, ok := s.authCacheL1.Get(cacheKey); ok {
			if entry, ok := val.(*domain.APIKeyAuthCacheEntry); ok {
				return entry, true
			}
		}
	}
	if s.authNegativeCacheL1 != nil {
		if val, ok := s.authNegativeCacheL1.Get(cacheKey); ok {
			if entry, ok := val.(*domain.APIKeyAuthCacheEntry); ok && entry.NotFound {
				return entry, true
			}
		}
	}
	return nil, false
}

func (s *APIKeyService) getAuthCacheEntry(ctx context.Context, cacheKey string, generation uint64) (*domain.APIKeyAuthCacheEntry, bool) {
	if entry, ok := s.getLocalAuthCacheEntry(cacheKey); ok {
		return entry, true
	}
	if s.cache == nil || !s.authCfg.l2Enabled() {
		return nil, false
	}
	entry, err := s.cache.GetAuthCache(ctx, cacheKey)
	if err != nil {
		return nil, false
	}
	if s.authEpoch[s.authEpochIndex(cacheKey)].Load() == generation {
		s.setAuthCacheL1(cacheKey, entry)
		if s.authEpoch[s.authEpochIndex(cacheKey)].Load() != generation {
			s.invalidateLocalAuthCache(cacheKey)
		}
	}
	return entry, true
}

func (s *APIKeyService) setAuthCacheL1(cacheKey string, entry *domain.APIKeyAuthCacheEntry) {
	if entry == nil {
		return
	}
	if entry.NotFound {
		if s.authNegativeCacheL1 != nil && s.authCfg.negativeTTL > 0 {
			_ = s.authNegativeCacheL1.SetWithTTL(cacheKey, entry, 1, s.authCfg.jitterTTL(s.authCfg.negativeTTL))
		}
		return
	}
	if s.authCacheL1 == nil {
		return
	}
	ttl := s.authCfg.l1TTL
	ttl = s.authCfg.jitterTTL(ttl)
	_ = s.authCacheL1.SetWithTTL(cacheKey, entry, 1, ttl)
}

func (s *APIKeyService) setAuthCacheEntry(ctx context.Context, cacheKey string, entry *domain.APIKeyAuthCacheEntry, ttl time.Duration) {
	if entry == nil {
		return
	}
	s.setAuthCacheL1(cacheKey, entry)
	if s.cache == nil || !s.authCfg.l2Enabled() {
		return
	}
	_ = s.cache.SetAuthCache(ctx, cacheKey, entry, s.authCfg.jitterTTL(ttl))
}

func (s *APIKeyService) deleteAuthCache(ctx context.Context, cacheKey string) {
	s.invalidateLocalAuthCache(cacheKey)
	if s.cache == nil {
		return
	}
	_ = s.cache.DeleteAuthCache(ctx, cacheKey)
	// Publish invalidation message to other instances
	_ = s.cache.PublishAuthCacheInvalidation(ctx, cacheKey)
}

func (s *APIKeyService) loadAuthCacheEntry(ctx context.Context, key, cacheKey string, generation uint64) (*domain.APIKeyAuthCacheEntry, error) {
	apiKey, err := s.lookupAPIKeyForAuth(ctx, key)
	if err != nil {
		if errors.Is(err, domain.ErrAPIKeyNotFound) {
			entry := &domain.APIKeyAuthCacheEntry{NotFound: true}
			if s.authCfg.negativeEnabled() && s.authEpoch[s.authEpochIndex(cacheKey)].Load() == generation {
				// Invalid keys are attacker-controlled and high-cardinality. Keep their
				// negative entries in the bounded process-local cache; do not amplify
				// random-key scans into Redis writes on every instance.
				s.setAuthCacheL1(cacheKey, entry)
			}
			return entry, nil
		}
		return nil, fmt.Errorf("get api key: %w", err)
	}
	apiKey.Key = key
	snapshot := s.SnapshotFromAPIKey(ctx, apiKey)
	if snapshot == nil {
		return nil, fmt.Errorf("get api key: %w", domain.ErrAPIKeyNotFound)
	}
	entry := &domain.APIKeyAuthCacheEntry{Snapshot: snapshot}
	epoch := &s.authEpoch[s.authEpochIndex(cacheKey)]
	if epoch.Load() == generation {
		s.setAuthCacheEntry(ctx, cacheKey, entry, s.authCfg.l2TTL)
		if epoch.Load() != generation {
			// A cross-node invalidation raced the Redis SET. Remove the
			// possible stale value and notify readers that could have seen it.
			s.deleteAuthCache(ctx, cacheKey)
		}
	}
	return entry, nil
}

func (s *APIKeyService) lookupAPIKeyForAuth(ctx context.Context, key string) (*domain.APIKey, error) {
	if s == nil || s.apiKeyRepo == nil {
		return nil, domain.ErrAPIKeyNotFound
	}
	if s.authLookupSlots == nil {
		apiKey, err := s.apiKeyRepo.GetByKeyForAuth(ctx, key)
		if err == nil {
			s.hydrateAPIKeyGroupBindingsForAuth(ctx, apiKey)
		}
		return apiKey, err
	}
	s.authLookupTotal.Add(1)
	select {
	case s.authLookupSlots <- struct{}{}:
		s.authLookupInFlight.Add(1)
		defer func() {
			s.authLookupInFlight.Add(-1)
			<-s.authLookupSlots
		}()
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
		s.authLookupRejected.Add(1)
		return nil, domain.ErrAPIKeyAuthOverloaded
	}
	apiKey, err := s.apiKeyRepo.GetByKeyForAuth(ctx, key)
	if err == nil {
		s.hydrateAPIKeyGroupBindingsForAuth(ctx, apiKey)
	}
	return apiKey, err
}

func (s *APIKeyService) hydrateAPIKeyGroupBindingsForAuth(ctx context.Context, apiKey *domain.APIKey) {
	if s == nil || apiKey == nil {
		return
	}
	bindings := apiKey.GroupBindings
	if len(bindings) == 0 && apiKey.GroupID != nil && *apiKey.GroupID > 0 {
		bindings = []domain.APIKeyRuntimeGroupBinding{{APIKeyGroupBinding: domain.APIKeyGroupBinding{GroupID: *apiKey.GroupID}}}
	}
	if len(bindings) == 0 {
		return
	}

	var userRates map[int64]float64
	if s.userGroupRateRepo != nil && apiKey.UserID > 0 {
		rates, err := s.userGroupRateRepo.GetByUserID(ctx, apiKey.UserID)
		if err == nil {
			userRates = rates
			if userRates == nil {
				userRates = map[int64]float64{}
			}
		}
	}
	for i := range bindings {
		group := bindings[i].Group
		if group == nil && apiKey.Group != nil && apiKey.Group.ID == bindings[i].GroupID {
			group = apiKey.Group
		}
		if group == nil && s.groupRepo != nil {
			group, _ = s.groupRepo.GetByID(ctx, bindings[i].GroupID)
		}
		bindings[i].Group = group
		bindings[i].BillingRateKnown = userRates != nil && group != nil
		if group != nil {
			bindings[i].EffectiveRateMultiplier = group.RateMultiplier
		}
		if rate, ok := userRates[bindings[i].GroupID]; ok {
			bindings[i].EffectiveRateMultiplier = rate
		}
	}
	apiKey.GroupBindings = bindings
}

func (s *APIKeyService) ApplyAuthCacheEntry(key string, entry *domain.APIKeyAuthCacheEntry) (*domain.APIKey, bool, error) {
	if entry == nil {
		return nil, false, nil
	}
	if entry.NotFound {
		return nil, true, domain.ErrAPIKeyNotFound
	}
	if entry.Snapshot == nil {
		return nil, false, nil
	}
	if entry.Snapshot.Version != apiKeyAuthSnapshotVersion {
		return nil, false, nil
	}
	prototype := s.authCacheRuntimeAPIKey(entry)
	if prototype == nil {
		return nil, false, nil
	}
	apiKey := *prototype
	apiKey.Key = key
	return &apiKey, true, nil
}

func (s *APIKeyService) authCacheRuntimeAPIKey(entry *domain.APIKeyAuthCacheEntry) *domain.APIKey {
	if entry == nil || entry.Snapshot == nil {
		return nil
	}
	if prototype := entry.RuntimeAPIKey.Load(); prototype != nil {
		return prototype
	}
	entry.RuntimeMu.Lock()
	defer entry.RuntimeMu.Unlock()
	if prototype := entry.RuntimeAPIKey.Load(); prototype != nil {
		return prototype
	}
	prototype := s.SnapshotToAPIKey("", entry.Snapshot)
	if prototype != nil {
		// User, Group, compiled IP rules, and nested routing config are immutable for
		// the lifetime of an auth-cache entry. Invalidation replaces the whole entry.
		entry.RuntimeAPIKey.Store(prototype)
	}
	return prototype
}

func (s *APIKeyService) SnapshotFromAPIKey(ctx context.Context, apiKey *domain.APIKey) *domain.APIKeyAuthSnapshot {
	if apiKey == nil || apiKey.User == nil {
		return nil
	}
	snapshot := &domain.APIKeyAuthSnapshot{
		Version:          apiKeyAuthSnapshotVersion,
		APIKeyID:         apiKey.ID,
		UserID:           apiKey.UserID,
		GroupID:          apiKey.GroupID,
		Name:             apiKey.Name,
		Status:           apiKey.Status,
		IPWhitelist:      apiKey.IPWhitelist,
		IPBlacklist:      apiKey.IPBlacklist,
		Quota:            apiKey.Quota,
		QuotaUsed:        apiKey.QuotaUsed,
		ExpiresAt:        apiKey.ExpiresAt,
		ConcurrencyLimit: apiKey.ConcurrencyLimit,
		RateLimit5h:      apiKey.RateLimit5h,
		RateLimit1d:      apiKey.RateLimit1d,
		RateLimit7d:      apiKey.RateLimit7d,
		User: domain.APIKeyAuthUserSnapshot{
			ID:                         apiKey.User.ID,
			Status:                     apiKey.User.Status,
			Role:                       apiKey.User.Role,
			Balance:                    apiKey.User.Balance,
			Concurrency:                apiKey.User.Concurrency,
			SchedulingTier:             scheduler.NormalizeRequestSchedulingTier(apiKey.User.SchedulingTier),
			AllowedGroups:              apiKey.User.AllowedGroups,
			RestrictPublicGroups:       apiKey.User.RestrictPublicGroups,
			Email:                      apiKey.User.Email,
			Username:                   apiKey.User.Username,
			BalanceNotifyEnabled:       apiKey.User.BalanceNotifyEnabled,
			BalanceNotifyThresholdType: apiKey.User.BalanceNotifyThresholdType,
			BalanceNotifyThreshold:     apiKey.User.BalanceNotifyThreshold,
			BalanceNotifyExtraEmails:   apiKey.User.BalanceNotifyExtraEmails,
			TotalRecharged:             apiKey.User.TotalRecharged,
			RPMLimit:                   apiKey.User.RPMLimit,
		},
	}

	// 填充 (user, group) RPM override —— snapshot 构建时查一次 DB，后续请求零 DB 往返。
	if apiKey.GroupID != nil && *apiKey.GroupID > 0 && s.userGroupRateRepo != nil {
		override, err := s.userGroupRateRepo.GetRPMOverrideByUserAndGroup(ctx, apiKey.UserID, *apiKey.GroupID)
		if err == nil {
			snapshot.User.UserGroupRPMOverrideGroupID = *apiKey.GroupID
			snapshot.User.UserGroupRPMOverride = override
		}
		// 查询失败时保留未知分组，checkRPM 继续回源。
	}
	if apiKey.Group != nil {
		snapshot.Group = &domain.APIKeyAuthGroupSnapshot{
			ID:                              apiKey.Group.ID,
			Name:                            apiKey.Group.Name,
			Platform:                        apiKey.Group.Platform,
			IsExclusive:                     apiKey.Group.IsExclusive,
			Status:                          apiKey.Group.Status,
			SubscriptionType:                apiKey.Group.SubscriptionType,
			RateMultiplier:                  apiKey.Group.RateMultiplier,
			DailyLimitUSD:                   apiKey.Group.DailyLimitUSD,
			WeeklyLimitUSD:                  apiKey.Group.WeeklyLimitUSD,
			MonthlyLimitUSD:                 apiKey.Group.MonthlyLimitUSD,
			AllowImageGeneration:            apiKey.Group.AllowImageGeneration,
			OpenAIForceImageTool:            apiKey.Group.OpenAIForceImageTool,
			AllowBatchImageGeneration:       apiKey.Group.AllowBatchImageGeneration,
			ImageCountBilling:               apiKey.Group.ImageCountBilling,
			ImageRateIndependent:            apiKey.Group.ImageRateIndependent,
			ImageRateMultiplier:             apiKey.Group.ImageRateMultiplier,
			ImagePrice1K:                    apiKey.Group.ImagePrice1K,
			ImagePrice2K:                    apiKey.Group.ImagePrice2K,
			ImagePrice4K:                    apiKey.Group.ImagePrice4K,
			ImagePrice8K:                    apiKey.Group.ImagePrice8K,
			VideoRateIndependent:            apiKey.Group.VideoRateIndependent,
			VideoRateMultiplier:             apiKey.Group.VideoRateMultiplier,
			VideoPrice480P:                  apiKey.Group.VideoPrice480P,
			VideoPrice720P:                  apiKey.Group.VideoPrice720P,
			VideoPrice1080P:                 apiKey.Group.VideoPrice1080P,
			WebSearchPricePerCall:           apiKey.Group.WebSearchPricePerCall,
			SearchPricePer1k:                apiKey.Group.SearchPricePer1k,
			LongContextPricingEnabled:       apiKey.Group.LongContextPricingEnabled,
			DeepSeekPeakPricingDisabled:     !apiKey.Group.DeepSeekPeakPricingEnabled,
			ModelPricing:                    domain.CloneGroupModelPricing(apiKey.Group.ModelPricing),
			ClaudeCodeOnly:                  apiKey.Group.ClaudeCodeOnly,
			IsDistillationGroup:             apiKey.Group.IsDistillationGroup,
			FallbackGroupID:                 apiKey.Group.FallbackGroupID,
			FallbackGroupIDOnInvalidRequest: apiKey.Group.FallbackGroupIDOnInvalidRequest,
			ModelRouting:                    apiKey.Group.ModelRouting,
			ModelRoutingEnabled:             apiKey.Group.ModelRoutingEnabled,
			MCPXMLInject:                    apiKey.Group.MCPXMLInject,
			SupportedModelScopes:            apiKey.Group.SupportedModelScopes,
			AllowMessagesDispatch:           apiKey.Group.AllowMessagesDispatch,
			AllowLive:                       apiKey.Group.AllowLive,
			DefaultMappedModel:              apiKey.Group.DefaultMappedModel,
			MessagesDispatchModelConfig:     apiKey.Group.MessagesDispatchModelConfig,
			ModelsListConfig:                apiKey.Group.ModelsListConfig,
			ModelAllowlist:                  apiKey.Group.ModelAllowlist,
			RPMLimit:                        apiKey.Group.RPMLimit,
			MaxReasoningEffort:              apiKey.Group.MaxReasoningEffort,
			ReasoningEffortMappings:         apiKey.Group.ReasoningEffortMappings,
			MaxReasoningEffortOverLimit:     apiKey.Group.MaxReasoningEffortOverLimit,
			ForceOpenAIFast:                 apiKey.Group.ForceOpenAIFast,
			ForceOpenAIUltrafast:            apiKey.Group.ForceOpenAIUltrafast,
			FreeOpenAIFast:                  apiKey.Group.FreeOpenAIFast,
			PeakRateEnabled:                 apiKey.Group.PeakRateEnabled,
			PeakStart:                       apiKey.Group.PeakStart,
			PeakEnd:                         apiKey.Group.PeakEnd,
			PeakRateMultiplier:              apiKey.Group.PeakRateMultiplier,
			ProfitControlEnabled:            apiKey.Group.ProfitControlEnabled,
			ProfitMinMargin:                 apiKey.Group.ProfitMinMargin,
			ProfitSafetyBuffer:              apiKey.Group.ProfitSafetyBuffer,
			RequirePrivacySet:               apiKey.Group.RequirePrivacySet,
		}
	}
	if len(apiKey.GroupBindings) > 0 {
		snapshot.GroupBindings = make([]domain.APIKeyAuthGroupBindingSnapshot, 0, len(apiKey.GroupBindings))
		for i := range apiKey.GroupBindings {
			binding := apiKey.GroupBindings[i]
			snapshot.GroupBindings = append(snapshot.GroupBindings, domain.APIKeyAuthGroupBindingSnapshot{
				APIKeyGroupBinding:      binding.APIKeyGroupBinding,
				EffectiveRateMultiplier: binding.EffectiveRateMultiplier,
				BillingRateKnown:        binding.BillingRateKnown,
				Group:                   apiKeyAuthGroupSnapshotFromGroup(binding.Group),
			})
		}
	}
	return snapshot
}

func (s *APIKeyService) SnapshotToAPIKey(key string, snapshot *domain.APIKeyAuthSnapshot) *domain.APIKey {
	if snapshot == nil {
		return nil
	}
	apiKey := &domain.APIKey{
		ID:               snapshot.APIKeyID,
		UserID:           snapshot.UserID,
		GroupID:          snapshot.GroupID,
		Key:              key,
		Name:             snapshot.Name,
		Status:           snapshot.Status,
		IPWhitelist:      snapshot.IPWhitelist,
		IPBlacklist:      snapshot.IPBlacklist,
		Quota:            snapshot.Quota,
		QuotaUsed:        snapshot.QuotaUsed,
		ExpiresAt:        snapshot.ExpiresAt,
		ConcurrencyLimit: snapshot.ConcurrencyLimit,
		RateLimit5h:      snapshot.RateLimit5h,
		RateLimit1d:      snapshot.RateLimit1d,
		RateLimit7d:      snapshot.RateLimit7d,
		User: &domain.User{
			ID:                          snapshot.User.ID,
			Status:                      snapshot.User.Status,
			Role:                        snapshot.User.Role,
			Balance:                     snapshot.User.Balance,
			Concurrency:                 snapshot.User.Concurrency,
			SchedulingTier:              scheduler.NormalizeRequestSchedulingTier(snapshot.User.SchedulingTier),
			AllowedGroups:               snapshot.User.AllowedGroups,
			RestrictPublicGroups:        snapshot.User.RestrictPublicGroups,
			Email:                       snapshot.User.Email,
			Username:                    snapshot.User.Username,
			BalanceNotifyEnabled:        snapshot.User.BalanceNotifyEnabled,
			BalanceNotifyThresholdType:  snapshot.User.BalanceNotifyThresholdType,
			BalanceNotifyThreshold:      snapshot.User.BalanceNotifyThreshold,
			BalanceNotifyExtraEmails:    snapshot.User.BalanceNotifyExtraEmails,
			TotalRecharged:              snapshot.User.TotalRecharged,
			RPMLimit:                    snapshot.User.RPMLimit,
			UserGroupRPMOverride:        snapshot.User.UserGroupRPMOverride,
			UserGroupRPMOverrideGroupID: snapshot.User.UserGroupRPMOverrideGroupID,
		},
	}
	if snapshot.Group != nil {
		apiKey.Group = &domain.Group{
			ID:                              snapshot.Group.ID,
			Name:                            snapshot.Group.Name,
			Platform:                        snapshot.Group.Platform,
			IsExclusive:                     snapshot.Group.IsExclusive,
			Status:                          snapshot.Group.Status,
			Hydrated:                        true,
			SubscriptionType:                snapshot.Group.SubscriptionType,
			RateMultiplier:                  snapshot.Group.RateMultiplier,
			DailyLimitUSD:                   snapshot.Group.DailyLimitUSD,
			WeeklyLimitUSD:                  snapshot.Group.WeeklyLimitUSD,
			MonthlyLimitUSD:                 snapshot.Group.MonthlyLimitUSD,
			AllowImageGeneration:            snapshot.Group.AllowImageGeneration,
			OpenAIForceImageTool:            snapshot.Group.OpenAIForceImageTool,
			AllowBatchImageGeneration:       snapshot.Group.AllowBatchImageGeneration,
			ImageCountBilling:               snapshot.Group.ImageCountBilling,
			ImageRateIndependent:            snapshot.Group.ImageRateIndependent,
			ImageRateMultiplier:             snapshot.Group.ImageRateMultiplier,
			ImagePrice1K:                    snapshot.Group.ImagePrice1K,
			ImagePrice2K:                    snapshot.Group.ImagePrice2K,
			ImagePrice4K:                    snapshot.Group.ImagePrice4K,
			ImagePrice8K:                    snapshot.Group.ImagePrice8K,
			VideoRateIndependent:            snapshot.Group.VideoRateIndependent,
			VideoRateMultiplier:             snapshot.Group.VideoRateMultiplier,
			VideoPrice480P:                  snapshot.Group.VideoPrice480P,
			VideoPrice720P:                  snapshot.Group.VideoPrice720P,
			VideoPrice1080P:                 snapshot.Group.VideoPrice1080P,
			WebSearchPricePerCall:           snapshot.Group.WebSearchPricePerCall,
			SearchPricePer1k:                snapshot.Group.SearchPricePer1k,
			LongContextPricingEnabled:       snapshot.Group.LongContextPricingEnabled,
			DeepSeekPeakPricingEnabled:      !snapshot.Group.DeepSeekPeakPricingDisabled,
			ModelPricing:                    snapshot.Group.ModelPricing,
			ClaudeCodeOnly:                  snapshot.Group.ClaudeCodeOnly,
			IsDistillationGroup:             snapshot.Group.IsDistillationGroup,
			FallbackGroupID:                 snapshot.Group.FallbackGroupID,
			FallbackGroupIDOnInvalidRequest: snapshot.Group.FallbackGroupIDOnInvalidRequest,
			ModelRouting:                    snapshot.Group.ModelRouting,
			ModelRoutingEnabled:             snapshot.Group.ModelRoutingEnabled,
			MCPXMLInject:                    snapshot.Group.MCPXMLInject,
			SupportedModelScopes:            snapshot.Group.SupportedModelScopes,
			AllowMessagesDispatch:           snapshot.Group.AllowMessagesDispatch,
			AllowLive:                       snapshot.Group.AllowLive,
			DefaultMappedModel:              snapshot.Group.DefaultMappedModel,
			MessagesDispatchModelConfig:     snapshot.Group.MessagesDispatchModelConfig,
			ModelsListConfig:                snapshot.Group.ModelsListConfig,
			ModelAllowlist:                  snapshot.Group.ModelAllowlist,
			RPMLimit:                        snapshot.Group.RPMLimit,
			MaxReasoningEffort:              snapshot.Group.MaxReasoningEffort,
			ReasoningEffortMappings:         snapshot.Group.ReasoningEffortMappings,
			MaxReasoningEffortOverLimit:     snapshot.Group.MaxReasoningEffortOverLimit,
			ForceOpenAIFast:                 snapshot.Group.ForceOpenAIFast,
			ForceOpenAIUltrafast:            snapshot.Group.ForceOpenAIUltrafast,
			FreeOpenAIFast:                  snapshot.Group.FreeOpenAIFast,
			PeakRateEnabled:                 snapshot.Group.PeakRateEnabled,
			PeakStart:                       snapshot.Group.PeakStart,
			PeakEnd:                         snapshot.Group.PeakEnd,
			PeakRateMultiplier:              snapshot.Group.PeakRateMultiplier,
			ProfitControlEnabled:            snapshot.Group.ProfitControlEnabled,
			ProfitMinMargin:                 snapshot.Group.ProfitMinMargin,
			ProfitSafetyBuffer:              snapshot.Group.ProfitSafetyBuffer,
			RequirePrivacySet:               snapshot.Group.RequirePrivacySet,
		}
		apiKey.Group.CompileModelPricingIndex()
	}
	if len(snapshot.GroupBindings) > 0 {
		apiKey.GroupBindings = make([]domain.APIKeyRuntimeGroupBinding, 0, len(snapshot.GroupBindings))
		for i := range snapshot.GroupBindings {
			binding := snapshot.GroupBindings[i]
			apiKey.GroupBindings = append(apiKey.GroupBindings, domain.APIKeyRuntimeGroupBinding{
				APIKeyGroupBinding:      binding.APIKeyGroupBinding,
				EffectiveRateMultiplier: binding.EffectiveRateMultiplier,
				BillingRateKnown:        binding.BillingRateKnown,
				Group:                   apiKeyGroupFromAuthSnapshot(binding.Group),
			})
		}
	}
	s.compileAPIKeyIPRules(apiKey)
	return apiKey
}

func apiKeyAuthGroupSnapshotFromGroup(group *domain.Group) *domain.APIKeyAuthGroupSnapshot {
	if group == nil {
		return nil
	}
	return &domain.APIKeyAuthGroupSnapshot{
		ID:                              group.ID,
		Name:                            group.Name,
		Platform:                        group.Platform,
		IsExclusive:                     group.IsExclusive,
		Status:                          group.Status,
		SubscriptionType:                group.SubscriptionType,
		RateMultiplier:                  group.RateMultiplier,
		DailyLimitUSD:                   group.DailyLimitUSD,
		WeeklyLimitUSD:                  group.WeeklyLimitUSD,
		MonthlyLimitUSD:                 group.MonthlyLimitUSD,
		AllowImageGeneration:            group.AllowImageGeneration,
		OpenAIForceImageTool:            group.OpenAIForceImageTool,
		AllowBatchImageGeneration:       group.AllowBatchImageGeneration,
		ImageCountBilling:               group.ImageCountBilling,
		ImageRateIndependent:            group.ImageRateIndependent,
		ImageRateMultiplier:             group.ImageRateMultiplier,
		ImagePrice1K:                    group.ImagePrice1K,
		ImagePrice2K:                    group.ImagePrice2K,
		ImagePrice4K:                    group.ImagePrice4K,
		ImagePrice8K:                    group.ImagePrice8K,
		VideoRateIndependent:            group.VideoRateIndependent,
		VideoRateMultiplier:             group.VideoRateMultiplier,
		VideoPrice480P:                  group.VideoPrice480P,
		VideoPrice720P:                  group.VideoPrice720P,
		VideoPrice1080P:                 group.VideoPrice1080P,
		WebSearchPricePerCall:           group.WebSearchPricePerCall,
		SearchPricePer1k:                group.SearchPricePer1k,
		LongContextPricingEnabled:       group.LongContextPricingEnabled,
		DeepSeekPeakPricingDisabled:     !group.DeepSeekPeakPricingEnabled,
		ModelPricing:                    domain.CloneGroupModelPricing(group.ModelPricing),
		ClaudeCodeOnly:                  group.ClaudeCodeOnly,
		IsDistillationGroup:             group.IsDistillationGroup,
		FallbackGroupID:                 group.FallbackGroupID,
		FallbackGroupIDOnInvalidRequest: group.FallbackGroupIDOnInvalidRequest,
		ModelRouting:                    group.ModelRouting,
		ModelRoutingEnabled:             group.ModelRoutingEnabled,
		MCPXMLInject:                    group.MCPXMLInject,
		SupportedModelScopes:            group.SupportedModelScopes,
		AllowMessagesDispatch:           group.AllowMessagesDispatch,
		AllowLive:                       group.AllowLive,
		DefaultMappedModel:              group.DefaultMappedModel,
		MessagesDispatchModelConfig:     group.MessagesDispatchModelConfig,
		ModelsListConfig:                group.ModelsListConfig,
		ModelAllowlist:                  group.ModelAllowlist,
		RPMLimit:                        group.RPMLimit,
		MaxReasoningEffort:              group.MaxReasoningEffort,
		ReasoningEffortMappings:         group.ReasoningEffortMappings,
		MaxReasoningEffortOverLimit:     group.MaxReasoningEffortOverLimit,
		ForceOpenAIFast:                 group.ForceOpenAIFast,
		ForceOpenAIUltrafast:            group.ForceOpenAIUltrafast,
		FreeOpenAIFast:                  group.FreeOpenAIFast,
		PeakRateEnabled:                 group.PeakRateEnabled,
		PeakStart:                       group.PeakStart,
		PeakEnd:                         group.PeakEnd,
		PeakRateMultiplier:              group.PeakRateMultiplier,
		ProfitControlEnabled:            group.ProfitControlEnabled,
		ProfitMinMargin:                 group.ProfitMinMargin,
		ProfitSafetyBuffer:              group.ProfitSafetyBuffer,
		RequirePrivacySet:               group.RequirePrivacySet,
	}
}

func apiKeyGroupFromAuthSnapshot(snapshot *domain.APIKeyAuthGroupSnapshot) *domain.Group {
	if snapshot == nil {
		return nil
	}
	group := &domain.Group{
		ID:                              snapshot.ID,
		Name:                            snapshot.Name,
		Platform:                        snapshot.Platform,
		IsExclusive:                     snapshot.IsExclusive,
		Status:                          snapshot.Status,
		Hydrated:                        true,
		SubscriptionType:                snapshot.SubscriptionType,
		RateMultiplier:                  snapshot.RateMultiplier,
		DailyLimitUSD:                   snapshot.DailyLimitUSD,
		WeeklyLimitUSD:                  snapshot.WeeklyLimitUSD,
		MonthlyLimitUSD:                 snapshot.MonthlyLimitUSD,
		AllowImageGeneration:            snapshot.AllowImageGeneration,
		OpenAIForceImageTool:            snapshot.OpenAIForceImageTool,
		AllowBatchImageGeneration:       snapshot.AllowBatchImageGeneration,
		ImageCountBilling:               snapshot.ImageCountBilling,
		ImageRateIndependent:            snapshot.ImageRateIndependent,
		ImageRateMultiplier:             snapshot.ImageRateMultiplier,
		ImagePrice1K:                    snapshot.ImagePrice1K,
		ImagePrice2K:                    snapshot.ImagePrice2K,
		ImagePrice4K:                    snapshot.ImagePrice4K,
		ImagePrice8K:                    snapshot.ImagePrice8K,
		VideoRateIndependent:            snapshot.VideoRateIndependent,
		VideoRateMultiplier:             snapshot.VideoRateMultiplier,
		VideoPrice480P:                  snapshot.VideoPrice480P,
		VideoPrice720P:                  snapshot.VideoPrice720P,
		VideoPrice1080P:                 snapshot.VideoPrice1080P,
		WebSearchPricePerCall:           snapshot.WebSearchPricePerCall,
		SearchPricePer1k:                snapshot.SearchPricePer1k,
		LongContextPricingEnabled:       snapshot.LongContextPricingEnabled,
		DeepSeekPeakPricingEnabled:      !snapshot.DeepSeekPeakPricingDisabled,
		ModelPricing:                    snapshot.ModelPricing,
		ClaudeCodeOnly:                  snapshot.ClaudeCodeOnly,
		IsDistillationGroup:             snapshot.IsDistillationGroup,
		FallbackGroupID:                 snapshot.FallbackGroupID,
		FallbackGroupIDOnInvalidRequest: snapshot.FallbackGroupIDOnInvalidRequest,
		ModelRouting:                    snapshot.ModelRouting,
		ModelRoutingEnabled:             snapshot.ModelRoutingEnabled,
		MCPXMLInject:                    snapshot.MCPXMLInject,
		SupportedModelScopes:            snapshot.SupportedModelScopes,
		AllowMessagesDispatch:           snapshot.AllowMessagesDispatch,
		AllowLive:                       snapshot.AllowLive,
		DefaultMappedModel:              snapshot.DefaultMappedModel,
		MessagesDispatchModelConfig:     snapshot.MessagesDispatchModelConfig,
		ModelsListConfig:                snapshot.ModelsListConfig,
		ModelAllowlist:                  snapshot.ModelAllowlist,
		RPMLimit:                        snapshot.RPMLimit,
		MaxReasoningEffort:              snapshot.MaxReasoningEffort,
		ReasoningEffortMappings:         snapshot.ReasoningEffortMappings,
		MaxReasoningEffortOverLimit:     snapshot.MaxReasoningEffortOverLimit,
		ForceOpenAIFast:                 snapshot.ForceOpenAIFast,
		ForceOpenAIUltrafast:            snapshot.ForceOpenAIUltrafast,
		FreeOpenAIFast:                  snapshot.FreeOpenAIFast,
		PeakRateEnabled:                 snapshot.PeakRateEnabled,
		PeakStart:                       snapshot.PeakStart,
		PeakEnd:                         snapshot.PeakEnd,
		PeakRateMultiplier:              snapshot.PeakRateMultiplier,
		ProfitControlEnabled:            snapshot.ProfitControlEnabled,
		ProfitMinMargin:                 snapshot.ProfitMinMargin,
		ProfitSafetyBuffer:              snapshot.ProfitSafetyBuffer,
		RequirePrivacySet:               snapshot.RequirePrivacySet,
	}
	group.CompileModelPricingIndex()
	return group
}
