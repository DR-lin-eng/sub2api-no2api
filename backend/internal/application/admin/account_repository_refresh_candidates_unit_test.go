//go:build unit

package admin

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *accountRepoStub) ListOAuthRefreshCandidates(context.Context) ([]domain.Account, error) {
	panic("unexpected ListOAuthRefreshCandidates call")
}
