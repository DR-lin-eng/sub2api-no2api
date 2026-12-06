//go:build unit

package antigravity

import (
	"context"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAntigravityGeminiCompat_OmitIncludeThoughtsConfig(t *testing.T) {
	claudeBody := []byte(`{"model":"gemini-2.5-pro","stream":true,"thinking":{"type":"enabled","budget_tokens":2048},"messages":[{"role":"user","content":"hi"}]}`)
	claudeReq := &antigravity.ClaudeRequest{Model: "gemini-2.5-pro", Stream: true}

	defaultSvc := &AntigravityGatewayService{
		settingService: appsettings.NewSettingService(nil, &config.Config{}),
	}
	withThoughts, err := defaultSvc.buildAntigravityCompatGeminiBody(context.Background(), claudeBody, claudeReq, "proj-1", "gemini-2.5-pro")
	require.NoError(t, err)
	require.True(t, gjson.GetBytes(withThoughts, "request.generationConfig.thinkingConfig.includeThoughts").Bool())

	omitSvc := &AntigravityGatewayService{
		settingService: appsettings.NewSettingService(nil, &config.Config{Gateway: config.GatewayConfig{AntigravityGeminiOmitIncludeThoughts: true}}),
	}
	omitted, err := omitSvc.buildAntigravityCompatGeminiBody(context.Background(), claudeBody, claudeReq, "proj-1", "gemini-2.5-pro")
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(omitted, "request.generationConfig.thinkingConfig.includeThoughts").Exists())
}
