package catalog

import (
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestChannelVideoRulesValidateNotesAndExactNames(t *testing.T) {
	const platform = domain.PlatformMultimodal
	parse := func(models map[string]any) (ChannelVideoRules, error) {
		return ParseChannelVideoRules(map[string]any{VideoRulesKey: map[string]any{platform: models}})
	}
	for _, invalid := range []map[string]any{
		{"movie*": map[string]any{}},
		{"movie": map[string]any{}, "MOVIE": map[string]any{}},
		{"movie": map[string]any{"note": strings.Repeat("字", 1001)}},
		{"movie": map[string]any{"show_note": "true"}},
		{"movie": map[string]any{"limits": map[string]any{"note": "invalid"}}},
		{"movie": map[string]any{"limits": map[string]any{"reference_source": "ftp"}}},
		{"movie": map[string]any{"limits": map[string]any{"resolutions": []any{"720p", "720p"}}}},
		{"movie": map[string]any{"limits": map[string]any{"aspect_ratios": []any{"unsupported"}}}},
		{"movie": map[string]any{"limits": map[string]any{"duration": map[string]any{"min": 1, "max": 46}}}},
	} {
		_, err := parse(invalid)
		require.Error(t, err)
	}
	rules, err := parse(map[string]any{
		"Movie 2":      map[string]any{"note": "private"},
		"Movie 2 Fast": map[string]any{"note": "  说明  ", "show_note": true},
		"clip":         map[string]any{"limits": map[string]any{"file_types": []any{"image", "video"}, "max_files": map[string]any{"image": 1}}},
	})
	require.NoError(t, err)
	require.False(t, rules.HasModel("Movie 2"))
	require.Nil(t, rules.Limits(platform, "Movie 2"))
	require.Nil(t, rules.Limits(platform, "Movie 2 Fast Plus"))
	require.Nil(t, rules.Limits(domain.PlatformGrok, "Movie 2 Fast"))
	require.Equal(t, map[string]any{"note": "说明"}, rules.Limits(platform, "movie 2 FAST"))
	first := rules.Limits(platform, "clip")
	firstTypes, ok := first["file_types"].([]any)
	require.True(t, ok)
	firstTypes[0] = "audio"
	firstCounts, ok := first["max_files"].(map[string]any)
	require.True(t, ok)
	firstCounts["image"] = 42
	second := rules.Limits(platform, "clip")
	secondCounts, ok := second["max_files"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, []any{"image", "video"}, second["file_types"])
	require.Equal(t, float64(1), secondCounts["image"])
}

func TestChannelVideoRulesRespectGlobalLimits(t *testing.T) {
	global, err := normalizeCustomModelMediaLimits(map[string]any{
		"allow_upload": true, "file_types": []string{"image", "audio"}, "max_files": map[string]int{"image": 1, "audio": 2},
		"duration": map[string]int{"min": 5, "max": 15},
	})
	require.NoError(t, err)
	channel, err := normalizeChannelLimits(map[string]any{
		"file_types": []any{"image", "video"}, "max_files": map[string]int{"image": 3, "video": 2},
		"duration": map[string]int{"min": 8, "max": 45},
	})
	require.NoError(t, err)
	limits := IntersectVideoLimits(global, channel)
	require.Equal(t, []string{"image"}, limits["file_types"])
	require.Equal(t, map[string]int{"image": 1, "audio": 2, "video": 2}, limits["max_files"])
	require.Equal(t, map[string]int{"min": 8, "max": 15}, limits["duration"])
	require.NoError(t, ValidateVideoInput(limits, []byte(`{"duration":10,"image":"https://cdn.example/1.png"}`), ""))
	for _, raw := range []string{
		`{"duration":16}`, `{"duration":5}`, `{"audio":"https://cdn.example/1.mp3"}`,
		`{"images":["https://cdn.example/1.png","https://cdn.example/2.png"]}`,
	} {
		require.Error(t, ValidateVideoInput(limits, []byte(raw), ""))
	}
	require.Equal(t, false, IntersectVideoLimits(map[string]any{"allow_upload": false}, map[string]any{"allow_upload": true})["allow_upload"])
	require.Equal(t, []string{"image", "audio"}, global["file_types"])
}
