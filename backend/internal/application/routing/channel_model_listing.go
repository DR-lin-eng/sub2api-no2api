package routing

import (
	"context"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// ListingPolicy captures a single published channel snapshot. Account-mapped
// pricing can only be decided by the scheduler after selecting an account.
func (s *ChannelService) ListingPolicy(ctx context.Context, groupID int64) (string, func(string, string) bool) {
	if s == nil {
		return "", nil
	}
	lk, err := s.lookupGroupChannel(ctx, groupID)
	if err != nil || lk == nil || !lk.channel.RestrictModels || lk.channel.BillingModelSource == domain.BillingModelSourceUpstream {
		return "", nil
	}
	return lk.platform, func(platform, id string) bool {
		id = strings.TrimSpace(id)
		if id == "" {
			return false
		}
		if platform == domain.PlatformAnthropic {
			id = domain.NormalizeClaudeCodeLongContextModel(id)
		}
		scoped := *lk
		scoped.platform = platform
		if lk.channel.BillingModelSource != domain.BillingModelSourceRequested {
			id = resolveMapping(&scoped, groupID, id).MappedModel
		}
		return !checkRestricted(&scoped, groupID, id)
	}
}

// ListingRoutes reuses the scheduler's compiled snapshot and match priority.
// The empty endpoint means any public endpoint, including explicit routes.
func (r *CompositeRouteResolver) ListingRoutes(ctx context.Context, groupID int64, endpoint string) (func(string, func(string, string) bool) (bool, bool, bool), error) {
	if r == nil || r.repo == nil {
		return nil, nil
	}
	snap, err := r.loadSnapshot(ctx, groupID)
	if err != nil {
		return nil, err
	}
	endpoints := []string{NormalizeCompositeRouteEndpoint(endpoint)}
	if endpoint == "" {
		endpoints = append(endpoints, CompositeRouteEndpointMessages, CompositeRouteEndpointCountTokens, CompositeRouteEndpointResponses, CompositeRouteEndpointChatCompletions, CompositeRouteEndpointEmbeddings, CompositeRouteEndpointDecisions, CompositeRouteEndpointImages, CompositeRouteEndpointVideos, CompositeRouteEndpointGemini)
	}
	return func(id string, allow func(string, string) bool) (allowed, exclusive, matched bool) {
		anyRoute, _ := snap.match(id, CompositeRouteEndpointAny)
		matched = false
		for _, ep := range endpoints {
			route, ok := snap.match(id, ep)
			if !ok || (ep != CompositeRouteEndpointAny && endpoint == "" && route == anyRoute) {
				continue
			}
			matched = true
			target := route.UpstreamModel
			if target == "" {
				target = id
			}
			platform := route.TargetPlatform
			if !domain.IsConcretePlatform(platform) {
				if detected, ok := domain.DetectModelPlatform(target); ok {
					platform = detected
				} else {
					platform = domain.PlatformComposite
				}
			}
			if platform != "" && allow(platform, target) {
				return true, true, true
			}
		}
		return false, matched && (anyRoute != nil || endpoint != ""), matched
	}, nil
}
