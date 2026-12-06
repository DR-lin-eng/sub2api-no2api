package protocol

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func IsMediaStudioAPIKey(apiKey *domain.APIKey, groupID int64) bool {
	if apiKey == nil || groupID <= 0 || !domain.InternalIsMediaStudioAPIKeyName(apiKey.Name) {
		return false
	}
	if apiKey.GroupID != nil {
		return *apiKey.GroupID == groupID
	}
	return apiKey.Group != nil && apiKey.Group.ID == groupID
}

func NormalizeMediaStudioMediaType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "image", "images":
		return "image"
	case "video", "videos":
		return "video"
	case "audio", "audios":
		return "audio"
	case "chat", "text":
		return "chat"
	default:
		return ""
	}
}
