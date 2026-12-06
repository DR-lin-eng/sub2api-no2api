package media

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type mediaStudioSettingRepoStub struct {
	ports.SettingRepository
	values map[string]string
}

func (s *mediaStudioSettingRepoStub) GetValue(_ context.Context, key string) (string, error) {
	val, ok := s.values[key]
	if !ok {
		return "", domain.ErrSettingNotFound
	}
	return val, nil
}

func (s *mediaStudioSettingRepoStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := s.values[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

func (s *mediaStudioSettingRepoStub) Set(_ context.Context, key, value string) error {
	if s.values == nil {
		s.values = map[string]string{}
	}
	s.values[key] = value
	return nil
}

type mediaStudioGroupRepoStub struct {
	ports.GroupRepository
	groups map[int64]*domain.Group
}

func (g *mediaStudioGroupRepoStub) GetByID(_ context.Context, id int64) (*domain.Group, error) {
	return g.groups[id], nil
}

func TestMediaStudioSaveGroupRoutesSupportsSameGroupMultipleModalitiesAndChat(t *testing.T) {
	settings := &mediaStudioSettingRepoStub{values: map[string]string{}}
	groups := &mediaStudioGroupRepoStub{groups: map[int64]*domain.Group{
		1: {ID: 1, Name: "OpenAI", Platform: domain.PlatformOpenAI, Status: domain.StatusActive},
		2: {ID: 2, Name: "Multimodal", Platform: domain.PlatformMultimodal, Status: domain.StatusActive},
	}}
	svc := NewMediaStudioService(settings, groups, nil, nil, nil)

	saved, err := svc.SaveGroupRoutes(context.Background(), MediaStudioGroupRoutes{
		{GroupID: 1, MediaType: "image", Priority: 0, Enabled: true, Models: []string{"gpt-image-2"}},
		{GroupID: 1, MediaType: "chat", Priority: 1, Enabled: true, Models: []string{"gpt-4o", "gpt-5"}},
		{GroupID: 2, MediaType: "video", Priority: 2, Enabled: true, Models: []string{"seedance-1"}},
	})
	require.NoError(t, err)
	require.Len(t, saved, 3)
	require.Equal(t, "image", saved[0].MediaType)
	require.Equal(t, "chat", saved[1].MediaType)
	require.Equal(t, []string{"gpt-4o", "gpt-5"}, saved[1].Models)

	loaded, err := svc.GetGroupRoutes(context.Background())
	require.NoError(t, err)
	require.Equal(t, saved, loaded)

	// Multimodal group must be rejected for chat modality.
	_, err = svc.SaveGroupRoutes(context.Background(), MediaStudioGroupRoutes{
		{GroupID: 2, MediaType: "chat", Priority: 0, Enabled: true, Models: []string{"some-model"}},
	})
	require.ErrorIs(t, err, ErrMediaStudioGroupRouteInvalid)

	// Verify serialized JSON keeps array shape.
	var decoded MediaStudioGroupRoutes
	require.NoError(t, json.Unmarshal([]byte(settings.values[SettingKeyMediaStudioGroupRoutes]), &decoded))
	require.Len(t, decoded, 3)
}

func TestIsMediaStudioAPIKeyName(t *testing.T) {
	require.True(t, domain.IsMediaStudioAPIKeyName("Media Studio"))
	require.True(t, domain.IsMediaStudioAPIKeyName("  media studio  "))
	require.False(t, domain.IsMediaStudioAPIKeyName("My Key"))
}

func TestMediaStudioEnrichGroupOptionPricing(t *testing.T) {
	svc := NewMediaStudioService(nil, nil, nil, nil, nil)
	p1k := 0.04
	p2k := 0.08
	p4k := 0.12
	group := domain.Group{
		ID:             2,
		Name:           "Studio Eco",
		Platform:       domain.PlatformOpenAI,
		Status:         domain.StatusActive,
		RateMultiplier: 0.5,
		ImagePrice1K:   &p1k,
		ImagePrice2K:   &p2k,
		ImagePrice4K:   &p4k,
	}

	imageOpt := MediaStudioGroupOption{
		GroupID:   2,
		GroupName: "Studio Eco",
		Platform:  domain.PlatformOpenAI,
		MediaType: "image",
		Models:    []string{"gpt-image-2"},
	}
	svc.enrichGroupOptionPricing(context.Background(), 1, &imageOpt, group)
	require.Equal(t, 0.5, imageOpt.RateMultiplier)
	require.Contains(t, imageOpt.ImagePricing, "gpt-image-2")
	pricing := imageOpt.ImagePricing["gpt-image-2"]
	require.NotNil(t, pricing.Price1K)
	require.NotNil(t, pricing.Price2K)
	require.NotNil(t, pricing.Price4K)
	require.NotNil(t, pricing.MinPrice)
	require.NotNil(t, pricing.MaxPrice)
	require.InDelta(t, 0.02, *pricing.Price1K, 1e-6)
	require.InDelta(t, 0.04, *pricing.Price2K, 1e-6)
	require.InDelta(t, 0.06, *pricing.Price4K, 1e-6)
	require.InDelta(t, 0.02, *pricing.MinPrice, 1e-6)
	require.InDelta(t, 0.06, *pricing.MaxPrice, 1e-6)

	chatOpt := MediaStudioGroupOption{
		GroupID:   2,
		GroupName: "Studio Eco",
		Platform:  domain.PlatformOpenAI,
		MediaType: "chat",
		Models:    []string{"gpt-4o"},
	}
	svc.enrichGroupOptionPricing(context.Background(), 1, &chatOpt, group)
	require.Equal(t, 0.5, chatOpt.RateMultiplier)
	require.Empty(t, chatOpt.ImagePricing)
}
