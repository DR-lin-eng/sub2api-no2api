package gateway

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func requiresResponsesForToolCalls(model string) bool {
	return domain.ResponsesToolModelBase(model) != ""
}
