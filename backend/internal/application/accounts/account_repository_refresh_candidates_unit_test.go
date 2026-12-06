//go:build unit

package accounts

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (r *openAIAccountTestRepo) ListOAuthRefreshCandidates(context.Context) ([]domain.Account, error) {
	panic("unexpected ListOAuthRefreshCandidates call")
}

func (s *accountRepoStub) ListOAuthRefreshCandidates(context.Context) ([]domain.Account, error) {
	panic("unexpected ListOAuthRefreshCandidates call")
}
