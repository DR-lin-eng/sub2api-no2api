package admin

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// ModelRoutedProviderLabel is the human label used in model-routed errors.
func ModelRoutedProviderLabel(platform string) string {
	switch strings.TrimSpace(platform) {
	case domain.PlatformCommandCode:
		return "Command Code"
	case domain.PlatformCline:
		return "Cline"
	default:
		return "OpenCode"
	}
}
