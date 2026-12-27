//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	gocache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSeedanceModelDiscovery(t *testing.T) {
	svc := &GatewayService{}
	volc := domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"media_protocol": "ark", "base_url": "https://ark.cn-beijing.volces.com/api/v3"}}
	bytePlus := domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"media_protocol": "ark", "base_url": "https://ark.ap-southeast.bytepluses.com"}}
	relay := domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey}
	models := func(accounts ...domain.Account) []string {
		return svc.deriveAvailableModels(accounts, domain.PlatformMultimodal)
	}
	require.ElementsMatch(t, volc.SeedanceModelDefaults(), models(volc))
	require.NotContains(t, models(volc), "dreamina-seedance-2-0-260128")
	require.Len(t, models(volc, bytePlus, volc), 12)
	require.ElementsMatch(t, bytePlus.SeedanceModelDefaults(), models(relay, bytePlus))
	volc.Credentials["model_mapping"] = map[string]any{"public-seedance": "ep-example"}
	require.Equal(t, []string{"public-seedance"}, models(volc))
	require.True(t, volc.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityArkVideoGeneration))
	require.False(t, relay.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityArkVideoGeneration))
	require.True(t, relay.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityMultimodalMediaGeneration))
	require.False(t, volc.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityChatCompletions))
}

func TestSeedanceCatalogSharesDiscoveryWithoutLeakingMappings(t *testing.T) {
	const target = "doubao-seedance-2-5-260628"
	ark := domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"media_protocol": "ark", "model_mapping": map[string]any{"custom": target, "unpriced": "ep-private"}}}
	id := int64(7)
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]domain.Account{id: {ark}}}
	svc := &GatewayService{accountRepo: repo, modelsListCache: gocache.New(time.Minute, time.Minute), modelsListCacheTTL: time.Minute}
	require.Equal(t, []string{"custom", "unpriced"}, svc.GetAvailableModels(t.Context(), &id, domain.PlatformMultimodal))
	ids, native := svc.AvailableMediaModels(t.Context(), id)
	require.Equal(t, map[string]string{"custom": target}, native)
	native["custom"] = "wrong"
	ids[0] = "wrong"
	ids, native = svc.AvailableMediaModels(t.Context(), id)
	require.Equal(t, "custom", ids[0])
	require.Equal(t, target, native["custom"])
	require.Equal(t, int64(1), repo.listByGroupCalls.Load())
	relay := domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"cust*": "other"}}}
	repo.byGroup[id] = []domain.Account{ark, relay}
	svc.InvalidateAvailableModelsCache(&id, domain.PlatformMultimodal)
	_, native = svc.AvailableMediaModels(t.Context(), id)
	require.Empty(t, native)
	require.Equal(t, int64(2), repo.listByGroupCalls.Load())
}

