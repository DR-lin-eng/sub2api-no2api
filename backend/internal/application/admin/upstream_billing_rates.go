package admin

import (
	"context"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

func (s *adminServiceImpl) ListUpstreamBillingRateSnapshots(
	ctx context.Context,
	page, pageSize int,
	filters appaccounts.UpstreamBillingRateListFilters,
	sortBy, sortOrder string,
) ([]appaccounts.UpstreamBillingRateSnapshotItem, int64, error) {
	lister, ok := s.accountRepo.(appaccounts.UpstreamBillingRateProjectionLister)
	if !ok {
		return nil, 0, appaccounts.ErrUpstreamBillingProbeUnavailable
	}
	projections, total, err := lister.ListUpstreamBillingRateProjections(ctx, pagination.PaginationParams{
		Page: page, PageSize: pageSize, SortBy: sortBy, SortOrder: sortOrder,
	}, filters)
	if err != nil {
		return nil, 0, err
	}
	items := make([]appaccounts.UpstreamBillingRateSnapshotItem, 0, len(projections))
	for _, projection := range projections {
		item := appaccounts.UpstreamBillingRateSnapshotItem{AccountID: projection.AccountID}
		account := &domain.Account{ID: projection.AccountID, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Extra: projection.Extra}
		if snapshot := appaccounts.DecodeUpstreamBillingProbeSnapshot(account.Extra); snapshot != nil && appaccounts.ValidUpstreamBillingSnapshot(snapshot) {
			item.Snapshot = snapshot
		}
		items = append(items, item)
	}
	return items, total, nil
}
