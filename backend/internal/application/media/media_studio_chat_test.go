package media

import (
	"context"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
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

type mediaStudioGroupRepoStub struct {
	ports.GroupRepository
	groups []domain.Group
	byID   map[int64]*domain.Group
}

func (g *mediaStudioGroupRepoStub) GetByID(_ context.Context, id int64) (*domain.Group, error) {
	if g.byID != nil {
		return g.byID[id], nil
	}
	for i := range g.groups {
		if g.groups[i].ID == id {
			groupCopy := g.groups[i]
			return &groupCopy, nil
		}
	}
	return nil, domain.ErrGroupNotFound
}

func (g *mediaStudioGroupRepoStub) ListActive(_ context.Context) ([]domain.Group, error) {
	out := make([]domain.Group, 0, len(g.groups))
	for _, grp := range g.groups {
		if grp.IsActive() {
			out = append(out, grp)
		}
	}
	return out, nil
}

type mediaStudioUserRepoStub struct {
	ports.UserRepository
	users map[int64]*domain.User
}

func (u *mediaStudioUserRepoStub) GetByID(_ context.Context, id int64) (*domain.User, error) {
	if user, ok := u.users[id]; ok {
		return user, nil
	}
	return &domain.User{ID: id, Status: domain.StatusActive}, nil
}

type mediaStudioSubRepoStub struct {
	ports.UserSubscriptionRepository
	subsByUser map[int64][]domain.UserSubscription
}

func (s *mediaStudioSubRepoStub) ListActiveByUserID(_ context.Context, userID int64) ([]domain.UserSubscription, error) {
	return s.subsByUser[userID], nil
}

type mediaStudioCatalogStub struct {
	modelsByKey      map[string][]string
	schedulableByID  map[int64]map[string]struct{}
	compositeByGroup map[int64][]string
}

func (c *mediaStudioCatalogStub) GetAvailableModels(_ context.Context, groupID *int64, platform string) []string {
	if c == nil || groupID == nil {
		return nil
	}
	key := fmtCatalogKey(*groupID, platform)
	if models, ok := c.modelsByKey[key]; ok {
		return models
	}
	return nil
}

func (c *mediaStudioCatalogStub) GetSchedulablePlatforms(_ context.Context, groupID *int64) map[string]struct{} {
	if c == nil || groupID == nil {
		return map[string]struct{}{}
	}
	if p, ok := c.schedulableByID[*groupID]; ok {
		return p
	}
	return map[string]struct{}{}
}

func (c *mediaStudioCatalogStub) GetCompositeRouteModels(_ context.Context, groupID *int64, _ string, _ bool) ([]string, error) {
	if c == nil || groupID == nil {
		return nil, nil
	}
	return c.compositeByGroup[*groupID], nil
}

func fmtCatalogKey(groupID int64, platform string) string {
	return platform + ":" + string(rune(groupID+'0'))
}

type mediaStudioCustomCapStub struct {
	capabilities map[string]map[string]bool
	videoAPIType map[string]string
	attributes   map[string]map[string]any
	limits       map[string]map[string]any
}

func (c *mediaStudioCustomCapStub) HasCapability(_ context.Context, modelName, capability string) (bool, error) {
	if c.capabilities != nil {
		if m, ok := c.capabilities[modelName]; ok {
			return m[capability], nil
		}
	}
	return false, nil
}

func (c *mediaStudioCustomCapStub) ResolveVideoAPIType(_ context.Context, modelName string) (string, bool, error) {
	if c.videoAPIType != nil {
		if v, ok := c.videoAPIType[modelName]; ok && v != "" {
			return v, true, nil
		}
	}
	return "", false, nil
}

func (c *mediaStudioCustomCapStub) ResolveRequestAdapter(context.Context, string) (map[string]any, bool, error) {
	return nil, false, nil
}

func (c *mediaStudioCustomCapStub) ResolveModelAttributes(_ context.Context, modelName string) (map[string]any, bool, error) {
	if c.attributes != nil {
		if attrs, ok := c.attributes[modelName]; ok {
			return attrs, true, nil
		}
	}
	return nil, false, nil
}

func (c *mediaStudioCustomCapStub) ResolveMediaLimits(_ context.Context, modelName string) (map[string]any, bool, error) {
	if c.limits != nil {
		if lim, ok := c.limits[modelName]; ok {
			return lim, true, nil
		}
	}
	return nil, false, nil
}

func (c *mediaStudioCustomCapStub) ValidateVideoRequest(context.Context, string, []byte) error {
	return nil
}

func TestMediaStudioAutoExposesUserAvailableGroupsAndClassifiesModalities(t *testing.T) {
	settings := &mediaStudioSettingRepoStub{values: map[string]string{}}
	groups := &mediaStudioGroupRepoStub{
		groups: []domain.Group{
			{ID: 1, Name: "OpenAI Public", Platform: domain.PlatformOpenAI, Status: domain.StatusActive},
			{ID: 2, Name: "Grok Public", Platform: domain.PlatformGrok, Status: domain.StatusActive},
			{ID: 3, Name: "Multimodal Public", Platform: domain.PlatformMultimodal, Status: domain.StatusActive},
			{ID: 4, Name: "Anthropic Public", Platform: domain.PlatformAnthropic, Status: domain.StatusActive},
			{ID: 5, Name: "Gemini Public", Platform: domain.PlatformGemini, Status: domain.StatusActive},
			{ID: 6, Name: "Composite Public", Platform: domain.PlatformComposite, Status: domain.StatusActive},
			{ID: 7, Name: "Exclusive VIP", Platform: domain.PlatformOpenAI, Status: domain.StatusActive, IsExclusive: true},
			{ID: 8, Name: "Subscribed Group", Platform: domain.PlatformOpenAI, Status: domain.StatusActive, SubscriptionType: domain.SubscriptionTypeSubscription},
			{ID: 9, Name: "Inactive Group", Platform: domain.PlatformOpenAI, Status: domain.StatusDisabled},
		},
	}
	users := &mediaStudioUserRepoStub{
		users: map[int64]*domain.User{
			10: {ID: 10, Status: domain.StatusActive},
			11: {ID: 11, Status: domain.StatusActive, AllowedGroups: []int64{7}},
		},
	}
	subs := &mediaStudioSubRepoStub{
		subsByUser: map[int64][]domain.UserSubscription{
			11: {{UserID: 11, GroupID: 8, Status: domain.SubscriptionStatusActive}},
		},
	}
	catalog := &mediaStudioCatalogStub{
		modelsByKey: map[string][]string{
			fmtCatalogKey(3, domain.PlatformMultimodal): {"seedream", "seedance2.0"},
			fmtCatalogKey(6, domain.PlatformOpenAI):     {"gpt-5.4", "gpt-image-2"},
			fmtCatalogKey(6, domain.PlatformMultimodal): {"seedance2.0"},
		},
		schedulableByID: map[int64]map[string]struct{}{
			6: {domain.PlatformOpenAI: {}, domain.PlatformMultimodal: {}},
		},
		compositeByGroup: map[int64][]string{
			6: {"custom-route-chat"},
		},
	}
	apiKeySvc := identity.NewAPIKeyService(nil, users, groups, subs, nil, nil, nil)
	svc := NewMediaStudioService(settings, groups, apiKeySvc, nil, nil, catalog)

	// User 10 sees only public active groups (1..6), never 7 (exclusive), 8 (unsubscribed), or 9 (inactive).
	cfg10, err := svc.GetAvailableGroups(context.Background(), 10)
	require.NoError(t, err)
	require.True(t, cfg10.StorageAvailable)

	byGroupType := make(map[string][]string)
	for _, opt := range cfg10.Groups {
		key := fmtCatalogKey(opt.GroupID, opt.MediaType)
		byGroupType[key] = opt.Models
	}

	// OpenAI -> image + chat
	require.NotEmpty(t, byGroupType[fmtCatalogKey(1, "image")])
	require.Contains(t, byGroupType[fmtCatalogKey(1, "image")], "gpt-image-2")
	require.NotEmpty(t, byGroupType[fmtCatalogKey(1, "chat")])
	require.Contains(t, byGroupType[fmtCatalogKey(1, "chat")], "gpt-5.4")
	require.Empty(t, byGroupType[fmtCatalogKey(1, "video")])

	// Grok -> image + video + chat
	require.Contains(t, byGroupType[fmtCatalogKey(2, "image")], "grok-imagine-image")
	require.Contains(t, byGroupType[fmtCatalogKey(2, "video")], "grok-imagine-video")
	require.Contains(t, byGroupType[fmtCatalogKey(2, "chat")], "grok-4.5")

	// Multimodal -> image + video, NO chat
	require.Contains(t, byGroupType[fmtCatalogKey(3, "image")], "seedream")
	require.Contains(t, byGroupType[fmtCatalogKey(3, "video")], "seedance2.0")
	require.Empty(t, byGroupType[fmtCatalogKey(3, "chat")])

	// Anthropic & Gemini -> chat only
	require.NotEmpty(t, byGroupType[fmtCatalogKey(4, "chat")])
	require.Empty(t, byGroupType[fmtCatalogKey(4, "image")])
	require.NotEmpty(t, byGroupType[fmtCatalogKey(5, "chat")])
	require.Empty(t, byGroupType[fmtCatalogKey(5, "image")])

	// Composite -> image + video + chat
	require.Equal(t, []string{"gpt-image-2"}, byGroupType[fmtCatalogKey(6, "image")])
	require.Equal(t, []string{"seedance2.0"}, byGroupType[fmtCatalogKey(6, "video")])
	require.Equal(t, []string{"gpt-5.4", "custom-route-chat"}, byGroupType[fmtCatalogKey(6, "chat")])

	// Exclusive/subscribed/inactive hidden from user 10
	require.Empty(t, byGroupType[fmtCatalogKey(7, "image")])
	require.Empty(t, byGroupType[fmtCatalogKey(8, "image")])
	require.Empty(t, byGroupType[fmtCatalogKey(9, "image")])

	// ListModels succeeds for built-in image/video even without customModelCapabilities
	multimodalVideos, err := svc.ListModels(context.Background(), 10, 3, "video")
	require.NoError(t, err)
	require.NotEmpty(t, multimodalVideos)

	// Rejects unsupported modality (chat on multimodal) and unauthorized group (exclusive group 7)
	_, err = svc.ListModels(context.Background(), 10, 3, "chat")
	require.ErrorIs(t, err, ErrMediaStudioGroupUnavailable)
	_, err = svc.ListModels(context.Background(), 10, 7, "image")
	require.ErrorIs(t, err, ErrMediaStudioGroupUnavailable)
	_, err = svc.EnsureAPIKey(context.Background(), 10, "image", 7)
	require.ErrorIs(t, err, ErrMediaStudioGroupUnavailable)

	// User 11 sees exclusive group 7 and subscribed group 8
	cfg11, err := svc.GetAvailableGroups(context.Background(), 11)
	require.NoError(t, err)
	seen11 := map[int64]bool{}
	for _, opt := range cfg11.Groups {
		seen11[opt.GroupID] = true
	}
	require.True(t, seen11[7])
	require.True(t, seen11[8])
	require.False(t, seen11[9])
}

func TestMediaStudioRespectsAllowlistModelsListAndCustomCapabilities(t *testing.T) {
	settings := &mediaStudioSettingRepoStub{values: map[string]string{}}
	groups := &mediaStudioGroupRepoStub{
		groups: []domain.Group{
			{
				ID:       1,
				Name:     "Allowlisted OpenAI",
				Platform: domain.PlatformOpenAI,
				Status:   domain.StatusActive,
				ModelAllowlist: domain.GroupRuntimeModelAllowlist{
					Enabled: true,
					Models:  []string{"gpt-image-*", "my-custom-video", "my-custom-audio"},
				},
			},
			{
				ID:       2,
				Name:     "Custom List Group",
				Platform: domain.PlatformOpenAI,
				Status:   domain.StatusActive,
				ModelsListConfig: domain.GroupModelsListConfig{
					Enabled: true,
					Models:  []string{"gpt-image-2", "gpt-5.4"},
				},
			},
		},
	}
	users := &mediaStudioUserRepoStub{users: map[int64]*domain.User{1: {ID: 1, Status: domain.StatusActive}}}
	subs := &mediaStudioSubRepoStub{subsByUser: map[int64][]domain.UserSubscription{}}
	customCaps := &mediaStudioCustomCapStub{
		capabilities: map[string]map[string]bool{
			"my-custom-video": {"video": true},
			"my-custom-audio": {"audio": true},
		},
		videoAPIType: map[string]string{
			"my-custom-video": "agnes",
		},
		attributes: map[string]map[string]any{
			"my-custom-video": {
				"video": map[string]any{
					"mode":   "overlay",
					"fields": []any{map[string]any{"key": "camera", "type": "string", "label": "Camera"}},
				},
			},
		},
		limits: map[string]map[string]any{
			"my-custom-video": {"allow_upload": false},
		},
	}
	apiKeySvc := identity.NewAPIKeyService(nil, users, groups, subs, nil, nil, nil)
	svc := NewMediaStudioService(settings, groups, apiKeySvc, customCaps, nil, nil)

	cfg, err := svc.GetAvailableGroups(context.Background(), 1)
	require.NoError(t, err)

	byGroupType := make(map[string][]string)
	for _, opt := range cfg.Groups {
		byGroupType[fmtCatalogKey(opt.GroupID, opt.MediaType)] = opt.Models
	}

	// Group 1 allowlist: wildcard matched gpt-image-* models, no chat models, custom video & audio exposed
	require.Contains(t, byGroupType[fmtCatalogKey(1, "image")], "gpt-image-2")
	require.Empty(t, byGroupType[fmtCatalogKey(1, "chat")])
	require.Equal(t, []string{"my-custom-video"}, byGroupType[fmtCatalogKey(1, "video")])
	require.Equal(t, []string{"my-custom-audio"}, byGroupType[fmtCatalogKey(1, "audio")])

	// Group 2 custom models list: image + chat split automatically
	require.Equal(t, []string{"gpt-image-2"}, byGroupType[fmtCatalogKey(2, "image")])
	require.Equal(t, []string{"gpt-5.4"}, byGroupType[fmtCatalogKey(2, "chat")])

	// ListModels attaches attributes and limits
	videoModels, err := svc.ListModels(context.Background(), 1, 1, "video")
	require.NoError(t, err)
	require.Len(t, videoModels, 1)
	require.Equal(t, "my-custom-video", videoModels[0].ID)
	require.NotEmpty(t, videoModels[0].Attributes)
	require.Equal(t, map[string]any{"allow_upload": false}, videoModels[0].Limits)
}

func TestIsMediaStudioAPIKeyName(t *testing.T) {
	require.True(t, domain.IsMediaStudioAPIKeyName("Media Studio"))
	require.True(t, domain.IsMediaStudioAPIKeyName("  media studio  "))
	require.False(t, domain.IsMediaStudioAPIKeyName("My Key"))
}

func TestMediaStudioEnrichGroupOptionPricing(t *testing.T) {
	svc := NewMediaStudioService(nil, nil, nil, nil, nil, nil)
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

func TestMediaStudioImageGroupClassifiesUnknownModelsAndKeepsKnownCapabilities(t *testing.T) {
	svc := &MediaStudioService{customModelCapabilities: &mediaStudioCustomCapStub{capabilities: map[string]map[string]bool{"custom-audio": {"audio": true}}}}
	for _, platform := range []string{domain.PlatformMultimodal, domain.PlatformOpenAI} {
		group := domain.Group{Platform: platform, ModelsListConfig: domain.GroupModelsListConfig{ImageGenerationGroup: true}}
		models := []string{"unknown-image", "seedream5", "custom-audio", "gpt-5.6-sol"}
		classified, err := svc.classifyGroupModels(t.Context(), group, models, nil, gatewaycore.VideoSources{})
		require.NoError(t, err)
		require.ElementsMatch(t, []string{"unknown-image", "seedream5"}, classified["image"])
		require.Equal(t, []string{"custom-audio"}, classified["audio"])
		require.NotContains(t, classified["image"], "gpt-5.6-sol")
		group.ModelsListConfig.ImageGenerationGroup = false
		classified, err = svc.classifyGroupModels(t.Context(), group, models, nil, gatewaycore.VideoSources{})
		require.NoError(t, err)
		require.NotContains(t, classified["image"], "unknown-image")
		require.Equal(t, platform, group.Platform)
	}
}
