package gateway

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *OpenAIGatewayService) notifyOpenAIUsageActivity(account *domain.Account) {
	// Native/passthrough WS turns can reuse an existing handshake. Activity
	// must also reach the independent attribution scheduler after a runtime
	// toggle or a persisted next-check time expires.
	if s != nil {
		s.scheduleOpenAILenovoAttribution(account)
	}
	if s == nil || s.usageSync == nil || account == nil || !account.IsOpenAIOAuth() || account.Status != domain.StatusActive {
		return
	}
	s.usageSync.NotifyAccountUsed(account)
	// Reuse the existing bounded-time batched last-used writer. This makes
	// calls handled by another node visible to the elected background owner.
	if s.deferredService != nil {
		s.deferredService.ScheduleLastUsedUpdate(account.ID)
	}
}
