package gateway

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

// MultimodalVideoRequestTierBilling reports whether the selected model uses
// per-request video pricing. Only that mode needs a resolution tier before
// the request can be submitted upstream.
func (s *OpenAIGatewayService) MultimodalVideoRequestTierBilling(ctx context.Context, apiKey *domain.APIKey, model string) bool {
	if apiKey == nil || apiKey.Group == nil {
		return false
	}
	if pricing := apiKey.Group.ModelPricingFor(model); pricing != nil && pricing.BillingMode != "" {
		return pricing.BillingMode == domain.BillingModePerRequest
	}
	if s == nil || s.channelService == nil {
		return false
	}
	groupID := apiKey.Group.ID
	if apiKey.GroupID != nil && *apiKey.GroupID > 0 {
		groupID = *apiKey.GroupID
	}
	if groupID <= 0 {
		return false
	}
	pricing := s.channelService.GetChannelModelPricing(ctx, groupID, model)
	return pricing != nil && pricing.BillingMode == domain.BillingModePerRequest
}

// ValidateMultimodalVideoResolution validates a video resolution only when
// the request is billed per request. Per-second video pricing does not use the
// resolution as a price key, so provider-supported aliases remain allowed.
func ValidateMultimodalVideoResolution(resolution string, tierBilling bool) error {
	if !tierBilling {
		return nil
	}
	return ValidateMultimodalVideoRequestTierResolution(resolution)
}

// ValidateMultimodalVideoRequestTierResolution rejects missing or unsupported
// resolution tiers. An unknown value must never fall back to 480p.
func ValidateMultimodalVideoRequestTierResolution(rawResolution string) error {
	rawResolution = strings.TrimSpace(rawResolution)
	if _, ok := domain.ClassifyVideoBillingResolution(rawResolution); ok {
		return nil
	}
	if rawResolution == "" {
		return infraerrors.Newf(http.StatusServiceUnavailable, "VIDEO_PRICE_NOT_CONFIGURED",
			"video price is not configured: resolution is required for per-request video billing")
	}
	return infraerrors.Newf(http.StatusServiceUnavailable, "VIDEO_PRICE_NOT_CONFIGURED",
		"video price is not configured: unsupported resolution %q for per-request video billing", rawResolution)
}

// VideoPriceNotConfiguredError includes enough context for administrators to
// repair a model's price card without exposing an internal wrapped cause.
func (s *OpenAIGatewayService) VideoPriceNotConfiguredError(
	ctx context.Context,
	apiKey *domain.APIKey,
	model string,
	resolution string,
	cause error,
) error {
	mode := ""
	var configuredTiers []string
	if s != nil {
		if resolved := s.ResolveOpenAIChannelPricing(ctx, model, apiKey); resolved != nil {
			mode = string(resolved.Mode)
			for _, tier := range resolved.RequestTiers {
				if tier.PerRequestPrice != nil {
					configuredTiers = append(configuredTiers, tier.TierLabel)
				}
			}
		}
	}
	detail := fmt.Sprintf("model=%q resolution=%q mode=%q configured_tiers=%v",
		strings.TrimSpace(model), strings.TrimSpace(resolution), mode, configuredTiers)
	if cause != nil {
		detail = fmt.Sprintf("%s: %v", detail, cause)
	}
	return infraerrors.Newf(http.StatusServiceUnavailable, "VIDEO_PRICE_NOT_CONFIGURED",
		"video price is not configured: %s", detail)
}

// VideoBillingResolutionTier returns the normalized tier for per-request
// video pricing, or an empty string when the request cannot be priced safely.
func VideoBillingResolutionTier(resolution string) string {
	tier, ok := domain.ClassifyVideoBillingResolution(resolution)
	if !ok {
		return ""
	}
	return tier
}

// VideoResolutionTierMatches compares configured and requested resolution
// aliases without introducing a default tier.
func VideoResolutionTierMatches(storedLabel, resolution string) bool {
	want, ok := domain.ClassifyVideoBillingResolution(resolution)
	if !ok {
		return false
	}
	got, ok := domain.ClassifyVideoBillingResolution(storedLabel)
	return ok && got == want
}
