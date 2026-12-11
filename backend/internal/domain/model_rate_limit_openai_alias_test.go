package domain

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestOpenAICooldownMatchesForwardedModel(t *testing.T) {
	for _, tc := range []struct {
		name, typ, requested, mapped, cooled string
		passthrough                          bool
	}{
		{"oauth_normalized", AccountTypeOAuth, "astra-alias", "openai/gpt-6.2-astra", "gpt-6.2-astra", false},
		{"legacy_key", AccountTypeOAuth, "astra-alias", "openai/gpt-6.2-astra", "openai/gpt-6.2-astra", false},
		{"apikey_passthrough", AccountTypeAPIKey, "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.2-astra", true},
		{"apikey_mapping", AccountTypeAPIKey, "alias", "gpt-6.2-astra", "gpt-6.2-astra", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{Platform: PlatformOpenAI, Type: tc.typ, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"model_mapping": map[string]any{tc.requested: tc.mapped, "other": "other"}}, Extra: map[string]any{"openai_passthrough": tc.passthrough, ModelRateLimitsKey: map[string]any{tc.cooled: map[string]any{"rate_limit_reset_at": time.Now().Add(time.Minute).UTC().Format(time.RFC3339), "reason": "model_capacity"}}}}
			require.True(t, account.IsModelRateLimitedWithContext(context.Background(), tc.requested))
			require.False(t, account.IsModelRateLimitedWithContext(context.Background(), "other"))
			require.Positive(t, account.GetModelRateLimitRemainingTime(tc.requested))
			diag, ok := account.ActiveModelRateLimitDiagnostic(context.Background(), tc.requested)
			require.True(t, ok)
			require.Equal(t, tc.cooled, diag.Scope)
			account.Extra[ModelRateLimitsKey] = map[string]any{tc.cooled: map[string]any{"rate_limit_reset_at": time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)}}
			require.False(t, account.IsModelRateLimitedWithContext(context.Background(), tc.requested))
		})
	}
}
func BenchmarkOpenAICooldownAlias(b *testing.B) {
	for _, cooldown := range []bool{false, true} {
		name := "no_cooldown"
		if cooldown {
			name = "alias_cooldown"
		}
		b.Run(name, func(b *testing.B) {
			a := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "openai/gpt-6.2-astra"}}}
			if cooldown {
				a.Extra = map[string]any{ModelRateLimitsKey: map[string]any{"gpt-6.2-astra": map[string]any{"rate_limit_reset_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}}}
			}
			ctx := context.Background()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a.IsModelRateLimitedWithContext(ctx, "alias")
			}
		})
	}
}
