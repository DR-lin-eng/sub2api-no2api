//go:build unit

package accounts

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/stretchr/testify/require"
)

func headerVarAccount(accountType string, overrides map[string]any) *domain.Account {
	return &domain.Account{ID: 7, Platform: domain.PlatformOpenAI, Type: accountType, Credentials: map[string]any{
		domain.CredKeyHeaderOverrideEnabled: true,
		domain.CredKeyHeaderOverrides:       overrides,
	}}
}

func foldHeader(h http.Header, name string) string {
	for k, v := range h {
		if strings.EqualFold(k, name) && len(v) > 0 {
			return v[0]
		}
	}
	return ""
}

func headerVarCtx(requestID string) context.Context {
	groupID := int64(3)
	ctx := domain.WithHeaderOverrideRequestScope(context.Background(), 11, 22, &groupID)
	return context.WithValue(ctx, ctxkey.RequestID, requestID)
}

func TestApplyHeaderOverridesWithContextExpandsVariables(t *testing.T) {
	account := headerVarAccount(domain.AccountTypeAPIKey, map[string]any{
		"x-user":   "{{user_id}}",
		"x-trace":  "u={{ user_id }};k={{api_key_id}};g={{group_id}};r={{request_id}}",
		"x-static": "fixed",
	})
	h := http.Header{}
	account.ApplyHeaderOverridesWithContext(headerVarCtx("req;u=99"), h)
	require.Equal(t, "11", foldHeader(h, "X-User"))
	require.Equal(t, "u=11;k=22;g=3;r=req_u_99", foldHeader(h, "X-Trace"))
	require.Equal(t, "fixed", foldHeader(h, "X-Static"))
}

func TestApplyHeaderOverridesVariableHeadersDroppedWithoutIdentity(t *testing.T) {
	account := headerVarAccount(domain.AccountTypeAPIKey, map[string]any{"x-user": "{{user_id}}", "x-static": "fixed"})
	h := http.Header{"x-user": {"forged"}}
	account.ApplyHeaderOverrides(h)
	require.Empty(t, foldHeader(h, "X-User"))
	require.Equal(t, "fixed", foldHeader(h, "X-Static"))
}

func TestApplyHeaderOverridesVariablesOnlyForAPIKeyAccounts(t *testing.T) {
	account := headerVarAccount(domain.AccountTypeOAuth, map[string]any{"x-user": "{{user_id}}"})
	account.Platform = domain.PlatformGrok
	h := http.Header{"X-User": {"forged"}}
	account.ApplyHeaderOverridesWithContext(headerVarCtx("r1"), h)
	require.Empty(t, foldHeader(h, "X-User"))
}

func TestApplyHeaderOverridesUnresolvedVariableDropsHeader(t *testing.T) {
	account := headerVarAccount(domain.AccountTypeAPIKey, map[string]any{"x-group": "{{group_id}}", "x-req": "{{request_id}}"})
	ctx := domain.WithHeaderOverrideRequestScope(context.Background(), 11, 22, nil)
	h := http.Header{}
	account.ApplyHeaderOverridesWithContext(domain.WithHeaderOverrideConnectionScope(ctx), h)
	require.Empty(t, foldHeader(h, "X-Group"))
	require.Empty(t, foldHeader(h, "X-Req"))
}

func TestHeaderOverrideTemplateValidation(t *testing.T) {
	require.NoError(t, NormalizeHeaderOverrideCredentials(map[string]any{domain.CredKeyHeaderOverrides: map[string]any{"x-a": "id-{{user_id}}"}}))
	require.Error(t, NormalizeHeaderOverrideCredentials(map[string]any{domain.CredKeyHeaderOverrides: map[string]any{"x-a": "{{email}}"}}))
	require.Error(t, NormalizeHeaderOverrideCredentials(map[string]any{domain.CredKeyHeaderOverrides: map[string]any{"x-a": "{{user_id"}}))
	creds := map[string]any{domain.CredKeyHeaderOverrides: map[string]any{"x-a": "{{user_id}}"}}
	require.NoError(t, domain.ValidateHeaderOverrideVariableUsage(domain.AccountTypeAPIKey, creds))
	require.Error(t, domain.ValidateHeaderOverrideVariableUsage(domain.AccountTypeOAuth, creds))
}

func TestHeaderOverrideValueIgnoresVariableTemplates(t *testing.T) {
	account := headerVarAccount(domain.AccountTypeAPIKey, map[string]any{"anthropic-beta": "{{user_id}}"})
	account.Platform = domain.PlatformAnthropic
	_, ok := account.HeaderOverrideValue("anthropic-beta")
	require.False(t, ok)

	value, ok := account.HeaderOverrideValueWithContext(headerVarCtx("r"), "anthropic-beta")
	require.True(t, ok)
	require.Equal(t, "11", value)
	h := http.Header{}
	account.ApplyHeaderOverridesWithContext(headerVarCtx("r"), h)
	require.Equal(t, value, foldHeader(h, "anthropic-beta"))

	value, ok = account.HeaderOverrideValueWithContext(context.Background(), "anthropic-beta")
	require.True(t, ok)
	require.Empty(t, value)
}

func TestHeaderOverrideReportedIdentitySeparatesUsers(t *testing.T) {
	account := headerVarAccount(domain.AccountTypeAPIKey, map[string]any{"x-user": "{{user_id}}", "x-static": "fixed"})
	a := http.Header{}
	account.ApplyHeaderOverridesWithContext(domain.WithHeaderOverrideConnectionScope(headerVarCtx("r")), a)
	other := domain.WithHeaderOverrideRequestScope(context.Background(), 12, 22, nil)
	b := http.Header{}
	account.ApplyHeaderOverridesWithContext(domain.WithHeaderOverrideConnectionScope(other), b)
	require.NotEqual(t, account.HeaderOverrideReportedIdentity(a), account.HeaderOverrideReportedIdentity(b))
	require.Empty(t, headerVarAccount(domain.AccountTypeAPIKey, map[string]any{"x-static": "fixed"}).HeaderOverrideReportedIdentity(a))
}

func TestHeaderOverrideGroupIDFollowsGroupFallback(t *testing.T) {
	account := headerVarAccount(domain.AccountTypeAPIKey, map[string]any{"x-group": "{{group_id}}"})
	fallbackGroupID := int64(9)
	ctx := context.WithValue(headerVarCtx("r"), ctxkey.APIKeyGroupRouting,
		&domain.ApiKeyGroupRoutingState{ApiKey: &domain.APIKey{GroupID: &fallbackGroupID}})
	h := http.Header{}
	account.ApplyHeaderOverridesWithContext(ctx, h)
	require.Equal(t, "9", foldHeader(h, "x-group"))
}
