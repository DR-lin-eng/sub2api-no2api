package tokenrefresh

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func ShouldSkipOpenAIPrivacyEnsure(extra map[string]any) bool {
	if extra == nil {
		return false
	}
	raw, ok := extra["privacy_mode"]
	if !ok {
		return false
	}
	mode, _ := raw.(string)
	mode = strings.TrimSpace(mode)
	return mode != domain.PrivacyModeFailed && mode != domain.PrivacyModeCFBlocked
}
