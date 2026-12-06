package settings

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
)

// DefaultOpenAIOAuthForceRelayBaseURL is prefilled in the administrator
// settings form but remains disabled until explicitly enabled.
const DefaultOpenAIOAuthForceRelayBaseURL = "https://codex-relay.oaifree.com/backend-api/codex"

func ValidateOpenAIOAuthCustomRelayBaseURL(raw string, cfg *config.Config) (string, error) {
	if cfg == nil {
		return urlvalidator.ValidateURLFormat(raw, true)
	}
	if !cfg.Security.URLAllowlist.Enabled {
		return urlvalidator.ValidateURLFormat(raw, cfg.Security.URLAllowlist.AllowInsecureHTTP)
	}
	var allowlist config.URLAllowlistConfig
	if cfg != nil {
		allowlist = cfg.Security.URLAllowlist
	}
	return urlvalidator.ValidateHTTPSURL(raw, urlvalidator.ValidationOptions{
		AllowedHosts:     allowlist.UpstreamHosts,
		RequireAllowlist: true,
		AllowPrivate:     allowlist.AllowPrivateHosts,
	})
}
