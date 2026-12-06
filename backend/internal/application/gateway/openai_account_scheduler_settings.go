package gateway

import (
	"context"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func (s *OpenAIGatewayService) openAIAdvancedSchedulerSettingRepo() ports.SettingRepository {
	if s == nil || s.rateLimitService == nil {
		return nil
	}
	return gatewayOptionalRateLimitService(s.rateLimitService).SettingRepository()
}

func (s *OpenAIGatewayService) openAIAdvancedSchedulerRuntimeSettings(ctx context.Context) appscheduler.OpenAIAdvancedSchedulerRuntimeSettings {
	return appscheduler.LoadOpenAIAdvancedSchedulerRuntimeSettings(ctx, s.openAIAdvancedSchedulerSettingRepo())
}

func (s *OpenAIGatewayService) isOpenAIAdvancedSchedulerEnabled(ctx context.Context) bool {
	return s.openAIAdvancedSchedulerRuntimeSettings(ctx).Enabled
}

func (s *OpenAIGatewayService) isOpenAILowUpstreamRatePriorityEnabled(ctx context.Context) bool {
	settings := s.openAIAdvancedSchedulerRuntimeSettings(ctx)
	return !settings.Enabled && settings.LowUpstreamRatePriorityEnabled
}

func (s *OpenAIGatewayService) OpenAISchedulingRatePolicy(ctx context.Context) gatewayprotocol.OpenAISchedulingRatePolicy {
	return appscheduler.OpenAISchedulingRatePolicyFromRuntime(s.openAIAdvancedSchedulerRuntimeSettings(ctx))
}

func (s *OpenAIGatewayService) isOpenAIContentSessionBurstBalanceEnabled(ctx context.Context) bool {
	if cached, ok := appsettings.OpenAIAdvancedSchedulerSettingCache.Load().(*appsettings.CachedOpenAIAdvancedSchedulerSetting); ok && cached != nil &&
		time.Now().UnixNano() < cached.ExpiresAt {
		return cached.ContentSessionBurstBalance
	}
	return s.openAIAdvancedSchedulerRuntimeSettings(ctx).ContentSessionBurstBalance
}

func (s *OpenAIGatewayService) isOpenAIAdvancedSchedulerStickyWeightedEnabled(ctx context.Context) bool {
	settings := s.openAIAdvancedSchedulerRuntimeSettings(ctx)
	return settings.Enabled && settings.StickyWeightedEnabled
}

func (s *OpenAIGatewayService) isOpenAIAdvancedSchedulerSubscriptionPriorityEnabled(ctx context.Context) bool {
	settings := s.openAIAdvancedSchedulerRuntimeSettings(ctx)
	return settings.Enabled && settings.SubscriptionPriorityEnabled
}

func (s *OpenAIGatewayService) OpenAIWSSessionStickyTTL() time.Duration {
	if s != nil && s.cfg != nil && s.cfg.Gateway.OpenAIWS.StickySessionTTLSeconds > 0 {
		return time.Duration(s.cfg.Gateway.OpenAIWS.StickySessionTTLSeconds) * time.Second
	}
	return appsettings.OpenaiStickySessionTTL
}

func (s *OpenAIGatewayService) openAIWSLBTopK() int {
	if s != nil && s.cfg != nil && s.cfg.Gateway.OpenAIWS.LBTopK > 0 {
		return s.cfg.Gateway.OpenAIWS.LBTopK
	}
	return 7
}

func (s *OpenAIGatewayService) OpenAIWSLBTopKForRequest(ctx context.Context) int {
	base := s.openAIWSLBTopK()
	settings := s.openAIAdvancedSchedulerRuntimeSettings(ctx)
	// DB 覆盖值与 stickyWeighted/subscriptionPriority 一样受总开关门控：
	// 关闭高级调度器后所有调用方（含管理页分数快照）都应回到配置/默认行为。
	if !settings.Enabled {
		return base
	}
	if settings.LbTopKOverride > 0 {
		return settings.LbTopKOverride
	}
	return base
}

func (s *OpenAIGatewayService) OpenAIStickyEscapeConfig() domain.OpenAIStickyEscapeConfig {
	if s != nil && s.cfg != nil {
		cfg := s.cfg.Gateway.OpenAIScheduler
		enabled := cfg.StickyEscapeEnabled
		if !enabled && cfg.StickyEscapeTTFTMs == 0 && cfg.StickyEscapeErrorRate == 0 {
			enabled = true
		}
		ttftMs := float64(cfg.StickyEscapeTTFTMs)
		if ttftMs <= 0 {
			ttftMs = 15000
		}
		errorRate := cfg.StickyEscapeErrorRate
		if errorRate < 0 || errorRate > 1 {
			errorRate = 0.5
		}
		if errorRate == 0 && cfg.StickyEscapeTTFTMs == 0 && cfg.StickyEscapeErrorRate == 0 {
			errorRate = 0.5
		}
		return domain.OpenAIStickyEscapeConfig{
			Enabled:   enabled,
			TtftMs:    ttftMs,
			ErrorRate: errorRate,
		}
	}
	return domain.OpenAIStickyEscapeConfig{
		Enabled:   true,
		TtftMs:    15000,
		ErrorRate: 0.5,
	}
}

func (s *OpenAIGatewayService) OpenAIWSSchedulerWeights() gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView {
	if s == nil {
		return appscheduler.OpenAIWSSchedulerWeightsFromConfig(nil)
	}
	return appscheduler.OpenAIWSSchedulerWeightsFromConfig(s.cfg)
}

func (s *OpenAIGatewayService) OpenAIWSSchedulerWeightsForRequest(ctx context.Context) gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView {
	weights := s.OpenAIWSSchedulerWeights()
	settings := s.openAIAdvancedSchedulerRuntimeSettings(ctx)
	return appscheduler.OpenAIWSSchedulerWeightsWithRuntime(weights, settings)
}
