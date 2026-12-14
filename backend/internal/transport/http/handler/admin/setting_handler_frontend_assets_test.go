package admin

import (
	"encoding/json"
	"net/http"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpdateFrontendAssets(t *testing.T) {
	const key = domain.SettingKeyFrontendAssets
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	admin := func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUserRole), domain.RoleAdmin)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Set("auth_method", "jwt")
	}
	change := map[string]any{key: map[string]any{"enabled": true, "global_origin": "local", "unknown_region": "cn"}}
	for _, actor := range []func(*gin.Context){nil, func(c *gin.Context) { admin(c); c.Set("auth_method", "admin_api_key") }, func(c *gin.Context) { admin(c); c.Set(string(middleware.ContextKeyUserRole), "operator") }} {
		res := doUpdateSettings(t, h, change, actor)
		require.Equal(t, http.StatusForbidden, res.Code)
		require.NotContains(t, repo.values, key)
	}
	res := doUpdateSettings(t, h, change, admin)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var result struct {
		Data struct {
			Assets  domain.FrontendAssets `json:"frontend_assets"`
			Origins []string              `json:"frontend_asset_origins"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &result))
	require.Len(t, result.Data.Origins, 2)
	require.Equal(t, domain.FrontendAssets{Enabled: true, ChinaOrigin: "https://sub2apicdnjs.linzefeng.top", GlobalOrigin: "local", UnknownRegion: "cn"}, result.Data.Assets)
	require.Contains(t, appendProductSettingChanges(nil, &appsettings.SystemSettings{}, &appsettings.SystemSettings{FrontendAssets: result.Data.Assets}), key)
	original := repo.values[key]
	for _, payload := range []map[string]any{{"site_name": "Other changes"}, {key: nil}, {key: map[string]any{}}} {
		require.Equal(t, http.StatusOK, doUpdateSettings(t, h, payload, nil).Code)
		require.Equal(t, original, repo.values[key])
	}
	for _, origin := range []string{"https://unlisted.example.com", "javascript:foo", "https://sub2apiword.chatapi.dpdns.org/other"} {
		res = doUpdateSettings(t, h, map[string]any{key: map[string]any{"china_origin": origin}, "site_name": "must not save"}, admin)
		require.Equal(t, http.StatusBadRequest, res.Code)
		require.Equal(t, original, repo.values[key])
		require.Equal(t, "Other changes", repo.values[domain.SettingKeySiteName])
	}
	res = doUpdateSettings(t, h, map[string]any{key: map[string]any{"enabled": false}}, admin)
	require.Equal(t, http.StatusOK, res.Code)
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &result))
	require.False(t, result.Data.Assets.Enabled)
	require.Equal(t, "local", result.Data.Assets.GlobalOrigin)
	require.Equal(t, "cn", result.Data.Assets.UnknownRegion)
	protected, _ := newStepUpSwitchTestHandler(t, map[string]string{domain.SettingKeyStepUpEnabled: "true"})
	require.Equal(t, http.StatusServiceUnavailable, doUpdateSettings(t, protected, change, admin).Code)
}
