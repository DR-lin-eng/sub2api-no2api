package settings

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

const (
	defaultChinaAssetOrigin  = "https://sub2apicdnjs.linzefeng.top"
	defaultGlobalAssetOrigin = "https://sub2apiword.chatapi.dpdns.org"
)

func defaultFrontendAssets() domain.FrontendAssets {
	return domain.FrontendAssets{ChinaOrigin: defaultChinaAssetOrigin, GlobalOrigin: defaultGlobalAssetOrigin, UnknownRegion: domain.FrontendAssetLocal}
}

func (s *SettingService) frontendAssetOrigins() []string {
	origins := []string{defaultChinaAssetOrigin, defaultGlobalAssetOrigin}
	if s.cfg != nil {
		for _, raw := range s.cfg.Server.FrontendAssetOrigins {
			if origin, err := config.NormalizeFrontendAssetOrigin(raw); err == nil && !slices.Contains(origins, origin) {
				origins = append(origins, origin)
			}
		}
	}
	return origins
}

// Validate both writes and reads. A removed deployment permission must never
// survive through an old database value or a settings import.
func (s *SettingService) NormalizeFrontendAssets(a domain.FrontendAssets) (domain.FrontendAssets, error) {
	if a.ChinaOrigin == "" {
		a.ChinaOrigin = defaultChinaAssetOrigin
	}
	if a.GlobalOrigin == "" {
		a.GlobalOrigin = defaultGlobalAssetOrigin
	}
	if a.UnknownRegion == "" {
		a.UnknownRegion = domain.FrontendAssetLocal
	}
	switch a.UnknownRegion {
	case domain.FrontendAssetLocal, domain.FrontendRegionChina, domain.FrontendRegionGlobal:
	default:
		return domain.FrontendAssets{}, errors.New("invalid frontend asset region")
	}
	allowed := s.frontendAssetOrigins()
	for _, source := range []*string{&a.ChinaOrigin, &a.GlobalOrigin} {
		if *source == domain.FrontendAssetLocal {
			continue
		}
		origin, err := config.NormalizeFrontendAssetOrigin(*source)
		if err != nil || !slices.Contains(allowed, origin) {
			return domain.FrontendAssets{}, errors.New("frontend asset origin is not approved by this deployment")
		}
		*source = origin
	}
	return a, nil
}

func (s *SettingService) parseFrontendAssets(settings map[string]string) domain.FrontendAssets {
	raw := settings[domain.SettingKeyFrontendAssets]
	var a domain.FrontendAssets
	if raw == "" || json.Unmarshal([]byte(raw), &a) != nil {
		return defaultFrontendAssets()
	}
	normalized, err := s.NormalizeFrontendAssets(a)
	if err != nil {
		return defaultFrontendAssets()
	}
	return normalized
}

func (s *SettingService) writeFrontendAssets(updates map[string]string, value domain.FrontendAssets) error {
	normalized, err := s.NormalizeFrontendAssets(value)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	updates[domain.SettingKeyFrontendAssets] = string(encoded)
	return nil
}

// FrontendAssetSettings exposes a server-only part of the same settings snapshot.
// It is deliberately excluded from the public JSON and window.__APP_CONFIG__.
func (p *PublicSettingsInjectionPayload) FrontendAssetSettings() domain.FrontendAssets {
	return p.frontendAssets
}
