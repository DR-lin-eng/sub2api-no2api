package gateway

import (
	"context"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// EstimateInflightReservation 按计费路径的口径（计费模型、定价解析器、倍率）估算在途预留金额。
// 第二个返回值为 false 表示无法定价。
func (s *GatewayService) EstimateInflightReservation(ctx context.Context, apiKey *domain.APIKey, req appbilling.InflightEstimateRequest) (float64, bool) {
	if s == nil {
		return 0, false
	}
	d := appbilling.InflightEstimateDeps{Cfg: s.cfg, Billing: s.billingService, Resolver: s.resolver, UserGroupRate: s.getUserGroupRateMultiplier}
	if s.channelService != nil {
		d.ResolveMapping = s.channelService.ResolveChannelMapping
	}
	return d.Estimate(ctx, apiKey, req)
}

// EstimateInflightReservation 同 GatewayService.EstimateInflightReservation，使用 OpenAI 网关的倍率口径。
func (s *OpenAIGatewayService) EstimateInflightReservation(ctx context.Context, apiKey *domain.APIKey, req appbilling.InflightEstimateRequest) (float64, bool) {
	if s == nil {
		return 0, false
	}
	d := appbilling.InflightEstimateDeps{Cfg: s.cfg, Billing: s.billingService, Resolver: s.resolver, UserGroupRate: s.ResolveUserGroupRateMultiplier}
	if s.channelService != nil {
		d.ResolveMapping = s.channelService.ResolveChannelMapping
	}
	return d.Estimate(ctx, apiKey, req)
}
