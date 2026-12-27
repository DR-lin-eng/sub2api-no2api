package gateway

import (
	"context"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// VideoRulesForGroup loads one immutable view for the request or Studio list.
// Older channel readers still supply a detached channel through the same port.
func (s *OpenAIGatewayService) VideoRulesForGroup(ctx context.Context, groupID int64) (catalog.ChannelVideoRules, error) {
	if s == nil || s.channelService == nil || groupID <= 0 {
		return catalog.ChannelVideoRules{}, nil
	}
	if reader, ok := s.channelService.(interface {
		VideoRulesForGroup(context.Context, int64) (catalog.ChannelVideoRules, error)
	}); ok {
		return reader.VideoRulesForGroup(ctx, groupID)
	}
	ch, err := s.channelService.GetChannelForGroup(ctx, groupID)
	if err != nil || ch == nil || !ch.IsActive() {
		return catalog.ChannelVideoRules{}, err
	}
	return catalog.ParseChannelVideoRules(ch.FeaturesConfig)
}

// Public aliases are matched before the account-specific upstream rewrite.
func (s *OpenAIGatewayService) VideoInputLimits(ctx context.Context, key *domain.APIKey, model, endpointPlatform string) (map[string]any, error) {
	var gid int64
	if key != nil && key.GroupID != nil {
		gid = *key.GroupID
	} else if key != nil && key.Group != nil {
		gid = key.Group.ID
	}
	rules, err := s.VideoRulesForGroup(ctx, gid)
	if err != nil {
		return nil, err
	}
	platform := PlatformFromAPIKey(key)
	if platform == domain.PlatformComposite {
		platform = endpointPlatform
		if target, ok := routing.ResolvedTargetPlatformFromContext(ctx); ok {
			platform = target
		}
	}
	public := routing.CompositeClientModel(ctx, model)
	limits := rules.Limits(platform, public)
	if s != nil && s.customModelCapabilities != nil {
		global, _, err := s.customModelCapabilities.ResolveMediaLimits(ctx, model)
		if err != nil {
			return nil, err
		}
		limits = catalog.IntersectVideoLimits(global, limits)
		if !strings.EqualFold(model, public) {
			outer, _, err := s.customModelCapabilities.ResolveMediaLimits(ctx, public)
			if err != nil {
				return nil, err
			}
			limits = catalog.IntersectVideoLimits(outer, limits)
		}
	}
	return limits, nil
}
