package accounts

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type UpstreamBillingRateSnapshotItem struct {
	AccountID int64                                  `json:"account_id"`
	Snapshot  *protocol.UpstreamBillingProbeSnapshot `json:"snapshot,omitempty"`
}

type UpstreamBillingRateProjection struct {
	AccountID int64
	Extra     map[string]any
}

type UpstreamBillingRateListFilters struct {
	Platform, AccountType, Status, Search, PrivacyMode, OAuthQuotaFilter, ExcelBPSFilter, PlanTypeFilter string
	GroupID                                                                                              int64
}

type UpstreamBillingRateProjectionLister interface {
	ListUpstreamBillingRateProjections(
		context.Context,
		pagination.PaginationParams,
		UpstreamBillingRateListFilters,
	) ([]UpstreamBillingRateProjection, int64, error)
}

func ValidUpstreamBillingSnapshot(snapshot *protocol.UpstreamBillingProbeSnapshot) bool {
	if snapshot == nil {
		return false
	}
	switch snapshot.Status {
	case protocol.UpstreamBillingProbeStatusOK, protocol.UpstreamBillingProbeStatusUnsupported, protocol.UpstreamBillingProbeStatusFailed:
		return !snapshot.LastAttemptAt.IsZero() && !snapshot.NextProbeAt.IsZero()
	default:
		return false
	}
}
