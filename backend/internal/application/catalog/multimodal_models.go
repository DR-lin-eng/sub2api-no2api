package catalog

import (
	"context"
	"slices"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
)

// VideoCapabilityLookup pins the same exact/longest-prefix rules as Studio
// for a whole directory build. An explicit non-video configuration takes
// precedence over family guesses.
type VideoCapabilityLookup func(model string) (video, configured bool)

func (s *CustomModelConfigService) VideoCapabilities(ctx context.Context) (VideoCapabilityLookup, error) {
	runtime, err := s.runtime(ctx)
	if err != nil || runtime == nil || !runtime.enabled {
		return nil, err
	}
	return func(model string) (bool, bool) {
		config := runtime.match(model)
		if config == nil {
			return false, false
		}
		return hasCustomModelCapability(config.Capabilities, "video"), true
	}, nil
}

// MultimodalModelIDs projects a prepared account catalog. Explicit keys hide
// provider IDs even when every key is a wildcard. An empty snapshot is final.
func MultimodalModelIDs(account *domain.Account, mapping map[string]string, snapshot *modelcatalog.Snapshot) []string {
	if len(mapping) > 0 {
		ids := make([]string, 0, len(mapping))
		for id := range mapping {
			if modelcatalog.ValidMediaID(id) {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		return ids
	}
	if snapshot != nil {
		ids := make([]string, 0, len(snapshot.Models))
		for id := range snapshot.Models {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		return ids
	}
	if ids := account.SeedanceModelDefaults(); len(ids) > 0 {
		return ids
	}
	return []string{}
}

// IsBuiltInVideoModel is the Studio family fallback for missing output
// declarations. It never grants access or selects a price.
func IsBuiltInVideoModel(model string) bool {
	normalized := strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(normalized, "grok-imagine-video") || strings.Contains(normalized, "seedance")
}

// SeedanceTarget resolves only the release eligible for provider pricing.
// Mapped endpoint IDs never become client-visible model names.
func SeedanceTarget(account *domain.Account, public, mapped string) string {
	if account.IsThirdPartyVideoProvider() {
		return mediaprotocol.ThirdPartySeedancePriceModel(public, mapped)
	}
	if !account.IsArkMediaAccount() {
		return ""
	}
	mapped = strings.TrimSpace(mapped)
	if mediaprotocol.SeedanceVersion(mapped) != "" {
		return mapped
	}
	if strings.HasPrefix(mapped, "ep-") && mediaprotocol.SeedanceVersion(public) != "" {
		return public
	}
	return ""
}
