//go:build unit

package service

import (
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	vertexupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/vertex"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestVertexAPIHost(t *testing.T) {
	t.Parallel()
	require.Equal(t, "aiplatform.googleapis.com", domain.VertexAPIHost("global"))
	require.Equal(t, "aiplatform.us.rep.googleapis.com", domain.VertexAPIHost("us"))
	require.Equal(t, "aiplatform.eu.rep.googleapis.com", domain.VertexAPIHost("eu"))
	require.Equal(t, "us-central1-aiplatform.googleapis.com", domain.VertexAPIHost("us-central1"))
}

func TestBuildVertexGeminiURLMultiRegionKeepsLocationPath(t *testing.T) {
	t.Parallel()
	u, err := vertexupstream.BuildVertexGeminiURL("proj", "eu", "gemini-2.5-pro", "generateContent", false)
	require.NoError(t, err)
	require.Equal(t, "https://aiplatform.eu.rep.googleapis.com/v1/projects/proj/locations/eu/publishers/google/models/gemini-2.5-pro:generateContent", u)
}

func vertexGeminiAccountForTest(location string) *Account {
	return &Account{
		Platform:    PlatformGemini,
		Type:        AccountTypeServiceAccount,
		Credentials: map[string]any{"location": location, "project_id": "proj"},
	}
}

func TestVertexLocationMultiRegionFallsBackToGlobal(t *testing.T) {
	t.Parallel()
	us := vertexGeminiAccountForTest("us")
	require.Equal(t, "us", us.VertexLocation("gemini-3.5-flash"))
	require.Equal(t, "global", us.VertexLocation("gemini-2.5-pro"))
	require.Equal(t, "global", us.VertexLocation(""))
	require.Equal(t, "us-central1", vertexGeminiAccountForTest("us-central1").VertexLocation("gemini-3.5-flash"))
	require.Equal(t, "global", vertexGeminiAccountForTest("global").VertexLocation("gemini-3.5-flash"))

	// An explicit per-model location stays authoritative.
	us.Credentials["vertex_model_locations"] = map[string]any{"gemini-2.5-pro": "eu"}
	require.Equal(t, "eu", us.VertexLocation("gemini-2.5-pro"))

	// Non-Gemini (Anthropic on Vertex) accounts keep the configured location.
	claude := vertexGeminiAccountForTest("us")
	claude.Platform = PlatformAnthropic
	require.Equal(t, "us", claude.VertexLocation("claude-sonnet-4"))
}

func TestVertexUpstreamPriceMultiplier(t *testing.T) {
	t.Parallel()
	us := vertexGeminiAccountForTest("us")
	require.InDelta(t, 1.1, gatewayprotocol.VertexUpstreamPriceMultiplier(nil, us, "gemini-3.5-flash", ""), 1e-12)
	require.InDelta(t, 1.0, gatewayprotocol.VertexUpstreamPriceMultiplier(nil, us, "gemini-2.5-pro", ""), 1e-12)
	require.InDelta(t, 1.0, gatewayprotocol.VertexUpstreamPriceMultiplier(nil, vertexGeminiAccountForTest("global"), "gemini-3.5-flash", ""), 1e-12)
	// A referenced cache pins the request to the cache location.
	require.InDelta(t, 1.0, gatewayprotocol.VertexUpstreamPriceMultiplier(nil, us, "gemini-3.5-flash", "global"), 1e-12)
	require.InDelta(t, 1.1, gatewayprotocol.VertexUpstreamPriceMultiplier(nil, vertexGeminiAccountForTest("global"), "gemini-3.5-flash", "eu"), 1e-12)

	cfg := &config.Config{}
	cfg.Pricing.VertexMultiRegionPriceMultiplier = 1
	require.InDelta(t, 1.0, gatewayprotocol.VertexUpstreamPriceMultiplier(cfg, us, "gemini-3.5-flash", ""), 1e-12)

	apiKey := vertexGeminiAccountForTest("us")
	apiKey.Type = AccountTypeAPIKey
	require.InDelta(t, 1.0, gatewayprotocol.VertexUpstreamPriceMultiplier(nil, apiKey, "gemini-3.5-flash", ""), 1e-12)
}

func TestVertexCachedContentLocationInBody(t *testing.T) {
	t.Parallel()
	require.Equal(t, "eu", gatewayprotocol.VertexCachedContentLocationInBody([]byte(`{"cachedContent":"projects/p/locations/eu/cachedContents/123"}`)))
	require.Empty(t, gatewayprotocol.VertexCachedContentLocationInBody([]byte(`{"cachedContent":"cachedContents/abc"}`)))
	require.Empty(t, gatewayprotocol.VertexCachedContentLocationInBody([]byte(`{"contents":[]}`)))
}

func TestApplyUpstreamPriceFactor(t *testing.T) {
	t.Parallel()
	result := &ForwardResult{UpstreamPriceMultiplier: 1.1}
	cost := &CostBreakdown{InputCost: 1, TotalCost: 1, ActualCost: 2}
	gatewaycore.ApplyUpstreamPriceFactor(cost, result, nil)
	require.InDelta(t, 1.1, cost.TotalCost, 1e-12)
	require.InDelta(t, 2.2, cost.ActualCost, 1e-12)

	admin := &CostBreakdown{TotalCost: 1, ActualCost: 1}
	gatewaycore.ApplyUpstreamPriceFactor(admin, result, &ResolvedPricing{Source: PricingSourceChannel})
	require.InDelta(t, 1.0, admin.TotalCost, 1e-12)

	perRequest := &CostBreakdown{TotalCost: 1, ActualCost: 1, BillingMode: string(BillingModePerRequest)}
	gatewaycore.ApplyUpstreamPriceFactor(perRequest, result, nil)
	require.InDelta(t, 1.0, perRequest.TotalCost, 1e-12)

	unset := &CostBreakdown{TotalCost: 1, ActualCost: 1}
	gatewaycore.ApplyUpstreamPriceFactor(unset, &ForwardResult{}, nil)
	require.InDelta(t, 1.0, unset.TotalCost, 1e-12)
}
