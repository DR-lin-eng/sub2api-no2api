//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestChannelVideoRulesPersistIndependently(t *testing.T) {
	ctx := t.Context()
	client := testEntClient(t)
	repo := NewChannelRepository(integrationDB)
	service := routing.NewChannelService(repo, nil, nil, nil)
	const model = "movie 2.5"
	create := func(maxImages int, show bool) (int64, int64) {
		name := fmt.Sprintf("video-rules-%d-%d", maxImages, time.Now().UnixNano())
		g := mustCreateGroup(t, client, &domain.Group{Name: name, Platform: domain.PlatformMultimodal, RateMultiplier: 1})
		t.Cleanup(func() { require.NoError(t, client.Group.DeleteOneID(g.ID).Exec(context.Background())) })
		ch, err := service.Create(ctx, &routing.CreateChannelInput{Name: name, GroupIDs: []int64{g.ID},
			FeaturesConfig: map[string]any{catalog.VideoRulesKey: map[string]any{
				domain.PlatformMultimodal: map[string]any{
					model: map[string]any{"note": "internal note", "show_note": show, "limits": map[string]any{
						"max_files": map[string]any{"image": maxImages}, "file_types": []any{"image"}, "max_prompt_chars": 9000,
					}},
					"other": map[string]any{"limits": map[string]any{"allow_upload": false}},
				},
			}},
		})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, repo.Delete(context.Background(), ch.ID)) })
		require.Empty(t, ch.ModelPricing)
		require.Contains(t, ch.FeaturesConfig, catalog.VideoRulesKey)
		return ch.ID, g.ID
	}
	first, a := create(1, false)
	_, b := create(2, true)
	service = routing.NewChannelService(repo, nil, nil, nil)
	check := func() {
		left, err := service.VideoRulesForGroup(ctx, a)
		require.NoError(t, err)
		right, err := service.VideoRulesForGroup(ctx, b)
		require.NoError(t, err)
		require.Nil(t, left.Limits(domain.PlatformOpenAI, model))
		require.NotContains(t, left.Limits(domain.PlatformMultimodal, model), "note")
		require.Equal(t, "internal note", right.Limits(domain.PlatformMultimodal, "MOVIE 2.5")["note"])
		require.Equal(t, false, left.Limits(domain.PlatformMultimodal, "other")["allow_upload"])
		input := []byte("{\"images\":[\"https://cdn.example/1.png\",\"https://cdn.example/2.png\"]}")
		require.Error(t, catalog.ValidateVideoInput(left.Limits(domain.PlatformMultimodal, model), input, ""))
		require.NoError(t, catalog.ValidateVideoInput(right.Limits(domain.PlatformMultimodal, model), input, ""))
	}
	check()
	oldClient, err := service.Update(ctx, first, &routing.UpdateChannelInput{FeaturesConfig: map[string]any{"bedrock_cc_compat": false}})
	require.NoError(t, err)
	require.Contains(t, oldClient.FeaturesConfig, catalog.VideoRulesKey)
	check()
	_, err = service.Update(ctx, first, &routing.UpdateChannelInput{FeaturesConfig: map[string]any{catalog.VideoRulesKey: map[string]any{}}})
	require.NoError(t, err)
	left, err := service.VideoRulesForGroup(ctx, a)
	require.NoError(t, err)
	require.Nil(t, left.Limits(domain.PlatformMultimodal, model))
	right, err := service.VideoRulesForGroup(ctx, b)
	require.NoError(t, err)
	require.NotEmpty(t, right.Limits(domain.PlatformMultimodal, model))
}
