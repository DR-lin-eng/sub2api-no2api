package gateway

import (
	"context"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

// WithImageIndependentScheduling marks a trusted image scheduling request.
// Only the persistent schedulable switch is bypassed; account health still applies.
func WithImageIndependentScheduling(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, domain.ImageIndependentSchedulingKey{}, domain.ImageSchedulingPolicy{Enabled: true, ImageRequest: true})
}

func ImageSchedulingContext(ctx context.Context, settings interface{ ImageIndependentSchedulingEnabled(context.Context) bool }, model string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	imageRequest := gatewayprotocol.OpenAIImagesEndpointFromContext(ctx) || domain.IsOpenAIImageGenerationModel(model) || gatewayprotocol.IsGeminiImageOutputModel(domain.NormalizeAntigravityModelName(model))
	if policy, prepared := ctx.Value(domain.ImageIndependentSchedulingKey{}).(domain.ImageSchedulingPolicy); prepared {
		if policy.ImageRequest == imageRequest {
			return ctx
		}
		policy.ImageRequest = imageRequest
		return context.WithValue(ctx, domain.ImageIndependentSchedulingKey{}, policy)
	}
	if !imageRequest {
		return ctx
	}
	return context.WithValue(ctx, domain.ImageIndependentSchedulingKey{}, domain.ImageSchedulingPolicy{
		Enabled: nilcontract.Normalize(settings) != nil && settings.ImageIndependentSchedulingEnabled(ctx), ImageRequest: true,
	})
}

// WithImageScheduling pins the gateway policy for selection and queued-slot revalidation.
func (s *GatewayService) WithImageScheduling(ctx context.Context, model string) context.Context {
	if s == nil {
		return ImageSchedulingContext(ctx, nil, model)
	}
	return ImageSchedulingContext(ctx, s.settingService, model)
}

func (s *OpenAIGatewayService) WithImageScheduling(ctx context.Context, model string) context.Context {
	if s == nil {
		return ImageSchedulingContext(ctx, nil, model)
	}
	return ImageSchedulingContext(ctx, s.settingService, model)
}
