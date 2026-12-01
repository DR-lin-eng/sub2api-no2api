//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestContentModerationEngineProfilesKeepBothEnginesAndSwitch(t *testing.T) {
	settings := &contentModerationTestSettingRepo{values: map[string]string{}}
	svc := NewContentModerationService(settings, &contentModerationTestRepo{}, nil, nil, nil, nil, nil)
	ctx := context.Background()

	openAIURL, openAIKeys := "https://openai.example", []string{"sk-openai-1"}
	_, err := svc.UpdateConfig(ctx, UpdateContentModerationConfigInput{BaseURL: &openAIURL, APIKeys: &openAIKeys})
	require.NoError(t, err)

	tsURL, tsModel, tsKeys := "https://typesafe.example", "jev-test", []string{"ts-key-1"}
	view, err := svc.UpdateConfig(ctx, UpdateContentModerationConfigInput{EngineConfigs: map[string]UpdateContentModerationEngineInput{
		ContentModerationEngineTypeSafe: {BaseURL: &tsURL, Model: &tsModel, APIKeys: &tsKeys},
	}})
	require.NoError(t, err)
	require.Equal(t, ContentModerationEngineOpenAI, view.Engine)
	require.Equal(t, openAIURL, view.BaseURL)
	require.Equal(t, tsURL, view.EngineConfigs[ContentModerationEngineTypeSafe].BaseURL)
	require.Equal(t, 1, view.EngineConfigs[ContentModerationEngineTypeSafe].APIKeyCount)

	engine := ContentModerationEngineTypeSafe
	view, err = svc.UpdateConfig(ctx, UpdateContentModerationConfigInput{Engine: &engine})
	require.NoError(t, err)
	require.Equal(t, ContentModerationEngineTypeSafe, view.Engine)
	require.Equal(t, tsURL, view.BaseURL)
	require.Equal(t, tsModel, view.Model)
	require.Equal(t, openAIURL, view.EngineConfigs[ContentModerationEngineOpenAI].BaseURL)

	cfg, err := svc.loadConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"ts-key-1"}, cfg.apiKeys())
	require.ElementsMatch(t, []string{"ts-key-1", "sk-openai-1"}, cfg.allEngineAPIKeys())

	engine = ContentModerationEngineOpenAI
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
	require.Equal(t, ContentModerationEngineTypeSafe, cfg.Engine)
	require.Equal(t, "https://ts.example", cfg.BaseURL)
	openai := cfg.engineProfile(ContentModerationEngineOpenAI)
	require.Equal(t, defaultContentModerationBaseURL, openai.BaseURL)
	require.Empty(t, openai.APIKeys)

	run := cfg.forEngine(ContentModerationEngineOpenAI)
	require.Equal(t, ContentModerationEngineOpenAI, run.Engine)
	require.Equal(t, defaultContentModerationBaseURL, run.BaseURL)
	require.Equal(t, "https://ts.example", cfg.BaseURL, "forEngine must not mutate the source config")
}

func TestContentModerationEngineConfigsRejectUnknownEngine(t *testing.T) {
	svc := NewContentModerationService(&contentModerationTestSettingRepo{values: map[string]string{}}, &contentModerationTestRepo{}, nil, nil, nil, nil, nil)
	_, err := svc.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{EngineConfigs: map[string]UpdateContentModerationEngineInput{"bogus": {}}})
	require.ErrorIs(t, err, ErrContentModerationEngineInvalid)
}

func TestContentModerationEngineMetaCountsSkippedImages(t *testing.T) {
	cfg := &ContentModerationConfig{Engine: ContentModerationEngineTypeSafe, Model: "jev"}
	meta := contentModerationEngineMeta(cfg, []moderationAPIInputPart{{Type: "text"}, {Type: "image_url"}, {Type: "image_url"}})
	require.Equal(t, &ContentModerationEngineMeta{Engine: "typesafe", Model: "jev", RulesVersion: TypeSafeModerationRulesVersion, SkippedImages: 2}, meta)

	meta = contentModerationEngineMeta(&ContentModerationConfig{Engine: ContentModerationEngineOpenAI, Model: "omni"}, "text")
	require.Equal(t, &ContentModerationEngineMeta{Engine: "openai", Model: "omni"}, meta)
}
