package identity

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// GetBillingGroupInfo loads localized group display text for /v1/sub2api/billing?include=group.
func (s *APIKeyService) GetBillingGroupInfo(ctx context.Context, groupID int64, acceptLanguage string) (*domain.BillingGroupInfo, error) {
	group, err := s.groupRepo.GetByIDLite(ctx, groupID)
	if err != nil {
		return nil, err
	}
	name, description := group.I18n.Localize(acceptLanguage, group.Name, group.Description)
	return &domain.BillingGroupInfo{Name: name, Description: description}, nil
}
