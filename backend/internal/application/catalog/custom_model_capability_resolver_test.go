package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type customModelConfigRepositoryStub struct {
	snapshot *domain.CustomModelRuntimeSnapshot
	loadErr  error
	loads    int
}

func (s *customModelConfigRepositoryStub) LoadRuntimeSnapshot(context.Context) (*domain.CustomModelRuntimeSnapshot, error) {
	s.loads++
	return s.snapshot, s.loadErr
}

func (s *customModelConfigRepositoryStub) ListConfigs(context.Context) ([]domain.CustomModelConfig, error) {
	return append([]domain.CustomModelConfig(nil), s.snapshot.Configs...), nil
}

func (s *customModelConfigRepositoryStub) GetConfig(context.Context, int64) (*domain.CustomModelConfig, error) {
	return nil, domain.ErrCustomModelConfigNotFound
}

func (s *customModelConfigRepositoryStub) CreateConfig(
	_ context.Context,
	input domain.CreateCustomModelConfigInput,
) (*domain.CustomModelConfig, error) {
	return &domain.CustomModelConfig{
		ID:           1,
		ModelName:    input.ModelName,
		PrefixMatch:  input.PrefixMatch,
		Capabilities: input.Capabilities,
		VideoAPIType: input.VideoAPIType,
		TemplateID:   input.TemplateID,
	}, nil
}

func (s *customModelConfigRepositoryStub) UpdateConfig(
	context.Context,
	int64,
	domain.UpdateCustomModelConfigInput,
) (*domain.CustomModelConfig, error) {
	return nil, domain.ErrCustomModelConfigNotFound
}

func (s *customModelConfigRepositoryStub) DeleteConfig(context.Context, int64) error {
	return nil
}

func (s *customModelConfigRepositoryStub) ListTemplates(context.Context) ([]domain.CustomModelRequestTemplate, error) {
	return nil, nil
}

func (s *customModelConfigRepositoryStub) GetTemplate(
	_ context.Context,
	id int64,
) (*domain.CustomModelRequestTemplate, error) {
	item, ok := s.snapshot.Templates[id]
	if !ok {
		return nil, domain.ErrCustomModelTemplateNotFound
	}
	return &item, nil
}

func (s *customModelConfigRepositoryStub) CreateTemplate(
	context.Context,
	domain.CreateCustomModelRequestTemplateInput,
) (*domain.CustomModelRequestTemplate, error) {
	return nil, nil
}

func (s *customModelConfigRepositoryStub) UpdateTemplate(
	context.Context,
	int64,
	domain.UpdateCustomModelRequestTemplateInput,
) (*domain.CustomModelRequestTemplate, error) {
	return nil, nil
}

func (s *customModelConfigRepositoryStub) DeleteTemplate(context.Context, int64) error {
	return nil
}

func customModelRuntimeFixture() *domain.CustomModelRuntimeSnapshot {
	templateID := int64(9)
	return &domain.CustomModelRuntimeSnapshot{
		Enabled: true,
		Configs: []domain.CustomModelConfig{
			{ModelName: "exact-model", Capabilities: []string{"image"}, TemplateID: &templateID},
			{ModelName: "vendor-", PrefixMatch: true, Capabilities: []string{"audio"}},
			{ModelName: "vendor-video-", PrefixMatch: true, Capabilities: []string{"video"}, VideoAPIType: "agnes"},
		},
		Templates: map[int64]domain.CustomModelRequestTemplate{
			9: {ID: 9, RequestAdapter: map[string]any{"version": float64(1)}},
		},
	}
}

func TestCustomModelRuntimeCachesAndUsesLongestPrefix(t *testing.T) {
	repo := &customModelConfigRepositoryStub{snapshot: customModelRuntimeFixture()}
	svc := NewCustomModelConfigService(repo)
	svc.cacheTTL = time.Hour
	ctx := context.Background()

	image, err := svc.HasCapability(ctx, "EXACT-MODEL", "image")
	require.NoError(t, err)
	require.True(t, image)
	video, err := svc.HasCapability(ctx, "vendor-video-v2", "video")
	require.NoError(t, err)
	require.True(t, video)
	audio, err := svc.HasCapability(ctx, "vendor-video-v2", "audio")
	require.NoError(t, err)
	require.False(t, audio, "the longest prefix must win")
	require.Equal(t, 1, repo.loads)
}

