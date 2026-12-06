//go:build unit

package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (m *groupAwareMockAccountRepo) ListOAuthRefreshCandidates(context.Context) ([]domain.Account, error) {
	panic("unexpected ListOAuthRefreshCandidates call")
}
