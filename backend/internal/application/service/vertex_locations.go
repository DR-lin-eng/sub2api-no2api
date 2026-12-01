package service

import (
	"slices"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/geminicache"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

const (
	vertexGlobalLocation = "global"
	vertexLocationUS     = "us"
	vertexLocationEU     = "eu"
	vertexGlobalHost     = "aiplatform.googleapis.com"

	// vertexMultiRegionPriceMultiplier is the default price of a listed model
	// on a multi-region endpoint relative to its global price.
	vertexMultiRegionPriceMultiplier = 1.1
)

// vertexModelLocations lists the locations of Vertex Gemini models. When a
// Gemini account is configured with a multi-region (us/eu), models declaring
// that multi-region use it and every other model (including unlisted ones)
// uses global. Accounts on global or a single region, and non-Gemini
// accounts, never consult this table.
var vertexModelLocations = map[string][]string{
	"gemini-3.1-flash-image": {vertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.1-flash-lite":  {vertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.5-flash":       {vertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.5-flash-lite":  {vertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.6-flash":       {vertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.7-flash":       {vertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.8-flash":       {vertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-4-argon":         {vertexGlobalLocation, vertexLocationUS, vertexLocationEU},
}

func isVertexMultiRegion(location string) bool {
	return location == vertexLocationUS || location == vertexLocationEU
}

// vertexAPIHost maps a Vertex AI location to its API host. "global" uses the
// global endpoint, the "us"/"eu" multi-regions use the regional-endpoint
// (rep) hosts, and single regions use "{location}-aiplatform.googleapis.com".
func vertexAPIHost(location string) string {
	switch {
	case location == vertexGlobalLocation:
		return vertexGlobalHost
	case isVertexMultiRegion(location):
		return "aiplatform." + location + ".rep.googleapis.com"
	default:
		return location + "-aiplatform.googleapis.com"
	}
}

func vertexModelSupportsMultiRegion(model, location string) bool {
	if !isVertexMultiRegion(location) {
		return false
	}
	if i := strings.LastIndex(model, "/"); i >= 0 {
		model = model[i+1:]
	}
	return slices.Contains(vertexModelLocations[strings.TrimSpace(model)], location)
}

// resolveVertexModelLocation returns the location a model actually uses under
// the account location: global when the account is on a multi-region the
// model does not support.
func resolveVertexModelLocation(accountLocation, model string) string {
	if isVertexMultiRegion(accountLocation) && !vertexModelSupportsMultiRegion(model, accountLocation) {
		return vertexGlobalLocation
	}
	return accountLocation
}

// vertexGeminiRequestLocation returns the location a Vertex Gemini request is
// sent to: the location of the referenced explicit cache when there is one
// (a cache can only be used on its own location's endpoint), otherwise
// VertexLocation(model).
func vertexGeminiRequestLocation(account *Account, model, cachedContentLocation string) string {
	if cachedContentLocation != "" {
		return cachedContentLocation
	}
	return account.VertexLocation(model)
}

// vertexCachedContentLocationInBody returns the location of the Vertex
// explicit cache referenced by a request body, or "".
func vertexCachedContentLocationInBody(body []byte) string {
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
func vertexUpstreamPriceMultiplier(account *Account, model, cachedContentLocation string, multiplier float64) float64 {
	if multiplier <= 0 || account == nil || account.Platform != PlatformGemini || !account.IsVertexServiceAccount() {
		return 1
	}
	if vertexModelSupportsMultiRegion(model, vertexGeminiRequestLocation(account, model, cachedContentLocation)) {
		return multiplier
	}
	return 1
}

// VertexUpstreamPriceMultiplier applies pricing.vertex_multi_region_price_multiplier
// (default 1.1; 1 disables the surcharge).
func VertexUpstreamPriceMultiplier(cfg *config.Config, account *Account, model, cachedContentLocation string) float64 {
	multiplier := vertexMultiRegionPriceMultiplier
	if cfg != nil && cfg.Pricing.VertexMultiRegionPriceMultiplier > 0 {
		multiplier = cfg.Pricing.VertexMultiRegionPriceMultiplier
	}
	return vertexUpstreamPriceMultiplier(account, model, cachedContentLocation, multiplier)
}
