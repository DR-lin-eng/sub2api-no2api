package admin

import (
	"context"
	"errors"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

type stubOpenAIAccountRepo struct {
	ports.AccountRepository
	accounts []domain.Account
	getErr   error
	listErr  error
}

func (r stubOpenAIAccountRepo) ListSchedulableUngroupedByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	return r.ListSchedulableByPlatform(ctx, platform)
}

func (r stubOpenAIAccountRepo) ListSchedulableByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	var result []domain.Account
	for _, acc := range r.accounts {
		if acc.Platform == platform {
			result = append(result, acc)
		}
	}
	return result, nil
}

func (r stubOpenAIAccountRepo) ListSchedulableByGroupIDAndPlatform(ctx context.Context, groupID int64, platform string) ([]domain.Account, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	var result []domain.Account
	for _, acc := range r.accounts {
		if acc.Platform == platform {
			result = append(result, acc)
		}
	}
	return result, nil
}

func (r stubOpenAIAccountRepo) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	for i := range r.accounts {
		if r.accounts[i].ID == id {
			return &r.accounts[i], nil
		}
	}
	return nil, errors.New("account not found")
}
