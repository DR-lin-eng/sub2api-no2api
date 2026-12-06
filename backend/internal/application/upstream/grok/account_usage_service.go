package grok

import (
	"context"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
)

func GrokLocalUsageForQuota(
	ctx context.Context,
	repo ports.UsageLogRepository,
	accountID int64,
	billing *xai.BillingSummary,
	now time.Time,
) (*domain.WindowStats, *domain.WindowStats, *domain.WindowStats) {
	if grokBillingHasAuthoritativeQuota(billing) {
		weekly, monthly := gatewayprotocol.GrokLocalUsageForBilling(ctx, repo, accountID, billing, now)
		return nil, weekly, monthly
	}
	return gatewayprotocol.GrokLocalUsage24h(ctx, repo, accountID, now), nil, nil
}
