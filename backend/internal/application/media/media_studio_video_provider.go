package media

import (
	"context"
	"maps"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
)

// Optional to preserve integrations that only provide a list of model IDs.
type mediaVideoCatalog interface {
	GetAvailableModelsWithVideoSources(context.Context, *int64, string) ([]string, gatewaycore.VideoSources)
}

// The model resolver owns an immutable snapshot. Overlay protocol constraints
// on a copy and let the browser intersect them with administrator limits.
func thirdPartyVideoLimits(configured map[string]any, rules mediaprotocol.ThirdPartyVideoRules) map[string]any {
	limits := make(map[string]any, len(configured)+1)
	maps.Copy(limits, configured)
	limits["video_provider"] = map[string]any{
		"reference_urls_only": true,
		"min_images":          rules.MinImages,
		"no_video_reference":  rules.NoVideo,
		"min_duration":        rules.MinSeconds,
		"max_duration":        min(rules.MaxSeconds, domain.ThirdPartyVideoMaxDurationSeconds),
		"resolution":          rules.Resolution,
	}
	return limits
}
