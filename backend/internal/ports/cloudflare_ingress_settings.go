package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// CloudflareIngressSettingsController is implemented by the infrastructure
// worker. The settings service uses it to validate credentials and apply a new
// immutable runtime snapshot without restarting the process.
type CloudflareIngressSettingsController interface {
	ValidateCloudflareIngressSettings(ctx context.Context, settings domain.CloudflareIngressSettings) error
	ApplyCloudflareIngressSettings(ctx context.Context, settings domain.CloudflareIngressSettings) error
}
