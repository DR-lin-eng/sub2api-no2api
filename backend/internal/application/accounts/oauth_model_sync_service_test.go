package accounts

import (
	"context"
	"sync"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type oauthModelSyncRepoStub struct {
	accounts []domain.Account

	mu      sync.Mutex
	updates map[int64]map[string]any
}

func (r *oauthModelSyncRepoStub) ListByPlatform(_ context.Context, platform string) ([]domain.Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	filtered := make([]domain.Account, 0, len(r.accounts))
	for _, account := range r.accounts {
		if account.Platform == platform {
			filtered = append(filtered, account)
		}
	}
	return filtered, nil
}

func (r *oauthModelSyncRepoStub) UpdateExtra(_ context.Context, id int64, updates map[string]any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.updates == nil {
		r.updates = make(map[int64]map[string]any)
	}
	r.updates[id] = updates
	return nil
}
