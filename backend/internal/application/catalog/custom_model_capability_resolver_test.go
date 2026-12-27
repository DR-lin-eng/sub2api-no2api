package catalog

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"strings"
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

func TestCustomModelVideoLimitsNormalizeAndValidateAttachments(t *testing.T) {
	limits, err := normalizeChannelLimits(map[string]any{
		"allow_upload": true,
		"file_types":   []any{"image", "video"},
		"mime_types": map[string]any{
			"image": []any{"IMAGE/PNG", "image/webp"},
			"video": []any{"video/mp4"},
		},
		"max_files":              map[string]any{"image": float64(2), "video": float64(1)},
		"max_file_size_mb":       map[string]any{"image": float64(1)},
		"max_total_files":        float64(3),
		"max_total_file_size_mb": float64(2),
		"max_prompt_chars":       float64(5),
		"duration":               map[string]any{"min": float64(4), "max": float64(30)},
	})
	require.NoError(t, err)
	formats, ok := limits["mime_types"].(map[string][]string)
	require.True(t, ok)
	require.Equal(t, []string{"image/png", "image/webp"}, formats["image"])

	snapshot := &domain.CustomModelRuntimeSnapshot{Enabled: true, Configs: []domain.CustomModelConfig{{
		ModelName: "limited-video", Capabilities: []string{"video"}, MediaLimits: limits,
	}}}
	service := NewCustomModelConfigService(&customModelConfigRepositoryStub{snapshot: snapshot})
	service.cacheTTL = time.Hour

	valid := `{"model":"limited-video","prompt":"scene","duration":8,"images":["https://cdn.example/a.png"],"videos":["https://cdn.example/b.mp4"]}`
	require.NoError(t, service.ValidateVideoRequest(t.Context(), "limited-video", []byte(valid)))

	tooMany := `{"model":"limited-video","prompt":"scene","duration":8,"images":["https://cdn.example/a.png","https://cdn.example/b.png","https://cdn.example/c.png"]}`
	require.ErrorContains(t, service.ValidateVideoRequest(t.Context(), "limited-video", []byte(tooMany)), "allows at most 2 image")

	badMIME := `{"model":"limited-video","prompt":"scene","duration":8,"images":["data:image/jpeg;base64,YWJj"]}`
	require.ErrorContains(t, service.ValidateVideoRequest(t.Context(), "limited-video", []byte(badMIME)), "does not accept image references with media type image/jpeg")

	tooLongPrompt := `{"model":"limited-video","prompt":"abcdef","duration":8}`
	require.ErrorContains(t, service.ValidateVideoRequest(t.Context(), "limited-video", []byte(tooLongPrompt)), "prompts up to 5 characters")

	large := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 1024*1024+1)))
	tooLarge := fmt.Sprintf(`{"model":"limited-video","prompt":"ok","duration":8,"images":["data:image/png;base64,%s"]}`, large)
	require.ErrorContains(t, service.ValidateVideoRequest(t.Context(), "limited-video", []byte(tooLarge)), "up to 1 MB")

	_, err = normalizeChannelLimits(map[string]any{"mime_types": map[string]any{"image": []any{"image/svg+xml"}}})
	require.Error(t, err)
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

