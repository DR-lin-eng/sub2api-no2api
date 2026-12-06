package ops

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *OpsService) GetCloudflareIngressSettings(ctx context.Context) (*domain.CloudflareIngressSettingsView, error) {
	if s == nil || s.cloudflareIngressSettings == nil {
		return nil, domain.ErrCloudflareIngressUnavailable
	}
	return s.cloudflareIngressSettings.Get(ctx)
}

func (s *OpsService) UpdateCloudflareIngressSettings(
	ctx context.Context,
	input domain.UpdateCloudflareIngressSettingsInput,
) (*domain.CloudflareIngressSettingsView, error) {
	if s == nil || s.cloudflareIngressSettings == nil {
		return nil, domain.ErrCloudflareIngressUnavailable
	}
	return s.cloudflareIngressSettings.Update(ctx, input)
}
