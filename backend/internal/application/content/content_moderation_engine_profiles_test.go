//go:build unit

package content

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestContentModerationEngineProfilesKeepBothEnginesAndSwitch(t *testing.T) {
	settings := &testutil.ContentModerationTestSettingRepo{Values: map[string]string{}}
	svc := NewContentModerationService(settings, &testutil.ContentModerationTestRepo{}, nil, nil, nil, nil, nil)
	ctx := context.Background()

	openAIURL, openAIKeys := "https://openai.example", []string{"sk-openai-1"}
	_, err := svc.UpdateConfig(ctx, UpdateContentModerationConfigInput{BaseURL: &openAIURL, APIKeys: &openAIKeys})
	require.NoError(t, err)

	tsURL, tsModel, tsKeys := "https://typesafe.example", "jev-test", []string{"ts-key-1"}
	view, err := svc.UpdateConfig(ctx, UpdateContentModerationConfigInput{EngineConfigs: map[string]UpdateContentModerationEngineInput{
		domain.ContentModerationEngineTypeSafe: {BaseURL: &tsURL, Model: &tsModel, APIKeys: &tsKeys},
	}})
	require.NoError(t, err)
	require.Equal(t, domain.ContentModerationEngineOpenAI, view.Engine)
	require.Equal(t, openAIURL, view.BaseURL)
	require.Equal(t, tsURL, view.EngineConfigs[domain.ContentModerationEngineTypeSafe].BaseURL)
	require.Equal(t, 1, view.EngineConfigs[domain.ContentModerationEngineTypeSafe].APIKeyCount)

	engine := domain.ContentModerationEngineTypeSafe
	view, err = svc.UpdateConfig(ctx, UpdateContentModerationConfigInput{Engine: &engine})
	require.NoError(t, err)
	require.Equal(t, domain.ContentModerationEngineTypeSafe, view.Engine)
	require.Equal(t, tsURL, view.BaseURL)
	require.Equal(t, tsModel, view.Model)
	require.Equal(t, openAIURL, view.EngineConfigs[domain.ContentModerationEngineOpenAI].BaseURL)

	cfg, err := svc.loadConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"ts-key-1"}, cfg.apiKeys())
	require.ElementsMatch(t, []string{"ts-key-1", "sk-openai-1"}, cfg.allEngineAPIKeys())

	engine = domain.ContentModerationEngineOpenAI
	view, err = svc.UpdateConfig(ctx, UpdateContentModerationConfigInput{Engine: &engine})
	require.NoError(t, err)
	require.Equal(t, openAIURL, view.BaseURL)
	require.Equal(t, 1, view.APIKeyCount)
}

func TestContentModerationLegacyFlatConfigStaysActiveProfile(t *testing.T) {
	raw, err := json.Marshal(map[string]any{"engine": "typesafe", "base_url": "https://ts.example", "model": "jev-x", "api_keys": []string{"k"}})
	require.NoError(t, err)
	var cfg ContentModerationConfig
	require.NoError(t, json.Unmarshal(raw, &cfg))
	cfg.normalize()
	require.Equal(t, domain.ContentModerationEngineTypeSafe, cfg.Engine)
	require.Equal(t, "https://ts.example", cfg.BaseURL)
	openai := cfg.engineProfile(domain.ContentModerationEngineOpenAI)
	require.Equal(t, domain.DefaultContentModerationBaseURL, openai.BaseURL)
	require.Empty(t, openai.APIKeys)

	run := cfg.forEngine(domain.ContentModerationEngineOpenAI)
	require.Equal(t, domain.ContentModerationEngineOpenAI, run.Engine)
	require.Equal(t, domain.DefaultContentModerationBaseURL, run.BaseURL)
	require.Equal(t, "https://ts.example", cfg.BaseURL, "forEngine must not mutate the source config")
}

func TestContentModerationEngineConfigsRejectUnknownEngine(t *testing.T) {
	svc := NewContentModerationService(&testutil.ContentModerationTestSettingRepo{Values: map[string]string{}}, &testutil.ContentModerationTestRepo{}, nil, nil, nil, nil, nil)
	_, err := svc.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{EngineConfigs: map[string]UpdateContentModerationEngineInput{"bogus": {}}})
	require.ErrorIs(t, err, ErrContentModerationEngineInvalid)
}

func TestContentModerationEngineMetaCountsSkippedImages(t *testing.T) {
	cfg := &ContentModerationConfig{Engine: domain.ContentModerationEngineTypeSafe, Model: "jev"}
	meta := contentModerationEngineMeta(cfg, []moderationAPIInputPart{{Type: "text"}, {Type: "image_url"}, {Type: "image_url"}})
	require.Equal(t, &domain.ContentModerationEngineMeta{Engine: "typesafe", Model: "jev", RulesVersion: TypeSafeModerationRulesVersion, SkippedImages: 2}, meta)

	meta = contentModerationEngineMeta(&ContentModerationConfig{Engine: domain.ContentModerationEngineOpenAI, Model: "omni"}, "text")
	require.Equal(t, &domain.ContentModerationEngineMeta{Engine: "openai", Model: "omni"}, meta)
}
