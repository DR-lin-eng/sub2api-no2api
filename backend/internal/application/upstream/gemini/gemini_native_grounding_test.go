package gemini

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestGeminiGroundingQueriesAreDistinctAndTyped(t *testing.T) {
	var queries geminiGroundingQueries
	queries.observe([]byte(`{"candidates":[{"groundingMetadata":{"webSearchQueries":["one","two","one",null,12,""]}},{"groundingMetadata":{"webSearchQueries":["two","three"]}}]}`))
	queries.observe([]byte(`{"candidates":[{"groundingMetadata":{"webSearchQueries":["three","four"]}}]}`))
	require.Len(t, queries, 4)
	queries.observe([]byte(`{"candidates":[{"groundingMetadata":{"webSearchQueries":{"bad":"must not count"}}}]}`))
	require.Len(t, queries, 4)
	price := 2.5
	for _, platform := range []string{domain.PlatformGemini, domain.PlatformAntigravity, domain.PlatformOpenAI, domain.PlatformComposite} {
		key := &domain.APIKey{Group: &domain.Group{Platform: platform, SearchPricePer1k: &price}}
		if platform == domain.PlatformGemini {
			require.Same(t, &price, configuredGeminiGroundingPrice(key))
		} else {
			require.Nil(t, configuredGeminiGroundingPrice(key))
		}
	}
	for _, model := range []string{"gemini-3-pro", "models/gemini-4-neon", "publishers/google/models/gemini-3.5-flash-lite"} {
		require.True(t, geminiPerQueryGrounding(model))
	}
	for _, model := range []string{"gemini-2.5-pro", "unknown", "gemini-999invalid"} {
		require.False(t, geminiPerQueryGrounding(model))
	}
}