func TestVideoInputCountsEverySupportedField(t *testing.T) {
	disabled := map[string]any{"allow_upload": false}
	for _, field := range []string{"image", "images", "image_url", "image_urls", "first_frame", "last_frame", "reference_images", "reference_image_urls", "video", "videos", "video_url", "video_urls", "reference_videos", "referenceVideos", "audio", "audios", "audio_url", "audio_urls", "reference_audios"} {
		raw, _ := json.Marshal(map[string]any{field: []any{map[string]string{"url": "https://cdn.example/ref"}}})
		require.ErrorContains(t, ValidateVideoInput(disabled, raw, ""), "does not allow", field)
	}
	configured, err := normalizeChannelLimits(map[string]any{
		"allow_upload": true, "file_types": []any{"image", "audio"}, "min_files": map[string]int{"image": 1},
		"max_files": map[string]int{"image": 2}, "max_total_files": 2, "max_prompt_chars": 3,
	})
	require.NoError(t, err)
	// Exercise the JSONB round trip as well as the typed admin representation.
	raw, err := json.Marshal(configured)
	require.NoError(t, err)
	var limits map[string]any
	require.NoError(t, json.Unmarshal(raw, &limits))
	valid := []byte("{\"image\":{\"image_url\":\"https://cdn.example/ref\"},\"prompt\":\"云🌄雨\",\"audio\":\"https://cdn.example/a.mp3\"}")
	require.NoError(t, ValidateVideoInput(limits, valid, ""))
	for _, tc := range []struct{ payload, reason string }{
		{"{}", "requires at least 1"},
		{"{\"images\":[\"https://cdn.example/a\",\"https://cdn.example/b\"],\"audio\":\"https://cdn.example/c\"}", "at most 2 reference"},
		{"{\"first_frame\":\"https://cdn.example/a\",\"images\":[\"https://cdn.example/a\",\"https://cdn.example/b\"]}", "at most 2 image"},
		{"{\"images\":[],\"images\":[\"https://cdn.example/a\"]}", "duplicate"},
		{"{\"image\":\"https://cdn.example/a\",\"prompt\":\"云🌄雨风\"}", "3 characters"},
		{"{\"image\":\"https://cdn.example/a\",\"content\":[{\"type\":\"video_url\",\"video_url\":{\"url\":\"https://cdn.example/b\"}}]}", "does not accept video"},
		{"{\"image\":\"https://cdn.example/a.MP4?file=x.jpg\"}", "format"},
	} {
		require.ErrorContains(t, ValidateVideoInput(limits, []byte(tc.payload), ""), tc.reason)
	}
	none, err := normalizeChannelLimits(map[string]any{"allow_upload": true, "file_types": []any{}})
	require.NoError(t, err)
	require.ErrorContains(t, ValidateVideoInput(none, valid, ""), "does not accept")
	require.NoError(t, ValidateVideoInput(none, []byte("{}"), ""))
	for _, cfg := range []map[string]any{
		{"min_files": map[string]int{"image": 2}, "max_files": map[string]int{"image": 1}, "allow_upload": true},
		{"min_files": map[string]int{"video": 1}, "file_types": []string{"audio"}, "allow_upload": true},
		{"min_files": map[string]int{"audio": 2, "image": 1}, "max_total_files": 2, "allow_upload": true},
		{"max_files": map[string]int{"image": 51}}, {"max_total_files": 71}, {"max_total_file_size_mb": 33}, {"max_prompt_chars": 18001},
		{"mime_types": map[string][]string{"video": {"image/png"}}}, {"mime_types": map[string][]string{"video": {}}},
	} {
		_, err = normalizeChannelLimits(cfg)
		require.Error(t, err)
	}
	_, err = normalizeCustomModelMediaLimits(map[string]any{"allow_upload": true, "max_file_size_mb": map[string]int{"video": 256}})
	require.NoError(t, err, "legacy configuration must remain editable")
}

func TestVideoReferenceFormatsAndDecodedSize(t *testing.T) {
	limits := map[string]any{"allow_upload": true, "max_total_file_size_mb": 1}
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, (1<<19)-8)...)
	for _, tc := range []struct {
		mime, data string
		valid      bool
	}{
		{"image/png", string(png), true}, {"image/jpeg", string(png), false},
		{"image/jpeg", "\xff\xd8\xff\xe0", true}, {"image/png", "not an image", false},
		{"video/mp4", string(png), false}, {"image/svg+xml", "<svg/>", false},
	} {
		body, _ := json.Marshal(map[string]string{"image": "data:" + tc.mime + ";base64," + base64.StdEncoding.EncodeToString([]byte(tc.data))})
		err := ValidateVideoInput(limits, body, "application/json")
		if tc.valid {
			require.NoError(t, err)
		} else {
			require.Error(t, err)
		}
	}
	ref := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	body, _ := json.Marshal(map[string]any{"images": []string{ref, ref}})
	require.NoError(t, ValidateVideoInput(limits, body, ""))
	body, _ = json.Marshal(map[string]any{"images": []string{ref, ref, "data:image/png;base64,iVBORw0KGgo="}})
	require.ErrorContains(t, ValidateVideoInput(limits, body, ""), "in total")
	for _, bad := range []string{"", "!!!!", "AQ==AQ==", "iVBORw0KGgo=!!!!", "iVBORw0KGgo"} {
		body, _ = json.Marshal(map[string]string{"image": "data:image/png;base64," + bad})
		require.Error(t, ValidateVideoInput(limits, body, ""), bad)
	}
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	for range 2 {
		w, err := m.CreateFormFile("image[]", "sample.png")
		require.NoError(t, err)
		_, err = w.Write(png)
		require.NoError(t, err)
	}
	require.NoError(t, m.Close())
	require.NoError(t, ValidateVideoInput(limits, buf.Bytes(), m.FormDataContentType()))
	limits["max_files"] = map[string]int{"image": 1}
	require.ErrorContains(t, ValidateVideoInput(limits, buf.Bytes(), m.FormDataContentType()), "at most 1 image")
}
