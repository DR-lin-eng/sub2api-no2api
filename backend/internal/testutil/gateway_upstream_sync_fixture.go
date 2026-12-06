package testutil

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

type UpstreamSyncRedeemLookup struct {
	ports.RedeemCodeRepository
	Err error `json:"-" yaml:"-"`
}

func (r UpstreamSyncRedeemLookup) GetByCode(context.Context, string) (*domain.RedeemCode, error) {
	return nil, r.Err
}
