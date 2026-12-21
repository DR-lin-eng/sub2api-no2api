package routing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/typesafe"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/geminicli"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
)

func DefaultModelsListCandidateIDs(platform string) []string {
	switch platform {
	case domain.PlatformOpenAI:
		return openai.DefaultModelIDs()
	case domain.PlatformGemini:
		ids := make([]string, 0, len(geminicli.DefaultModels))
		for _, model := range geminicli.DefaultModels {
			ids = append(ids, model.ID)
		}
		return ids
	case domain.PlatformAntigravity:
		models := antigravity.DefaultModels()
		ids := make([]string, 0, len(models))
		for _, model := range models {
			ids = append(ids, model.ID)
		}
		return ids
	case domain.PlatformGrok:
		return xai.DefaultModelIDs()
	case domain.PlatformKimi:
		return []string{"kimi-k3.1-pro", "kimi-k3.1-pro-highspeed", "kimi-k3", "kimi-k2.7-code", "kimi-k2.7-code-highspeed", "kimi-k2.6"}
	case domain.PlatformZhipu:
		return []string{"glm-5.3", "glm-5.3-flash", "glm-5.3-flashx", "glm-5.2", "glm-5.1", "glm-5", "glm-4.7", "glm-4.6"}
	case domain.PlatformDeepseek:
		return []string{"deepseek-flash", "deepseek-v4-pro", "deepseek-v4-flash", "deepseek-v4-flash-vision-exp"}
	case domain.PlatformMiniMax:
		return []string{"MiniMax-M3", "MiniMax-M3.1-Flash", "MiniMax-M2.7", "MiniMax-M2.5"}
	case domain.PlatformOllamaCloud:
		return domain.DefaultOllamaCloudModelIDs()
	case domain.PlatformTypeSafe:
		return []string{typesafe.JevLatestModel}
	case domain.PlatformOpenCodeGo:
		return DefaultOpenCodeGoModelIDs()
	case domain.PlatformCommandCode:
		return DefaultCommandCodeModelIDs()
	case domain.PlatformCline:
		return DefaultClineModelIDs()
	case domain.PlatformMultimodal:
		return DefaultMultimodalModelIDs()
	case domain.PlatformComposite:
		return CompositeDefaultModelsListCandidateIDs()
	default:
		ids := make([]string, 0, len(claude.DefaultModels))
		for _, model := range claude.DefaultModels {
			ids = append(ids, model.ID)
		}
		return ids
	}
}

func CompositeDefaultModelsListCandidateIDs() []string {
	seen := make(map[string]struct{})
	ids := make([]string, 0)
	for _, platform := range []string{
		domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformOpenAI, domain.PlatformAntigravity, domain.PlatformGrok,
		domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline,
		domain.PlatformMultimodal,
	} {
		for _, id := range DefaultModelsListCandidateIDs(platform) {
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	return ids
}
