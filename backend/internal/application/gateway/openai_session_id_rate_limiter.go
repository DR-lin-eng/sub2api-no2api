package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func openAISessionIDRateLimitApplies(account *domain.Account) bool {
	return account != nil && account.IsOpenAIOAuth()
}

func (s *OpenAIGatewayService) openAISessionIDRateLimitSettings(ctx context.Context) (bool, int) {
	settings := s.openAIAdvancedSchedulerRuntimeSettings(ctx)
	return settings.SessionIDRateLimitEnabled, settings.SessionIDRateLimitPerMinute
}

func (s *OpenAIGatewayService) admitOpenAISessionID(ctx context.Context, accountID int64, sessionHash string, maxPerMinute int) (domain.OpenAISessionIDAdmissionDecision, error) {
	if s == nil || s.sessionIDAdmissionCache == nil {
		return domain.OpenAISessionIDAdmissionDecision{Allowed: true}, nil
	}
	return s.sessionIDAdmissionCache.AdmitOpenAISessionID(ctx, accountID, sessionHash, maxPerMinute)
}
