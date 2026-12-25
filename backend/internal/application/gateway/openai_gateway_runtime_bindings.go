package gateway

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

type GatewayUsageActivityNotifier interface{ NotifyAccountUsed(*domain.Account) }

// RuntimeSettingsAvailable reports the presence used by optional transport policy.
func (s *OpenAIGatewayService) RuntimeSettingsAvailable() bool {
	return s != nil && s.settingService != nil
}

// SetOpenAIQuotaLimitChecker binds quota recovery to the existing rate policy.
func (s *OpenAIGatewayService) SetOpenAIQuotaLimitChecker(checker ports.OpenAIQuotaLimitChecker) {
	if s != nil && s.rateLimitService != nil {
		gatewayOptionalRateLimitService(s.rateLimitService).SetOpenAIQuotaLimitChecker(checker)
	}
}

func (s *OpenAIGatewayService) SetOpenAIUsageActivityNotifier(notifier GatewayUsageActivityNotifier) {
	if s != nil {
		s.usageSync = nilcontract.Normalize(notifier)
	}
}

// SetRuntimeDependencies completes startup-only routing and probe bindings.
func (s *OpenAIGatewayService) SetRuntimeDependencies(capabilities ports.CustomModelCapabilityResolver, proxyRepo ports.ProxyRepository, probeLock leaderlock.LeaderLockCache) {
	s.customModelCapabilities = capabilities
	s.proxyRepo = proxyRepo
	s.codexAutoProbeLock = probeLock
	s.enableOpenAIWorkspaceRouting()
}

// LegacyImagesEnabled delegates the existing nil-safe settings behavior.
func (s *OpenAIGatewayService) LegacyImagesEnabled(ctx context.Context) bool {
	return gatewaySettings(s.settingService).OpenAIImagesLegacyEnabled(ctx)
}

func (s *OpenAIGatewayService) DefaultRateMultiplier() float64 {
	if s.cfg != nil {
		return s.cfg.Default.RateMultiplier
	}
	return 1
}
