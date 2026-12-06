package domain

import (
	"slices"
	"strings"
)

const (
	VertexGlobalLocation = "global"
	vertexLocationUS     = "us"
	vertexLocationEU     = "eu"
	VertexGlobalHost     = "aiplatform.googleapis.com"

	// vertexMultiRegionPriceMultiplier is the default price of a listed model
	// on a multi-region endpoint relative to its global price.
	VertexMultiRegionPriceMultiplier = 1.1
)

// vertexModelLocations lists the locations of Vertex Gemini models. When a
// Gemini account is configured with a multi-region (us/eu), models declaring
// that multi-region use it and every other model (including unlisted ones)
// uses global. Accounts on global or a single region, and non-Gemini
// accounts, never consult this table.
var vertexModelLocations = map[string][]string{
	"gemini-3.1-flash-image": {VertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.1-flash-lite":  {VertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.5-flash":       {VertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.5-flash-lite":  {VertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.6-flash":       {VertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.7-flash":       {VertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-3.8-flash":       {VertexGlobalLocation, vertexLocationUS, vertexLocationEU},
	"gemini-4-argon":         {VertexGlobalLocation, vertexLocationUS, vertexLocationEU},
}

func IsVertexMultiRegion(location string) bool {
	return location == vertexLocationUS || location == vertexLocationEU
}

func VertexModelSupportsMultiRegion(model, location string) bool {
	if !IsVertexMultiRegion(location) {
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
	if IsVertexMultiRegion(accountLocation) && !VertexModelSupportsMultiRegion(model, accountLocation) {
		return VertexGlobalLocation
	}
	return accountLocation
}

// vertexAPIHost maps a Vertex AI location to its API host. "global" uses the
// global endpoint, the "us"/"eu" multi-regions use the regional-endpoint
// (rep) hosts, and single regions use "{location}-aiplatform.googleapis.com".
func VertexAPIHost(location string) string {
	switch {
	case location == VertexGlobalLocation:
		return VertexGlobalHost
	case IsVertexMultiRegion(location):
		return "aiplatform." + location + ".rep.googleapis.com"
	default:
		return location + "-aiplatform.googleapis.com"
	}
}
