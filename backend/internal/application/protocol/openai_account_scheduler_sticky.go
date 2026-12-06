package protocol

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func OpenAIAccountSchedulingPriority(account *domain.Account) int {
	if account == nil {
		return 0
	}
	return account.Priority
}
