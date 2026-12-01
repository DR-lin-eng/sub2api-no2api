//go:build unit

package service

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"

	"github.com/stretchr/testify/require"
)

func TestVertexAPIHost(t *testing.T) {
	t.Parallel()
	require.Equal(t, "aiplatform.googleapis.com", vertexAPIHost("global"))
	require.Equal(t, "aiplatform.us.rep.googleapis.com", vertexAPIHost("us"))
	require.Equal(t, "aiplatform.eu.rep.googleapis.com", vertexAPIHost("eu"))
	require.Equal(t, "us-central1-aiplatform.googleapis.com", vertexAPIHost("us-central1"))
}

func TestBuildVertexGeminiURLMultiRegionKeepsLocationPath(t *testing.T) {
	t.Parallel()
	u, err := buildVertexGeminiURL("proj", "eu", "gemini-2.5-pro", "generateContent", false)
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
	require.InDelta(t, 1.1, VertexUpstreamPriceMultiplier(nil, us, "gemini-3.5-flash", ""), 1e-12)
	require.InDelta(t, 1.0, VertexUpstreamPriceMultiplier(nil, us, "gemini-2.5-pro", ""), 1e-12)
	require.InDelta(t, 1.0, VertexUpstreamPriceMultiplier(nil, vertexGeminiAccountForTest("global"), "gemini-3.5-flash", ""), 1e-12)
	// A referenced cache pins the request to the cache location.
	require.InDelta(t, 1.0, VertexUpstreamPriceMultiplier(nil, us, "gemini-3.5-flash", "global"), 1e-12)
	require.InDelta(t, 1.1, VertexUpstreamPriceMultiplier(nil, vertexGeminiAccountForTest("global"), "gemini-3.5-flash", "eu"), 1e-12)

	cfg := &config.Config{}
	cfg.Pricing.VertexMultiRegionPriceMultiplier = 1
	require.InDelta(t, 1.0, VertexUpstreamPriceMultiplier(cfg, us, "gemini-3.5-flash", ""), 1e-12)

	apiKey := vertexGeminiAccountForTest("us")
	apiKey.Type = AccountTypeAPIKey
	require.InDelta(t, 1.0, VertexUpstreamPriceMultiplier(nil, apiKey, "gemini-3.5-flash", ""), 1e-12)
}

func TestVertexCachedContentLocationInBody(t *testing.T) {
	t.Parallel()
	require.Equal(t, "eu", vertexCachedContentLocationInBody([]byte(`{"cachedContent":"projects/p/locations/eu/cachedContents/123"}`)))
	require.Empty(t, vertexCachedContentLocationInBody([]byte(`{"cachedContent":"cachedContents/abc"}`)))
	require.Empty(t, vertexCachedContentLocationInBody([]byte(`{"contents":[]}`)))
}

func TestApplyUpstreamPriceFactor(t *testing.T) {
	t.Parallel()
	result := &ForwardResult{UpstreamPriceMultiplier: 1.1}
	cost := &CostBreakdown{InputCost: 1, TotalCost: 1, ActualCost: 2}
	applyUpstreamPriceFactor(cost, result, nil)
	require.InDelta(t, 1.1, cost.TotalCost, 1e-12)
	require.InDelta(t, 2.2, cost.ActualCost, 1e-12)

	admin := &CostBreakdown{TotalCost: 1, ActualCost: 1}
	applyUpstreamPriceFactor(admin, result, &ResolvedPricing{Source: PricingSourceChannel})
	require.InDelta(t, 1.0, admin.TotalCost, 1e-12)

	perRequest := &CostBreakdown{TotalCost: 1, ActualCost: 1, BillingMode: string(BillingModePerRequest)}
	applyUpstreamPriceFactor(perRequest, result, nil)
	require.InDelta(t, 1.0, perRequest.TotalCost, 1e-12)

	unset := &CostBreakdown{TotalCost: 1, ActualCost: 1}
	applyUpstreamPriceFactor(unset, &ForwardResult{}, nil)
	require.InDelta(t, 1.0, unset.TotalCost, 1e-12)
}

func TestLegacyGeminiMarginalLongContextIsOptIn(t *testing.T) {
	t.Parallel()
	input := &RecordUsageLongContextInput{LongContextThreshold: 200000, LongContextMultiplier: 2}
	require.Nil(t, (&GatewayService{cfg: &config.Config{}}).legacyLongContextOpts(input))

	cfg := &config.Config{}
	cfg.Pricing.GeminiLegacyMarginalLongContext = true
	opts := (&GatewayService{cfg: cfg}).legacyLongContextOpts(input)
	require.NotNil(t, opts)
	require.Equal(t, 200000, opts.LongContextThreshold)
}
