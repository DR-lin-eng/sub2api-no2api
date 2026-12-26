//go:build unit

package admin

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpdateSettingsFrontendURLAllowlistNormalizePreserveAndClear(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{
		domain.SettingKeyFrontendURLAllowlist: `["https://existing.example.com"]`,
	})
	updated := doUpdateSettings(t, h, map[string]any{
		"frontend_url_allowlist": []string{" https://mirror.example.com/ ", "https://mirror.example.com", "https://alt.example.com/app/"},
	}, nil)
	require.Equal(t, 200, updated.Code, updated.Body.String())
	require.JSONEq(t, `["https://mirror.example.com","https://alt.example.com/app"]`, repo.values[domain.SettingKeyFrontendURLAllowlist])
	require.Contains(t, updated.Body.String(), `"frontend_url_allowlist":["https://mirror.example.com","https://alt.example.com/app"]`)

	omitted := doUpdateSettings(t, h, map[string]any{"site_name": "Partial update"}, nil)
	require.Equal(t, 200, omitted.Code, omitted.Body.String())
	require.JSONEq(t, `["https://mirror.example.com","https://alt.example.com/app"]`, repo.values[domain.SettingKeyFrontendURLAllowlist])

	cleared := doUpdateSettings(t, h, map[string]any{"frontend_url_allowlist": []string{}}, nil)
	require.Equal(t, 200, cleared.Code, cleared.Body.String())
	require.JSONEq(t, `[]`, repo.values[domain.SettingKeyFrontendURLAllowlist])
}

func TestUpdateSettingsFrontendURLAllowlistRejectsUnsafeURL(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{
		domain.SettingKeyFrontendURLAllowlist: `["https://existing.example.com"]`,
	})
	for _, value := range []string{
		"ftp://mirror.example.com", "/relative", "https://user:pass@mirror.example.com",
		"https://mirror.example.com?next=https://attacker.example", "https://*.example.com",
	} {
		rec := doUpdateSettings(t, h, map[string]any{"frontend_url_allowlist": []string{value}}, nil)
		require.Equal(t, 400, rec.Code, value)
		require.JSONEq(t, `["https://existing.example.com"]`, repo.values[domain.SettingKeyFrontendURLAllowlist], value)
	}
}

func TestResetFrontendsRequireAdminAndPreserveOmissions(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	for _, body := range []map[string]any{{"site_name": "example"}, {"frontend_url_allowlist": nil}} {
		require.Equal(t, 200, doUpdateSettings(t, h, body, nil).Code)
		require.NotContains(t, repo.values, domain.SettingKeyFrontendURLAllowlist)
	}
	for _, body := range []map[string]any{{"frontend_url_allowlist": []string{"https://new.example"}}, {"frontend_url": "https://new.example"}} {
		rec := doUpdateSettings(t, h, body, func(c *gin.Context) { c.Set(string(middleware.ContextKeyUserRole), "settings_staff") })
		require.Equal(t, 403, rec.Code)
		require.NotContains(t, repo.values, domain.SettingKeyFrontendURLAllowlist)
	}
}