func TestSeedanceTaskReceiptAndWire(t *testing.T) {
	type request struct{ method, path, auth, body string }
	requests := make(chan request, 8)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- request{r.Method, r.URL.Path, r.Header.Get("Authorization"), string(body)}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"cgt-seedance"}`)
	}))
	t.Cleanup(up.Close)
	for _, stream := range []bool{false, true} {
		repo := newReproVideoBillingRepo()
		svc := &OpenAIGatewayService{cfg: &config.Config{}, cache: &reproGatewayCache{}, usageBillingRepo: repo, httpUpstream: mediaProtocolHTTP{client: up.Client()}}
		account := &domain.Account{ID: 99, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
			"api_key": "fixture-key", "media_protocol": "ark", "base_url": up.URL + "/api/v3",
			"model_mapping": map[string]any{"seedance-public": "dreamina-seedance-2-0-260128"},
		}}
		input := `{"model":"seedance-public","duration":-1,"resolution":"720p","prompt":"sea","generate_audio":false,"videos":["https://media.example/ref.mp4"],"images":["data:image/png;base64,YQ=="]`
		if stream {
			input += `,"stream":true`
		}
		body := []byte(input + "}")
		info := grokupstream.ParseGrokMediaRequest("application/json", body)
		seconds := MultimodalVideoBillingDurationSeconds(info, body)
		require.Equal(t, 15, seconds)
		hold := reproExpiredHold(repo, "task-hold", 1)
		hold.DurationSeconds = seconds
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos/generations", strings.NewReader(string(body)))
		c.Set("api_key", &domain.APIKey{ID: 7, UserID: 42, GroupID: &hold.GroupID})
		result, err := svc.ForwardMultimodalMedia(context.Background(), c, account, mediaprotocol.VideoGenerate, "", body, "application/json", hold)
		require.NoError(t, err)
		require.Equal(t, "seedance-public", result.BillingModel)
		require.Equal(t, "dreamina-seedance-2-0-260128", result.UpstreamModel)
		require.Equal(t, 15, result.VideoDurationSeconds)
		require.Equal(t, result.ResponseID, hold.UpstreamRequestID)
		require.Contains(t, rec.Body.String(), result.ResponseID)
		require.Equal(t, stream, strings.Contains(rec.Body.String(), "data: [DONE]"))
		require.Equal(t, stream, strings.Contains(rec.Header().Get("Content-Type"), "text/event-stream"))
		require.Len(t, requests, 1)
		wire := <-requests
		require.Equal(t, http.MethodPost, wire.method)
		require.Equal(t, "/api/v3/contents/generations/tasks", wire.path)
		require.Equal(t, "Bearer fixture-key", wire.auth)
		require.JSONEq(t, `{"model":"dreamina-seedance-2-0-260128","duration":-1,"resolution":"720p","generate_audio":false,"content":[{"type":"text","text":"sea"},{"type":"image_url","role":"reference_image","image_url":{"url":"data:image/png;base64,YQ=="}},{"type":"video_url","role":"reference_video","video_url":{"url":"https://media.example/ref.mp4"}}]}`, wire.body)
	}
}

func TestSeedancePricingAndNativeStatus(t *testing.T) {
	_, err := NormalizeArkNativeVideoTaskRequest([]byte(`{"model":"first","model":"second","content":[{"type":"text","text":"waves"}]}`))
	require.Error(t, err)
	driver, err := mediaprotocol.Select("ark")
	require.NoError(t, err)
	body := []byte(`{"model":"doubao-seedance-2-6-261215","prompt":"clouds"}`)
	info := grokupstream.ParseGrokMediaRequest("application/json", body)
	account := &domain.Account{ID: 99, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"media_protocol": "ark"}}
	req, err := NewVideoBalanceHoldRequest(nil, account, info, body)
	require.NoError(t, err)
	require.Equal(t, "720p", req.Resolution)
	require.Empty(t, info.ResolutionRaw)
	info.Resolution = req.Resolution
	encoded, err := encodeNativeMediaRequest(driver, mediaprotocol.VideoGenerate, info.Model, body, body, "application/json", info, req)
	require.NoError(t, err)
	require.Equal(t, "720p", gjson.GetBytes(encoded, "resolution").String())
	auto := []byte(`{"model":"alias","prompt":"clouds","duration":-1}`)
	_, err = encodeNativeMediaRequest(driver, mediaprotocol.VideoGenerate, "ep-unknown", auto, auto, "application/json", info, VideoBalanceHoldRequest{})
	require.ErrorIs(t, err, mediaprotocol.ErrUnsupported)
	_, err = encodeNativeMediaRequest(driver, mediaprotocol.VideoGenerate, info.Model, auto, body, "application/json", info, req)
	require.ErrorIs(t, err, mediaprotocol.ErrUnsupported, "a template must not extend a fixed-duration hold")
	out, err := renderArkNativeTaskResponse(mediaprotocol.VideoStatus, "public", []byte(`{"id":"task","status":"running","content":{"video_url":"https://example.org/private","last_frame_url":"https://example.org/private2"}}`))
	require.NoError(t, err)
	require.JSONEq(t, `{"id":"public","status":"running"}`, string(out))
}

func TestSeedanceHoldsLockPriceAndDuration(t *testing.T) {
	enabled := true
	engine := appbilling.NewBillingService(&config.Config{}, nil)
	engine.SetCNYPricingSource(func() bool { return enabled })
	svc := &OpenAIGatewayService{billingService: engine, resolver: appbilling.NewModelPricingResolver(nil, engine), usageBillingRepo: newReproVideoBillingRepo()}
	group := &domain.Group{ID: 3, Platform: domain.PlatformMultimodal, RateMultiplier: 1, VideoRateIndependent: true, VideoRateMultiplier: 1.5}
	key := &domain.APIKey{ID: 7, UserID: 42, GroupID: &group.ID, Group: group}
	account := &domain.Account{ID: 99, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"media_protocol": "ark", "model_mapping": map[string]any{"seedance-public": "dreamina-seedance-2-6-261215"},
	}}
	for _, tc := range []struct {
		body, currency string
		seconds        int
		unit           float64
		video          bool
	}{
		{`{"model":"seedance-public","prompt":"x","duration":5}`, "CNY", 5, 70, false},
		{`{"model":"seedance-public","prompt":"x","duration":-1,"resolution":"4K","videos":["https://ref.example/video.mp4"]}`, "CNY", 30, 19, true},
		{`{"model":"seedance-public","content":[{"type":"video_url","role":"reference_video","video_url":{"url":"https://ref.example/movie.mp4"}}],"duration":20,"resolution":"1080p"}`, "USD", 20, 7.7, true},
		{`{"model":"seedance-public","prompt":"x","duration":30,"resolution":"720p"}`, "USD", 30, 11.7, false},
	} {
		enabled = tc.currency == "CNY"
		body := []byte(tc.body)
		req, err := NewVideoBalanceHoldRequest(key, account, grokupstream.ParseGrokMediaRequest("application/json", body), body)
		require.NoError(t, err)
		require.Equal(t, tc.seconds, req.DurationSeconds)
		require.Equal(t, tc.video, req.VideoHasInput)
		hold, err := svc.ReserveMultimodalVideoBalance(t.Context(), req)
		require.NoError(t, err)
		require.Equal(t, tc.currency, hold.Currency)
		require.Equal(t, tc.seconds, hold.DurationSeconds)
		require.Positive(t, hold.ReservedOutputTokens)
		require.InDelta(t, tc.unit*1e-6*float64(hold.ReservedOutputTokens)*1.5, hold.HoldAmount, 1e-8)
		enabled = !enabled
		capture, err := svc.MultimodalVideoCapture(t.Context(), reproGinContext(), account, hold, tc.seconds, 12345)
		require.NoError(t, err)
		require.InDelta(t, tc.unit*1e-6*12345*1.5, capture.UsageLog.ActualCost, 1e-8)
		require.Equal(t, tc.seconds, *capture.UsageLog.VideoDurationSeconds)
		require.Equal(t, 12345, capture.UsageLog.OutputTokens)
		require.Equal(t, 1.0, MultimodalVideoTokenSettlementRatio(hold, 0))
		require.Equal(t, 1.0, MultimodalVideoTokenSettlementRatio(hold, hold.ReservedOutputTokens+1))
	}
}

func TestSeedanceAdminPricePrecedence(t *testing.T) {
	engine := appbilling.NewBillingService(&config.Config{}, nil)
	engine.SetCNYPricingSource(func() bool { return true })
	svc := &OpenAIGatewayService{billingService: engine, resolver: appbilling.NewModelPricingResolver(nil, engine)}
	const model = "doubao-seedance-2-5-260628"
	group := &domain.Group{ID: 3, Platform: domain.PlatformMultimodal, RateMultiplier: 1}
	key := &domain.APIKey{ID: 7, UserID: 42, GroupID: &group.ID, Group: group}
	rate := 2e-6
	perSecond := .3
	result := &domain.OpenAIForwardResult{VideoCount: 1, SeedanceModel: model, VideoResolution: "4k", VideoDurationSeconds: 25, VideoCompletionTokens: 12345}
	for _, tc := range []struct {
		mode domain.BillingMode
		want float64
	}{
		{domain.BillingModePerRequest, .3}, {domain.BillingModeVideo, 7.5}, {domain.BillingModeToken, .02469},
	} {
		pricing := domain.ChannelModelPricing{Models: []string{model}, BillingMode: tc.mode, OutputPrice: &rate}
		if tc.mode != domain.BillingModeToken {
			pricing.Intervals = []domain.PricingInterval{{TierLabel: "4K", PerRequestPrice: &perSecond}}
		}
		group.ModelPricing = []domain.ChannelModelPricing{pricing}
		group.CompileModelPricingIndex()
		cost, err := svc.CalculateOpenAIVideoCost(t.Context(), model, key, result, 1)
		require.NoError(t, err)
		require.InDelta(t, tc.want, cost.TotalCost, 1e-8)
		require.NotEqual(t, "CNY", cost.Currency)
	}
	group.ModelPricing = []domain.ChannelModelPricing{{Models: []string{model}, BillingMode: domain.BillingModeVideo, Intervals: []domain.PricingInterval{{TierLabel: "720p", PerRequestPrice: &perSecond}}}}
	group.CompileModelPricingIndex()
	_, err := svc.CalculateOpenAIVideoCost(t.Context(), model, key, result, 1)
	require.Error(t, err, "incomplete admin pricing must not silently fall back")
}

func TestMultimodalCatalogUsesSnapshotsAndMappedOutputCapabilities(t *testing.T) {
	account := domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
		Extra: map[string]any{modelcatalog.ExtraKey: &modelcatalog.Snapshot{Version: 1, Source: domain.PlatformMultimodal,
			Models: map[string]modelcatalog.Descriptor{
				"opaque image": {"output_modalities": json.RawMessage(`["image"]`)},
				"opaque-video": {"output_modalities": json.RawMessage(`["video"]`)},
			}}}}
	svc := &GatewayService{}
	require.Equal(t, []string{"opaque image", "opaque-video"}, svc.deriveAvailableModels([]domain.Account{account}, domain.PlatformMultimodal))
	account.Credentials = map[string]any{"model_mapping": map[string]any{"standard-image": "opaque image"}}
	require.Equal(t, []string{"standard-image"}, MultimodalAccountModelIDs(&account))
	sources := multimodalVideoSources([]domain.Account{account})
	modes, declared := sources.OutputModalities("standard-image")
	require.True(t, declared)
	require.Equal(t, []string{"image"}, modes)
	modes[0] = "wrong"
	modes, _ = sources.OutputModalities("standard-image")
	require.Equal(t, []string{"image"}, modes)
	require.Empty(t, svc.deriveAvailableModels([]domain.Account{{Platform: domain.PlatformMultimodal}}, domain.PlatformMultimodal))
}

func TestThirdPartyVideoCatalogKeepsProtocolLimitsWithoutSnapshot(t *testing.T) {
	account := domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"media_protocol": "third_party_video", "model_mapping": map[string]any{
			"Seedream-5.0-pro2k": "provider-image", "nano-banana-3": "provider-task", "opaque": "opaque",
		}}}
	sources := multimodalVideoSources([]domain.Account{account})
	for _, name := range []string{"Seedream-5.0-pro2k", "nano-banana-3", "opaque"} {
		modes, declared := sources.OutputModalities(name)
		require.True(t, declared)
		require.Equal(t, []string{"video"}, modes)
	}
	account.Extra = map[string]any{modelcatalog.ExtraKey: &modelcatalog.Snapshot{Version: 1, Source: domain.PlatformMultimodal,
		Models: map[string]modelcatalog.Descriptor{"provider-image": {"output_modalities": json.RawMessage(`["image"]`)}}}}
	sources = multimodalVideoSources([]domain.Account{account})
	modes, declared := sources.OutputModalities("Seedream-5.0-pro2k")
	require.True(t, declared)
	require.Empty(t, modes)
}

func TestThirdPartyVideoSharedInputRules(t *testing.T) {
	a, b := fixtureVideoProvider(), fixtureVideoProvider()
	a.Credentials["model_mapping"] = map[string]any{"movie": "vendor/movie-2img-15s-720p"}
	b.Credentials["model_mapping"] = map[string]any{"movie": "other"}
	b.Extra = map[string]any{modelcatalog.ExtraKey: &modelcatalog.Snapshot{
		Version: 1, Source: domain.PlatformMultimodal, Models: map[string]modelcatalog.Descriptor{
			"other": {"input_modalities": json.RawMessage(`["text","image/png"]`)},
		},
	}}
	for _, accounts := range [][]domain.Account{{*a, *b}, {*b, *a}} {
		rules, ok := multimodalVideoSources(accounts).StudioRules("movie")
		require.True(t, ok)
		require.Equal(t, 2, rules.MinImages)
		require.Equal(t, 15, rules.MaxSeconds)
		require.Equal(t, "720p", rules.Resolution)
		require.Zero(t, rules.MaxVideos)
		require.Zero(t, rules.MaxAudios)
	}
	_, err := ThirdPartyVideoAccountRules(b, "movie").PricedInput([]byte("{\"model\":\"movie\",\"videos\":[\"https://cdn.example/v.mp4\"]}"))
	require.ErrorContains(t, err, "does not accept reference videos")
}

func TestChannelVideoRulesMatchCompositePublicModel(t *testing.T) {
	group := &domain.Group{ID: 42, Platform: domain.PlatformComposite}
	key := &domain.APIKey{GroupID: &group.ID, Group: group}
	fixture := testutil.NewChannelFixture()
	fixture.GroupPlatform[group.ID] = group.Platform
	fixture.ChannelByGroupID[group.ID] = &domain.Channel{ID: 8, Status: domain.StatusActive, FeaturesConfig: map[string]any{
		catalog.VideoRulesKey: map[string]any{
			domain.PlatformMultimodal: map[string]any{
				"Movie 2":  map[string]any{"limits": map[string]any{"allow_upload": false}},
				"internal": map[string]any{"limits": map[string]any{"allow_upload": true}},
			},
			domain.PlatformGrok: map[string]any{
				"Movie 2": map[string]any{"limits": map[string]any{"allow_upload": true}},
			},
		},
	}}
	svc := &OpenAIGatewayService{channelService: newTestChannelServiceFromFixture(fixture)}
	ctx := routing.WithCompositeRouteDecision(t.Context(), routing.CompositeRouteDecision{
		Matched: true, PublicModel: "Movie 2", UpstreamModel: "internal", TargetPlatform: domain.PlatformMultimodal,
	})
	limits, err := svc.VideoInputLimits(ctx, key, "internal", domain.PlatformGrok)
	require.NoError(t, err)
	body := []byte(`{"model":"internal","images":["https://cdn.example/1.png"]}`)
	require.ErrorContains(t, catalog.ValidateVideoInput(limits, body, ""), "does not allow")
	for _, pair := range [][2]string{{"internal", domain.PlatformMultimodal}, {"Movie 2", domain.PlatformGrok}} {
		limits, err = svc.VideoInputLimits(t.Context(), key, pair[0], pair[1])
		require.NoError(t, err)
		require.Equal(t, true, limits["allow_upload"])
		require.NoError(t, catalog.ValidateVideoInput(limits, body, ""))
	}
}

func TestStudioVideoTargetsShareAccountLookup(t *testing.T) {
	repo := &videoBridgeTestAccountRepo{accounts: []domain.Account{
		{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, GroupIDs: []int64{42}, Status: domain.StatusActive, Schedulable: true,
			Credentials: map[string]any{"model_mapping": map[string]any{"movie": "provider", "both": "other", "clip-*": "wildcard"}}},
		{Platform: domain.PlatformGrok, Type: domain.AccountTypeAPIKey, GroupIDs: []int64{42}, Status: domain.StatusActive, Schedulable: true,
			Credentials: map[string]any{"model_mapping": map[string]any{"clip-1": "grok", "both": "grok"}}},
	}}
	svc := &GatewayService{accountRepo: repo, compositeResolver: routing.NewCompositeRouteResolver(nil)}
	_, err := svc.StudioVideoTargets(t.Context(), 42, nil)
	require.NoError(t, err)
	require.Zero(t, repo.listCandidatesCalls)
	targets, err := svc.StudioVideoTargets(t.Context(), 42, []string{"movie", "clip-1", "clip-2", "both"})
	require.NoError(t, err)
	require.Equal(t, 1, repo.listCandidatesCalls)
	require.Equal(t, domain.PlatformMultimodal, targets["movie"])
	require.Equal(t, domain.PlatformGrok, targets["clip-1"])
	require.Equal(t, domain.PlatformMultimodal, targets["clip-2"])
	require.Empty(t, targets["both"])
}
