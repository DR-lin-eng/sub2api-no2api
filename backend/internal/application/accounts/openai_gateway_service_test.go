package accounts

import (
	"context"
	"errors"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

type snapshotUpdateAccountRepo struct {
	stubOpenAIAccountRepo
	updateExtraCalls chan map[string]any
}

func (r *snapshotUpdateAccountRepo) UpdateExtra(ctx context.Context, id int64, updates map[string]any) error {
	if r.updateExtraCalls != nil {
		copied := make(map[string]any, len(updates))
		for k, v := range updates {
			copied[k] = v
		}
		r.updateExtraCalls <- copied
	}
	return nil
}

func (r *snapshotUpdateAccountRepo) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	return r.stubOpenAIAccountRepo.GetByID(ctx, id)
}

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
