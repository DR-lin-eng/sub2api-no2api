package routing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
)

func IsClaude55SignedThinkingModel(model string) bool {
	return claude.IsOpus55(model) || claude.IsSonnet55(model) || claude.IsHaiku55(model) || claude.IsFable52(model) || claude.IsMythos52(model)
}
