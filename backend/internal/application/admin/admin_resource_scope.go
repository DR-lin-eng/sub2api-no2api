package admin

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/adminaccess"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// AdminResourceScopeService projects accounts and groups onto the ownership
// facts that admin API key resource rules are evaluated against.
type AdminResourceScopeService struct {
	accountRepo ports.AccountRepository
	groupRepo   ports.GroupRepository
}

func NewAdminResourceScopeService(accountRepo ports.AccountRepository, groupRepo ports.GroupRepository) *AdminResourceScopeService {
	return &AdminResourceScopeService{accountRepo: accountRepo, groupRepo: groupRepo}
}

// AccountScopes resolves every requested account in one query. A missing
// account is omitted so callers can fail closed on a length mismatch.
func (s *AdminResourceScopeService) AccountScopes(ctx context.Context, ids []int64) (map[int64]adminaccess.Account, error) {
	out := make(map[int64]adminaccess.Account, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	// Lookups run without the caller's policy so the decision is made on the
	// real ownership of the account instead of a pre-filtered view.
	accounts, err := s.accountRepo.GetByIDs(context.WithoutCancel(adminaccess.WithoutPolicy(ctx)), ids)
	if err != nil {
		return nil, err
	}
	for _, account := range accounts {
		if account == nil {
			continue
		}
		out[account.ID] = adminaccess.Account{
			ID: account.ID, GroupIDs: append([]int64(nil), account.GroupIDs...),
			Type: account.Type, Platform: account.Platform,
		}
	}
	return out, nil
}

// GroupPlatform returns the platform of a group for group-level rules.
func (s *AdminResourceScopeService) GroupPlatform(ctx context.Context, id int64) (string, error) {
	group, err := s.groupRepo.GetByID(adminaccess.WithoutPolicy(ctx), id)
	if err != nil {
		return "", err
	}
	return group.Platform, nil
}
