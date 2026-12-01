//go:build unit

package service

import (
	"context"
	"time"
)

func resolveAccountStatsCost(
	ctx context.Context,
	channelService *ChannelService,
	billingService *BillingService,
	accountID int64,
	groupID int64,
	upstreamModel string,
	tokens UsageTokens,
	requestCount int,
	totalCost float64,
	serviceTier string,
	pricingAt time.Time,
	longContextBillingEnabled ...bool,
) *float64 {
	return resolveAccountStatsCostScaled(ctx, 1, channelService, billingService, accountID, groupID, upstreamModel,
		tokens, requestCount, totalCost, serviceTier, pricingAt, longContextBillingEnabled...)
}
