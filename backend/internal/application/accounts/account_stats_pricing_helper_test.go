//go:build unit

package accounts

import (
	"context"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func resolveAccountStatsCost(
	ctx context.Context,
	channelService *routing.ChannelService,
	billingService *appbilling.BillingService,
	accountID int64,
	groupID int64,
	upstreamModel string,
	tokens domain.UsageTokens,
	requestCount int,
	totalCost float64,
	serviceTier string,
	pricingAt time.Time,
	longContextBillingEnabled ...bool,
) *float64 {
	return appbilling.ResolveAccountStatsCostScaled(ctx, 1, channelService, billingService, accountID, groupID, upstreamModel,
		tokens, requestCount, totalCost, serviceTier, pricingAt, longContextBillingEnabled...)
}
