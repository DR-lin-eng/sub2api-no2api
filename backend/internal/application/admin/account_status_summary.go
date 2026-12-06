package admin

import (
	"context"
	"fmt"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func (s *adminServiceImpl) GetAccountStatusSummary(
	ctx context.Context,
	filter domain.AccountStatusSummaryFilter,
) (*domain.AccountStatusSummary, error) {
	repo, ok := s.accountRepo.(ports.AccountStatusSummaryRepository)
	if !ok {
		return nil, fmt.Errorf("account repository does not support status summary")
	}
	return repo.GetAccountStatusSummary(ctx, filter)
}