func TestCustomModelRuntimeCapabilityAndAdapterCache(t *testing.T) {
	repo := &customModelConfigRepositoryStub{snapshot: customModelRuntimeFixture()}
	svc := NewCustomModelConfigService(repo)
	svc.cacheTTL = time.Hour
	ctx := context.Background()

	videoType, configured, err := svc.ResolveVideoAPIType(ctx, "vendor-video-v2")
	require.NoError(t, err)
	require.True(t, configured)
	require.Equal(t, "agnes", videoType)
	audio, err := svc.HasCapability(ctx, "vendor-audio-v1", "audio")
	require.NoError(t, err)
	require.True(t, audio)
	adapter, ok, err := svc.ResolveRequestAdapter(ctx, "exact-model")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, float64(1), adapter["version"])
	require.Equal(t, 1, repo.loads)

	svc.InvalidateRuntimeCache()
	_, _, err = svc.ResolveRequestAdapter(ctx, "exact-model")
	require.NoError(t, err)
	require.Equal(t, 2, repo.loads)
}

func TestCustomModelRuntimeInheritsTemplateAttributes(t *testing.T) {
	snapshot := customModelRuntimeFixture()
	snapshot.Templates[9] = domain.CustomModelRequestTemplate{
		ID:             9,
		RequestAdapter: map[string]any{"version": float64(1)},
		Attributes: map[string]any{
			"image": map[string]any{
				"fields": []any{map[string]any{"key": "size", "type": "enum"}},
			},
		},
	}
	repo := &customModelConfigRepositoryStub{snapshot: snapshot}
	svc := NewCustomModelConfigService(repo)
	svc.cacheTTL = time.Hour
	ctx := context.Background()

	attributes, configured, err := svc.ResolveModelAttributes(ctx, "exact-model")
	require.NoError(t, err)
	require.True(t, configured)
	require.Contains(t, attributes, "image")

	_, configured, err = svc.ResolveModelAttributes(ctx, "vendor-audio-v1")
	require.NoError(t, err)
	require.False(t, configured, "models without a template expose no attributes")

	snapshot.Templates[9] = domain.CustomModelRequestTemplate{ID: 9}
	svc.InvalidateRuntimeCache()
	_, configured, err = svc.ResolveModelAttributes(ctx, "exact-model")
	require.NoError(t, err)
	require.False(t, configured, "empty template attributes must not constrain the model")
}

func TestCustomModelRuntimeListIsEmptyWhileFeatureIsDisabled(t *testing.T) {
	snapshot := customModelRuntimeFixture()
	snapshot.Enabled = false
	repo := &customModelConfigRepositoryStub{snapshot: snapshot}
	svc := NewCustomModelConfigService(repo)

	items, err := svc.ListEnabled(context.Background())
	require.NoError(t, err)
	require.Empty(t, items)
}

func TestCustomModelRuntimeKeepsLastSnapshotOnRefreshFailure(t *testing.T) {
	repo := &customModelConfigRepositoryStub{snapshot: customModelRuntimeFixture()}
	svc := NewCustomModelConfigService(repo)
	now := time.Unix(100, 0)
	svc.now = func() time.Time { return now }
	svc.cacheTTL = time.Second

	matched, err := svc.HasCapability(context.Background(), "exact-model", "image")
	require.NoError(t, err)
	require.True(t, matched)
	now = now.Add(2 * time.Second)
	repo.loadErr = errors.New("database unavailable")

	matched, err = svc.HasCapability(context.Background(), "exact-model", "image")
	require.NoError(t, err)
	require.True(t, matched)
	require.Equal(t, 2, repo.loads)
}

func TestCustomModelConfigCreateNormalizesAndRejectsInvalidCapabilities(t *testing.T) {
	repo := &customModelConfigRepositoryStub{snapshot: customModelRuntimeFixture()}
	svc := NewCustomModelConfigService(repo)

	_, err := svc.Create(context.Background(), domain.CreateCustomModelConfigInput{
		ModelName:    "new-model",
		Capabilities: []string{"unknown"},
	})
	require.ErrorIs(t, err, domain.ErrCustomModelConfigInvalid)

	created, err := svc.Create(context.Background(), domain.CreateCustomModelConfigInput{
		ModelName:    "  new-model  ",
		Capabilities: []string{"IMAGE", "image"},
		VideoAPIType: "agnes",
	})
	require.NoError(t, err)
	require.Equal(t, "new-model", created.ModelName)
	require.Equal(t, []string{"image"}, created.Capabilities)
	require.Empty(t, created.VideoAPIType)
}

func BenchmarkCustomModelCapabilityCached(b *testing.B) {
	repo := &customModelConfigRepositoryStub{snapshot: customModelRuntimeFixture()}
	svc := NewCustomModelConfigService(repo)
	svc.cacheTTL = time.Hour
	ctx := context.Background()
	_, _ = svc.HasCapability(ctx, "vendor-video-v2", "video")
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		matched, err := svc.HasCapability(ctx, "vendor-video-v2", "video")
		if err != nil || !matched {
			b.Fatalf("unexpected resolution: matched=%v err=%v", matched, err)
		}
	}
}
