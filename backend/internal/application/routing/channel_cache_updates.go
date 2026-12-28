package routing

import (
	"context"
	"log/slog"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

func ProvideChannelService(repo ports.ChannelRepository, groupRepo ports.GroupRepository, auth ports.APIKeyAuthCacheInvalidator, pricing ChannelFallbackPricingReader, bus ports.ChannelCachePubSub, billing ChannelCNYDisplayPricingReader, customModels *catalog.CustomModelConfigService) *ChannelService {
	s := NewChannelService(repo, groupRepo, auth, pricing)
	s.plazaCustomModels = customModels
	billing = nilcontract.Normalize(billing)
	if billing != nil {
		s.cnyDisplayPricing = billing.CNYOfficialPricing
		s.seedancePricing = billing.SeedanceVideoPricing
	}
	s.cachePubSub = bus
	if bus != nil {
		s.stopCacheUpdates = bus.SubscribeUpdates(s.clearCache)
	}
	return s
}

// clearCache never publishes, so receiving our own notification cannot loop.
func (s *ChannelService) clearCache() {
	s.cacheMu.Lock()
	s.cacheGeneration++
	s.cache.Store((*ChannelCache)(nil))
	s.cacheMu.Unlock()
	s.cacheSF.Forget("channel_cache")
	s.InvalidatePlazaCache()
}

func (s *ChannelService) notifyCacheUpdate() {
	if s.cachePubSub == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.cachePubSub.NotifyUpdate(ctx); err != nil {
		slog.Warn("channel cache invalidation publish failed", "error", err)
	}
}

func (s *ChannelService) Stop() {
	if s == nil {
		return
	}
	s.stopCacheOnce.Do(func() {
		if s.stopCacheUpdates != nil {
			s.stopCacheUpdates()
		}
	})
}

type ChannelCNYDisplayPricingReader interface {
	CNYOfficialPricing(string) *domain.ModelPricing
	SeedanceVideoPricing(string, string, bool) (*domain.ModelPricing, string)
}
