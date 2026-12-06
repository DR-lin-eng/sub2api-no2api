package protocol

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const (
	OpenAIResponsesEndpoint          = "/v1/responses"
	openAIResponsesCompactEndpoint   = "/v1/responses/compact"
	ResponsesLiteHeader              = "X-OpenAI-Internal-Codex-Responses-Lite"
	ResponsesLiteHeaderKey           = "x-openai-internal-codex-responses-lite"
	ResponsesLiteWSMetadataKey       = "ws_request_header_x_openai_internal_codex_responses_lite"
	imageGenerationPermissionMessage = "Image generation is not enabled for this group"
)

// ImageGenerationPermissionMessage returns the stable end-user error text for disabled groups.
func ImageGenerationPermissionMessage() string {
	return imageGenerationPermissionMessage
}

// GroupAllowsImageGeneration preserves ungrouped-key behavior and enforces the flag when a group is present.
func GroupAllowsImageGeneration(group *domain.Group) bool {
	return group == nil || group.AllowImageGeneration
}

// GroupAllowsMediaStudioGeneration applies media-studio's model-scoped route
// policy without requiring the legacy group-wide image flag. Ordinary API
// keys continue to use GroupAllowsImageGeneration unchanged.
func GroupAllowsMediaStudioGeneration(apiKey *domain.APIKey, mediaType string) bool {
	if apiKey == nil {
		return false
	}
	if GroupAllowsImageGeneration(apiKey.Group) {
		return true
	}
	mediaType = NormalizeMediaStudioMediaType(mediaType)
	if mediaType == "" {
		return false
	}
	groupID := int64(0)
	if apiKey.GroupID != nil {
		groupID = *apiKey.GroupID
	} else if apiKey.Group != nil {
		groupID = apiKey.Group.ID
	}
	if groupID <= 0 {
		return false
	}
	return IsMediaStudioAPIKey(apiKey, groupID)
}

func GetAPIKeyFromContext(c interface{ Get(string) (any, bool) }) *domain.APIKey {
	if c == nil {
		return nil
	}
	v, exists := c.Get("api_key")
	if !exists {
		return nil
	}
	apiKey, _ := v.(*domain.APIKey)
	return apiKey
}

func ApiKeyGroup(apiKey *domain.APIKey) *domain.Group {
	if apiKey == nil {
		return nil
	}
	return apiKey.Group
}
