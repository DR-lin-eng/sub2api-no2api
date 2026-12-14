package config

import (
	"fmt"
	"regexp"
	"strings"
)

// Only fixed HTTPS DNS origins can provide executable application code.
// In particular, do not allow paths, wildcards, ports or browser URL normalization.
var frontendAssetHost = regexp.MustCompile(`^https://([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

func NormalizeFrontendAssetOrigin(value string) (string, error) {
	origin := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), "/")
	if len(origin) > len("https://")+253 || !frontendAssetHost.MatchString(origin) {
		return "", fmt.Errorf("expected an HTTPS origin with a DNS name and no path")
	}
	return origin, nil
}

func validateFrontendAssetOrigins(cfg *Config) error {
	if len(cfg.Server.FrontendAssetOrigins) > 16 {
		return fmt.Errorf("server.frontend_asset_origins: at most 16 additional origins are allowed")
	}
	for i, raw := range cfg.Server.FrontendAssetOrigins {
		normalized, err := NormalizeFrontendAssetOrigin(raw)
		if err != nil {
			return fmt.Errorf("server.frontend_asset_origins[%d]: %w", i, err)
		}
		cfg.Server.FrontendAssetOrigins[i] = normalized
	}
	return nil
}
