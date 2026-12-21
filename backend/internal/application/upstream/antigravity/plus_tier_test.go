//go:build unit

package antigravity

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/stretchr/testify/require"
)

func TestAntigravityPlusTier(t *testing.T) {
	for _, id := range []string{"g1-plus-tier", "g1-plus-lite-tier", "G1-Plus-Tier"} {
		resp := &antigravity.LoadCodeAssistResponse{PaidTier: &antigravity.PaidTierInfo{ID: id}}
		result := NormalizeAntigravitySubscription(resp)
		require.Equal(t, "Plus", result.PlanType)
		require.Empty(t, result.SubscriptionStatus)
		require.Equal(t, "PLUS", normalizeTier(id))
	}
	require.Equal(t, "PRO", normalizeTier("g1-pro-plus-tier"))
	require.Equal(t, "PLUS", normalizeTier("Google AI Plus"))
}
