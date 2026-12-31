package gateway

import (
	"context"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *OpenAIGatewayService) CompositePoolAttemptChannelMapping(ctx context.Context, groupID *int64, model string) appbilling.ChannelMappingResult {
	if s == nil || groupID == nil {
		return appbilling.ChannelMappingResult{MappedModel: model}
	}
	return s.ResolveChannelMapping(ctx, *groupID, model)
}
func (s *OpenAIGatewayService) CompositePoolAttemptChannelRestriction(ctx context.Context, groupID *int64, account *domain.Account, model string, compact bool) (bool, bool) {
	if s == nil || groupID == nil || account == nil {
		return false, false
	}
	if s.checkChannelPricingRestriction(ctx, groupID, model) {
		return true, false
	}
	restricted := s.NeedsUpstreamChannelRestrictionCheck(ctx, groupID) && s.IsUpstreamModelRestrictedByChannel(ctx, *groupID, account, model, compact)
	return restricted, restricted
}
func (s *OpenAIGatewayService) checkChannelPricingRestriction(ctx context.Context, groupID *int64, requestedModel string) bool {
	if routing.CompositePoolActive(ctx) {
		checked := false
		for _, platform := range routing.CompositeCandidatePlatformsFromContext(ctx) {
			if routing.CompositePoolPlatformDenied(ctx, platform) {
				continue
			}
			checked = true
			if !s.checkChannelPricingRestriction(routing.WithResolvedTargetPlatform(ctx, platform), groupID, requestedModel) {
				return false
			}
		}
		return checked
	}

	if groupID == nil || s.channelService == nil || requestedModel == "" {
		return false
	}
	mapping := s.channelService.ResolveChannelMapping(ctx, *groupID, requestedModel)
	billingModel := billingModelForRestriction(mapping.BillingModelSource, requestedModel, mapping.MappedModel)
	if billingModel == "" {
		return false
	}
	return s.channelService.IsModelRestricted(ctx, *groupID, billingModel)
}
