package gateway

import (
	"context"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
)

func (s *OpenAIGatewayService) OpenAIPrivacyGroup(ctx context.Context, groupID *int64) *domain.Group {
	if s == nil || groupID == nil {
		return nil
	}
	if selected := domain.SelectedAPIKeyRoutingGroup(ctx, *groupID); domain.IsGroupContextValid(selected) {
		return selected
	}
	if group, _ := ctx.Value(ctxkey.Group).(*domain.Group); domain.IsGroupContextValid(group) && group.ID == *groupID {
		return group
	}
	if s.schedulerSnapshot == nil {
		return nil
	}
	group, _ := s.schedulerSnapshot.GetGroupByIDLite(ctx, *groupID)
	return group
}

func (s *OpenAIGatewayService) withOpenAIPrivacyRequirement(ctx context.Context, groupID *int64) context.Context {
	required := false
	if group := s.OpenAIPrivacyGroup(ctx, groupID); group != nil {
		required = group.RequirePrivacySet
	}
	return context.WithValue(ctx, appscheduler.OpenAIPrivacyRequiredKey{}, required)
}

func openAIPrivacyAllows(ctx context.Context, account *domain.Account) bool {
	if ctx == nil {
		return true
	}
	required, _ := ctx.Value(appscheduler.OpenAIPrivacyRequiredKey{}).(bool)
	return !required || account.IsPrivacySet()
}
