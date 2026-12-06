package settings

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

type openAIWSModeRouterSettingRepo struct {
	values map[string]string
}

func (r *openAIWSModeRouterSettingRepo) Get(_ context.Context, key string) (*domain.Setting, error) {
	value, ok := r.values[key]
	if !ok {
		return nil, domain.ErrSettingNotFound
	}
	return &domain.Setting{Key: key, Value: value}, nil
}

func (r *openAIWSModeRouterSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	value, ok := r.values[key]
	if !ok {
		return "", domain.ErrSettingNotFound
	}
	return value, nil
}

func (r *openAIWSModeRouterSettingRepo) Set(_ context.Context, key, value string) error {
	r.values[key] = value
	return nil
}

func (r *openAIWSModeRouterSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	result := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, ok := r.values[key]; ok {
			result[key] = value
		}
	}
	return result, nil
}

func (r *openAIWSModeRouterSettingRepo) SetMultiple(_ context.Context, settings map[string]string) error {
	for key, value := range settings {
		r.values[key] = value
	}
	return nil
}

func (r *openAIWSModeRouterSettingRepo) GetAll(_ context.Context) (map[string]string, error) {
	result := make(map[string]string, len(r.values))
	for key, value := range r.values {
		result[key] = value
	}
	return result, nil
}

func (r *openAIWSModeRouterSettingRepo) Delete(_ context.Context, key string) error {
	delete(r.values, key)
	return nil
}

func TestSettingServiceOpenAIWSModeRouterV2FallsBackToConfig(t *testing.T) {
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
	repo := &openAIWSModeRouterSettingRepo{values: map[string]string{}}
	svc := NewSettingService(repo, cfg)

	require.NoError(t, svc.LoadOpenAIWSModeRouterV2Setting(context.Background()))
	require.True(t, svc.IsOpenAIWSModeRouterV2Enabled(context.Background()))
	require.True(t, svc.ParseSettings(map[string]string{}).OpenAIWSModeRouterV2Enabled)
}

var benchmarkOpenAIWSModeRouterV2Enabled bool

func BenchmarkSettingServiceIsOpenAIWSModeRouterV2Enabled(b *testing.B) {
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
	settings := NewSettingService(&openAIWSModeRouterSettingRepo{values: map[string]string{}}, cfg)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		benchmarkOpenAIWSModeRouterV2Enabled = settings.IsOpenAIWSModeRouterV2Enabled(ctx)
	}
}
