package routing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
)

func IsClaude55SignedThinkingModel(model string) bool {
	return claude.SignedThinkingModelID(model) != ""
}
