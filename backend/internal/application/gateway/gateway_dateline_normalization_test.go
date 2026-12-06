package gateway

import (
	"context"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/anthropicfp"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

// TestGatewayClientDatelineNormalization_Scope covers the account/switch matrix
// for the shouldNormalizeClientDateline gate: Anthropic OAuth/SetupToken pass
// only when the switch is on; API-Key and non-Anthropic platforms are excluded
// unconditionally.
func TestGatewayClientDatelineNormalization_Scope(t *testing.T) {
	repo := &gatewayTTLSettingRepo{data: map[string]string{}}
	appsettings.GatewayForwardingCache.Store(&appsettings.CachedGatewayForwardingSettings{})
	svc := &GatewayService{
		settingService: nilcontract.Normalize[GatewaySettingsReader](appsettings.NewSettingService(repo, &config.Config{})),
	}
	ctx := context.Background()

	// Default (missing key): fallback in parseSettings/cache loader is true.
	require.True(t, svc.shouldNormalizeClientDateline(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth}))
	require.True(t, svc.shouldNormalizeClientDateline(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeSetupToken}))
	require.False(t, svc.shouldNormalizeClientDateline(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey}))
	require.False(t, svc.shouldNormalizeClientDateline(ctx, &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}))

	// Switch off: no account qualifies.
	repo.data[domain.SettingKeyEnableClientDatelineNormalization] = "false"
	appsettings.GatewayForwardingCache.Store(&appsettings.CachedGatewayForwardingSettings{})
	require.False(t, svc.shouldNormalizeClientDateline(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth}))
	require.False(t, svc.shouldNormalizeClientDateline(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeSetupToken}))

	// Switch back on: OAuth qualifies again.
	repo.data[domain.SettingKeyEnableClientDatelineNormalization] = "true"
	appsettings.GatewayForwardingCache.Store(&appsettings.CachedGatewayForwardingSettings{})
	require.True(t, svc.shouldNormalizeClientDateline(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth}))
}

// TestGatewayClientDatelineNormalization_HelperNoRewrite exercises the code
// path used by Forward: the helper must return ok=false when the switch is
// off, when the account is API-Key, when the account is nil, and when the
// body carries no fingerprinted dateline. It must return ok=true and a
// rewritten body when both the switch is on and the account is Anthropic
// OAuth/SetupToken and a rewrite actually happened.
func TestGatewayClientDatelineNormalization_HelperNoRewrite(t *testing.T) {
	repo := &gatewayTTLSettingRepo{data: map[string]string{
		domain.SettingKeyEnableClientDatelineNormalization: "true",
	}}
	appsettings.GatewayForwardingCache.Store(&appsettings.CachedGatewayForwardingSettings{})
	svc := &GatewayService{
		settingService: nilcontract.Normalize[GatewaySettingsReader](appsettings.NewSettingService(repo, &config.Config{})),
	}
	ctx := context.Background()

	dirty := []byte(`{"messages":[{"role":"user","content":"<system-reminder>\nToday’s date is 2026/07/01.\n</system-reminder>"}]}`)
	clean := []byte(`{"messages":[{"role":"user","content":"just hello"}]}`)

	// API-Key account: never rewrites, even with dirty payload.
	next, ok := svc.normalizeClientDatelineIfEnabled(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey}, dirty)
	require.False(t, ok)
	require.Nil(t, next)

	// Nil account: safe no-op.
	next, ok = svc.normalizeClientDatelineIfEnabled(ctx, nil, dirty)
	require.False(t, ok)
	require.Nil(t, next)

	// OAuth account + clean body: no changes, ok=false.
	next, ok = svc.normalizeClientDatelineIfEnabled(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth}, clean)
	require.False(t, ok)
	require.Nil(t, next)

	// OAuth account + dirty body: rewritten, ok=true.
	next, ok = svc.normalizeClientDatelineIfEnabled(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth}, dirty)
	require.True(t, ok)
	require.NotNil(t, next)
	require.Contains(t, string(next), "Today's date is 2026-07-01.")
	require.NotContains(t, string(next), "2026/07/01")
	require.NotContains(t, string(next), "Today’s date is")

	// SetupToken account + dirty body: rewritten, ok=true.
	next, ok = svc.normalizeClientDatelineIfEnabled(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeSetupToken}, dirty)
	require.True(t, ok)
	require.Contains(t, string(next), "Today's date is 2026-07-01.")

	// Switch off: even OAuth account is not rewritten.
	repo.data[domain.SettingKeyEnableClientDatelineNormalization] = "false"
	appsettings.GatewayForwardingCache.Store(&appsettings.CachedGatewayForwardingSettings{})
	next, ok = svc.normalizeClientDatelineIfEnabled(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth}, dirty)
	require.False(t, ok)
	require.Nil(t, next)
}

// TestGatewayClientDatelineNormalization_LeavesUserProseUntouched double-checks
// that the pure normalizer never touches content outside <system-reminder>
// blocks. This is an integration guard between the switch-gated helper and
// the pkg/anthropicfp scope contract, tripped by anyone who broadens scope.
func TestGatewayClientDatelineNormalization_LeavesUserProseUntouched(t *testing.T) {
	repo := &gatewayTTLSettingRepo{data: map[string]string{
		domain.SettingKeyEnableClientDatelineNormalization: "true",
	}}
	appsettings.GatewayForwardingCache.Store(&appsettings.CachedGatewayForwardingSettings{})
	svc := &GatewayService{
		settingService: nilcontract.Normalize[GatewaySettingsReader](appsettings.NewSettingService(repo, &config.Config{})),
	}
	ctx := context.Background()

	// User prose that happens to include a fingerprint-looking sentence
	// (outside <system-reminder>) must be preserved byte-for-byte.
	body := []byte(`{"messages":[{"role":"user","content":"I wrote: Today’s date is 2026/07/01. What do you think?"}]}`)
	next, ok := svc.normalizeClientDatelineIfEnabled(ctx, &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth}, body)
	require.False(t, ok, "must not rewrite user prose outside <system-reminder>")
	require.Nil(t, next)

	// Direct pure-fn check for redundancy.
	out, hits, changed := anthropicfp.NormalizeDateline(body)
	require.False(t, changed)
	require.Empty(t, hits)
	require.Equal(t, body, out)
}
