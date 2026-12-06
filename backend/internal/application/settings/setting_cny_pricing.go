package settings

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const (
	cnyPricingCacheTTL  = 10 * time.Second
	cnyPricingDBTimeout = 3 * time.Second
)

type cachedCNYPricing struct {
	value     bool
	expiresAt int64
}

// IsCNModelCNYPricingEnabled reports whether Chinese provider models bill with
// RMB list prices (default on). It runs on the billing hot path, so repository
// reads are bounded to one refresh per TTL; failures keep the last value.
func (s *SettingService) IsCNModelCNYPricingEnabled() bool {
	if s == nil || s.settingRepo == nil {
		return true
	}
	if cached := s.cnyPricingCache.Load(); cached != nil && time.Now().UnixNano() < cached.expiresAt {
		return cached.value
	}
	value, _, _ := s.cnyPricingSF.Do("cny_pricing", func() (any, error) {
		gen := s.cnyPricingGen.Load()
		ctx, cancel := context.WithTimeout(context.Background(), cnyPricingDBTimeout)
		defer cancel()
		enabled := true
		raw, err := s.settingRepo.GetValue(ctx, SettingKeyCNModelCNYPricingEnabled)
		switch {
		case err == nil:
			enabled = raw != "false"
		case errors.Is(err, domain.ErrSettingNotFound):
		default:
			slog.Warn("load cn_model_cny_pricing_enabled failed, keeping last value", "error", err)
			if previous := s.cnyPricingCache.Load(); previous != nil {
				enabled = previous.value
			}
		}
		return s.StoreCNYPricingIfCurrent(gen, enabled), nil
	})
	enabled, _ := value.(bool)
	return enabled
}

func (s *SettingService) storeCNYPricingCache(enabled bool) {
	s.cnyPricingCache.Store(&cachedCNYPricing{value: enabled, expiresAt: time.Now().Add(cnyPricingCacheTTL).UnixNano()})
}

// storeCNYPricingIfCurrent drops a refresh that started before an admin save,
// so a stale repository read cannot overwrite the saved value.
func (s *SettingService) StoreCNYPricingIfCurrent(gen uint64, enabled bool) bool {
	s.cnyPricingMu.Lock()
	defer s.cnyPricingMu.Unlock()
	if s.cnyPricingGen.Load() != gen {
		if cached := s.cnyPricingCache.Load(); cached != nil {
			return cached.value
		}
		return enabled
	}
	s.storeCNYPricingCache(enabled)
	return enabled
}

func (s *SettingService) PublishCNYPricing(enabled bool) {
	s.cnyPricingMu.Lock()
	defer s.cnyPricingMu.Unlock()
	s.cnyPricingGen.Add(1)
	s.storeCNYPricingCache(enabled)
}
