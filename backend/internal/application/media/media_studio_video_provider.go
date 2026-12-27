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
	provider := map[string]any{
		"reference_urls_only": true,
		"min_images":          rules.MinImages,
		"no_video_reference":  rules.NoVideo,
		"min_duration":        rules.MinSeconds,
		"max_duration":        min(rules.MaxSeconds, domain.ThirdPartyVideoMaxDurationSeconds),
		"resolution":          rules.Resolution,
		"max_images":          rules.MaxImages,
		"max_videos":          rules.MaxVideos,
		"max_audios":          rules.MaxAudios,
		"max_total_files":     rules.MaxReferences,
		"max_prompt_chars":    rules.MaxPromptChars,
	}
	limits["video_provider"] = provider
	return limits
}

func arkVideoLimits(configured map[string]any, model string) map[string]any {
	limits := make(map[string]any, len(configured)+1)
	maps.Copy(limits, configured)
	rules := mediaprotocol.SeedanceReferenceLimits(model)
	limits["video_provider"] = map[string]any{
		"reference_urls_only": false, "min_images": 0, "no_video_reference": false,
		"min_duration": 4, "max_duration": mediaprotocol.SeedanceMaxSeconds(model), "resolution": "",
		"max_images": rules.MaxImages, "max_videos": rules.MaxVideos, "max_audios": rules.MaxAudios,
		"max_total_files": rules.MaxReferences, "max_prompt_chars": rules.MaxPromptChars,
		"audio_requires_visual": rules.AudioRequiresVisual,
	}
	return limits
}

// Load exactly the rules needed by this list or estimate, once per request.
func (s *MediaStudioService) studioChannelVideoLimits(ctx context.Context, group *MediaStudioGroupOption, models []string) (map[string]map[string]any, error) {
	if s.gatewayService == nil || group.MediaType != "video" {
		return nil, nil
	}
	rules, err := s.gatewayService.VideoRulesForGroup(ctx, group.GroupID)
	if err != nil {
		return nil, err
	}
	var configured []string
	for _, model := range models {
		if rules.HasModel(model) {
			configured = append(configured, model)
		}
	}
	if len(configured) == 0 {
		return nil, nil
	}
	var targets map[string]string
	if resolver, ok := s.modelCatalog.(interface {
		StudioVideoTargets(context.Context, int64, []string) (map[string]string, error)
	}); ok && group.Platform == domain.PlatformComposite {
		targets, err = resolver.StudioVideoTargets(ctx, group.GroupID, configured)
		if err != nil {
			return nil, err
		}
	}
	limits := make(map[string]map[string]any, len(configured))
	for _, model := range configured {
		platform := group.Platform
		if platform == domain.PlatformComposite {
			platform = targets[model]
			if platform == "" {
				platform, err = s.studioVideoFallback(ctx, model)
				if err != nil {
					return nil, err
				}
			}
		}
		limits[model] = rules.Limits(platform, model)
	}
	return limits, nil
}

// Mirror the generic generations endpoint when the resolver leaves a pool
// or an unknown alias without a single target.
func (s *MediaStudioService) studioVideoFallback(ctx context.Context, model string) (string, error) {
	if s.customModelCapabilities != nil {
		kind, _, err := s.customModelCapabilities.ResolveVideoAPIType(ctx, model)
		if err != nil {
			return "", err
		}
		switch kind {
		case "agnes":
			return domain.PlatformOpenAI, nil
		case "multimodal", domain.ThirdPartyVideoProtocol:
			return domain.PlatformMultimodal, nil
		case "grok":
			return domain.PlatformGrok, nil
		}
	}
	return domain.PlatformGrok, nil
}
