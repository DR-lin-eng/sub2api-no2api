package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Revalidate without the side model only after a sticky candidate failed its
// model filter. Healthy ordinary requests keep the existing database budget.
func (s *OpenAIGatewayService) preserveUnsupportedSticky(ctx context.Context, account *domain.Account, groupID *int64, platform, model string, compact bool, capability domain.OpenAIEndpointCapability, image domain.OpenAIImagesCapability, transport domain.OpenAIUpstreamTransport) bool {
	if account == nil || model == "" || domain.CompositePoolActive(ctx) {
		return false
	}
	latest := s.RecheckSelectedOpenAIAccountFromDB(ctx, account, groupID, platform, "", compact, capability)
	if latest == nil || !s.OpenAIAccountMatchesSchedulingGroup(latest, groupID) ||
		scheduler.SupportsOpenAIRequestModel(ctx, latest, model, compact) || !s.IsOpenAIAccountTransportCompatible(latest, transport) {
		return false
	}
	checker := NewDefaultOpenAIAccountSchedulerState(s, nil)
	requirePrivacy, known := ctx.Value(scheduler.OpenAIPrivacyRequiredKey{}).(bool)
	if !known {
		if group := s.OpenAIPrivacyGroup(ctx, groupID); group != nil {
			requirePrivacy = group.RequirePrivacySet
		}
	}
	compatible, _ := checker.IsAccountRequestCompatibleReason(ctx, latest, domain.OpenAIAccountScheduleRequest{
		GroupID: groupID, Platform: platform, RequireCompact: compact,
		RequiredCapability: capability, RequiredImageCapability: image, RequiredTransport: transport,
		RequirePrivacySet: requirePrivacy,
	})
	return compatible
}
