package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *GatewayService) resolveCompositeRouteDecision(ctx context.Context, group *domain.Group, requestedModel, endpoint string) (routing.CompositeRouteDecision, bool, error) {
	if group == nil || group.Platform != domain.PlatformComposite {
		return routing.CompositeRouteDecision{}, false, nil
	}
	if platform, ok := routing.ResolvedTargetPlatformFromContext(ctx); ok {
		upstreamModel := requestedModel
		if resolvedModel, modelOK := routing.ResolvedUpstreamModelFromContext(ctx); modelOK {
			upstreamModel = resolvedModel
		}
		source := routing.CompositeRouteSourceDetector
		if resolvedSource, sourceOK := routing.CompositeRouteSourceFromContext(ctx); sourceOK {
			source = resolvedSource
		}
		return routing.CompositeRouteDecision{
			Matched:        true,
			Source:         source,
			GroupID:        group.ID,
			PublicModel:    requestedModel,
			TargetPlatform: platform,
			UpstreamModel:  upstreamModel,
			Endpoint:       routing.NormalizeCompositeRouteEndpoint(endpoint),
		}, true, nil
	}
	if candidates := routing.CompositeCandidatePlatformsFromContext(ctx); len(candidates) > 0 {
		return routing.CompositeRouteDecision{Matched: true, Source: routing.CompositeRouteSourceAccountPool, GroupID: group.ID, PublicModel: requestedModel, CandidatePlatforms: candidates, Endpoint: routing.NormalizeCompositeRouteEndpoint(endpoint)}, true, nil
	}
	decision, err := s.compositeResolver.Resolve(ctx, group.ID, requestedModel, endpoint)
	if err != nil {
		return decision, false, err
	}
	return decision, decision.Matched, nil
}
