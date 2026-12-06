package protocol

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/geminicache"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

// vertexGeminiRequestLocation returns the location a Vertex Gemini request is
// sent to: the location of the referenced explicit cache when there is one
// (a cache can only be used on its own location's endpoint), otherwise
// VertexLocation(model).
func VertexGeminiRequestLocation(account *domain.Account, model, cachedContentLocation string) string {
	if cachedContentLocation != "" {
		return cachedContentLocation
	}
	return account.VertexLocation(model)
}

// vertexCachedContentLocationInBody returns the location of the Vertex
// explicit cache referenced by a request body, or "".
func VertexCachedContentLocationInBody(body []byte) string {
	ref, err := geminicache.FindReference(body)
	if err != nil || ref == nil {
		return ""
	}
	location, _ := geminicache.VertexUpstreamLocation(ref.Name)
	return location
}

// vertexUpstreamPriceMultiplier returns the price of a Vertex Gemini request
// relative to the global price: multiplier when the request goes to a
// multi-region endpoint and the model declares that multi-region, else 1.
func vertexUpstreamPriceMultiplier(account *domain.Account, model, cachedContentLocation string, multiplier float64) float64 {
	if multiplier <= 0 || account == nil || account.Platform != domain.PlatformGemini || !account.IsVertexServiceAccount() {
		return 1
	}
	if domain.VertexModelSupportsMultiRegion(model, VertexGeminiRequestLocation(account, model, cachedContentLocation)) {
		return multiplier
	}
	return 1
}

// VertexUpstreamPriceMultiplier applies pricing.vertex_multi_region_price_multiplier
// (default 1.1; 1 disables the surcharge).
func VertexUpstreamPriceMultiplier(cfg *config.Config, account *domain.Account, model, cachedContentLocation string) float64 {
	multiplier := domain.VertexMultiRegionPriceMultiplier
	if cfg != nil && cfg.Pricing.VertexMultiRegionPriceMultiplier > 0 {
		multiplier = cfg.Pricing.VertexMultiRegionPriceMultiplier
	}
	return vertexUpstreamPriceMultiplier(account, model, cachedContentLocation, multiplier)
}
