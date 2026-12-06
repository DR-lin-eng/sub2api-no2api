package testutil

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (m *MockAccountRepoForPlatform) ListOAuthRefreshCandidates(context.Context) ([]domain.Account, error) {
	panic("unexpected ListOAuthRefreshCandidates call")
}

func (m *MockAccountRepoForGemini) ListOAuthRefreshCandidates(context.Context) ([]domain.Account, error) {
	return m.ListActive(context.Background())
}
