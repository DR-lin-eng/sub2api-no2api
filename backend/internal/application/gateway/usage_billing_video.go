package gateway

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func (s *OpenAIGatewayService) videoBalanceRepository() ports.VideoBalanceHoldRepository {
	if s == nil {
		return nil
	}
	repo, _ := s.usageBillingRepo.(ports.VideoBalanceHoldRepository)
	return repo
}
