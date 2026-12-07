package domain

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestCompositeClaimsPreferExplicitOwnershipAndNativeCatalogs(t *testing.T) {
	exact := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "upstream"}}}
	wildcard := &Account{Platform: PlatformDeepseek, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"*": "deepseek-v4-pro"}}}
	require.Equal(t, CompositeClaimExplicit, CompositeAccountClaimStrength(exact, "alias"))
	require.Equal(t, CompositeClaimWildcard, CompositeAccountClaimStrength(wildcard, "alias"))
	ctx := context.WithValue(context.Background(), ctxkey.CompositeRequiredClaimStrength, CompositeClaimExplicit)
	require.True(t, CompositeAccountMeetsClaimTier(ctx, exact, "alias"))
	require.False(t, CompositeAccountMeetsClaimTier(ctx, wildcard, "alias"))
	grok := &Account{Platform: PlatformGrok, Type: AccountTypeAPIKey}
	require.Equal(t, CompositeClaimNone, CompositeAccountClaimStrength(grok, "claude-sonnet-4-5"))
	ollama := &Account{Platform: PlatformOllamaCloud, Type: AccountTypeAPIKey, Extra: map[string]any{"allowed_models": []any{"gpt-oss:120b"}}}
	require.Equal(t, CompositeClaimExplicit, CompositeAccountClaimStrength(ollama, "gpt-oss:120b"))
	require.Equal(t, CompositeClaimNone, CompositeAccountClaimStrength(ollama, "unknown"))
	require.False(t, ollama.IsModelSupported("unknown"))
}
func TestCompositePoolSelectionContextNeverCrossesExplicitPin(t *testing.T) {
	ctx := context.WithValue(context.Background(), ctxkey.CompositeCandidatePlatforms, []string{PlatformOpenAI, PlatformDeepseek})
	a := &Account{Platform: PlatformDeepseek}
	require.True(t, CompositeSchedulingPlatformMatchesAccount(ctx, a, PlatformOpenAI))
	denied := context.WithValue(ctx, ctxkey.CompositePoolDeniedPlatforms, []string{PlatformDeepseek})
	require.False(t, CompositeSchedulingPlatformMatchesAccount(denied, a, PlatformOpenAI))
	require.True(t, CompositeSchedulingPlatformMatchesAccount(ctx, a, PlatformOpenAI), "attempt deny must leave canonical context intact")
	pinned := context.WithValue(ctx, ctxkey.ResolvedTargetPlatform, PlatformOpenAI)
	require.False(t, CompositePoolActive(pinned))
	require.False(t, CompositeSchedulingPlatformMatchesAccount(pinned, a, PlatformOpenAI))
}
