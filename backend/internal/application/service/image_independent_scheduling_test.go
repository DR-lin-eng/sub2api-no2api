package service

import (
	"strconv"
	"testing"
	"time"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func imageSchedulingTestSettings(enabled bool) *SettingService {
	return appsettings.NewSettingService(&openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{
		SettingKeyImageIndependentSchedulingEnabled: strconv.FormatBool(enabled),
	}}, &config.Config{})
}

func TestImageIndependentSchedulingHealthAndRequestIsolation(t *testing.T) {
	ctx := gatewaycore.WithImageIndependentScheduling(t.Context())
	future := time.Now().Add(time.Hour)
	past := time.Now().Add(-time.Hour)
	for _, tc := range []struct {
		name   string
		change func(*Account)
		want   bool
	}{
		{"normal", func(a *Account) { a.Schedulable = true }, true},
		{"scheduling off", func(a *Account) {}, true},
		{"error", func(a *Account) { a.Status = StatusError }, false},
		{"disabled", func(a *Account) { a.Status = StatusDisabled }, false},
		{"expired", func(a *Account) { a.ExpiresAt, a.AutoPauseOnExpired = &past, true }, false},
		{"overloaded", func(a *Account) { a.OverloadUntil = &future }, false},
		{"rate limited", func(a *Account) { a.RateLimitResetAt = &future }, false},
		{"error cooldown", func(a *Account) { a.TempUnschedulableUntil = &future }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive}
			tc.change(a)
			require.Equal(t, tc.want, a.IsSchedulableForModelWithContext(ctx, "gpt-image-2.6"))
			if !a.Schedulable {
				require.False(t, a.IsSchedulable(), "image selection must not change the stored switch")
				require.False(t, a.IsSchedulableForModel("gpt-6.1-sol"))
			}
		})
	}
	for _, model := range []string{"gpt-image-2.6", "gpt-image-1", "grok-imagine-image", "models/gemini-3-pro-image-preview"} {
		ctx := gatewaycore.ImageSchedulingContext(t.Context(), imageSchedulingTestSettings(true), model)
		require.True(t, domain.ImageIndependentSchedulingFromContext(ctx), model)
	}
	require.False(t, domain.ImageIndependentSchedulingFromContext(gatewaycore.ImageSchedulingContext(t.Context(), imageSchedulingTestSettings(false), "gpt-image-2")))
	require.False(t, domain.ImageIndependentSchedulingFromContext(gatewaycore.ImageSchedulingContext(t.Context(), nil, "gpt-image-2")))
	require.False(t, domain.ImageIndependentSchedulingFromContext(gatewaycore.ImageSchedulingContext(domain.WithOpenAIImageGenerationIntent(t.Context()), imageSchedulingTestSettings(true), "gpt-6.1-sol")), "a text request advertising image tools must stay in the ordinary pool")
	imageCtx := gatewaycore.ImageSchedulingContext(t.Context(), imageSchedulingTestSettings(true), "gpt-image-2")
	textCtx := gatewaycore.ImageSchedulingContext(imageCtx, nil, "gpt-6.1-sol")
	require.False(t, domain.ImageIndependentSchedulingFromContext(textCtx), "switching a WebSocket turn to text must restore ordinary eligibility")
	require.True(t, domain.ImageIndependentSchedulingFromContext(gatewaycore.ImageSchedulingContext(textCtx, nil, "gpt-image-2")), "later image turns retain the connection's setting snapshot")
	limited := &Account{Status: StatusActive, Platform: PlatformOpenAI, Extra: map[string]any{
		domain.ModelRateLimitsKey: map[string]any{domain.OpenAIImageGenerationRateLimitKey: map[string]any{
			"rate_limit_reset_at": future.Format(time.RFC3339),
		}},
	}}
	require.False(t, limited.IsSchedulableForModelWithContext(ctx, "gpt-image-2"), "the independent switch must not bypass image-specific rate limits")
}
