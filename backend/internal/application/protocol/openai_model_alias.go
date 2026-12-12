package protocol

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func IsOpenAIReasoningOnlyModel(model string) bool {
	return domain.IsOpenAIGPT63Model(model) || domain.IsOpenAIGPT6AstraModel(model) || domain.IsOpenAIGPT61SolModel(model) || domain.IsOpenAIGPT62Model(model)
}
