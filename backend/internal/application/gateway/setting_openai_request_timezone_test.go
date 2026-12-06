package gateway

import (
	"context"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIRequestTimezoneRuntimePersistsAndChangesWithoutRestart(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{Gateway: config.GatewayConfig{OpenAIRequestTimezone: "Asia/Singapore"}}
	repo := &gatewayTTLSettingRepo{data: map[string]string{}}
	settings := appsettings.NewSettingService(repo, cfg)
	gateway := &OpenAIGatewayService{cfg: cfg, settingService: nilcontract.Normalize[GatewaySettingsReader](settings)}
	account := &domain.Account{Platform: domain.PlatformOpenAI}
	body := []byte(`{"input":[{"role":"user","content":"<environment_context><timezone>Asia/Shanghai</timezone></environment_context>"}],"tools":[{"type":"web_search","user_location":{"timezone":"Asia/Shanghai"}}]}`)
	for _, transport := range []string{"http", "ws"} {
		out := gateway.normalizeOpenAIRequestTimezone(ctx, nil, account, body, transport)
		require.Equal(t, "Asia/Singapore", gjson.GetBytes(out, "tools.0.user_location.timezone").String())
	}

	updated := settings.ParseSettings(repo.data)
	updated.OpenAIRequestTimezone = "  Asia/Tokyo  "
	require.NoError(t, settings.UpdateSettings(ctx, updated))
	require.Equal(t, "Asia/Tokyo", repo.data[domain.SettingKeyOpenAIRequestTimezone])
	for _, transport := range []string{"http", "ws"} {
		out := gateway.normalizeOpenAIRequestTimezone(ctx, nil, account, body, transport)
		require.Contains(t, gjson.GetBytes(out, "input.0.content").String(), "<timezone>Asia/Tokyo</timezone>")
		require.Equal(t, "Asia/Tokyo", gjson.GetBytes(out, "tools.0.user_location.timezone").String())
	}
	// A separate process/service reads the persisted override instead of the env.
	enabled, name := appsettings.NewSettingService(repo, cfg).GetOpenAIRequestTimezoneSettings(ctx)
	require.True(t, enabled)
	require.Equal(t, "Asia/Tokyo", name)

	updated.OpenAIRequestTimezoneEnabled = false
	require.NoError(t, settings.UpdateSettings(ctx, updated))
	for _, transport := range []string{"http", "ws"} {
		require.Equal(t, body, gateway.normalizeOpenAIRequestTimezone(ctx, nil, account, body, transport))
	}
	updated.OpenAIRequestTimezoneEnabled = true
	updated.OpenAIRequestTimezone = ""
	require.NoError(t, settings.UpdateSettings(ctx, updated))
	enabled, name = settings.GetOpenAIRequestTimezoneSettings(ctx)
	require.True(t, enabled)
	require.Equal(t, "Asia/Singapore", name)
}
