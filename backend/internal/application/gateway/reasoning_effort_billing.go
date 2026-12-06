package gateway

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func openAIBillingReasoningEffort(result *domain.OpenAIForwardResult) string {
	if result == nil || result.ReasoningEffort == nil {
		return ""
	}
	return *result.ReasoningEffort
}
