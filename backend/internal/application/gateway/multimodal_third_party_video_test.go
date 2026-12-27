//go:build unit

package gateway

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/gin-gonic/gin"
	gocache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type videoProviderHTTP struct {
	ports.HTTPUpstream
	serve func(*http.Request) (*http.Response, error)
}

func (u videoProviderHTTP) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	if accountID != 99 || !accounttransport.HTTPUpstreamRedirectsDisabled(req.Context()) {
		return nil, errors.New("missing original account or redirect restriction")
	}
	return u.serve(req)
}

func videoHTTPResponse(status int, contentType, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {contentType}},
		ContentLength: int64(len(body)), Body: io.NopCloser(strings.NewReader(body))}
}

func fixtureVideoProvider() *domain.Account {
	return &domain.Account{
		ID: 99, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"base_url": "https://upstream.example/prefix/v1", "api_key": "provider-secret",
			"media_protocol": mediaprotocol.ThirdPartyVideo, "model_mapping": map[string]any{"movie": "vendor/movie-15s-720p"}},
	}
}

func TestThirdPartyVideoLifecycle(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprint("stream=", stream), func(t *testing.T) {
			repo := newReproVideoBillingRepo()
			hold := reproExpiredHold(repo, "third-party", 2)
			hold.Model = "movie"
			account := fixtureVideoProvider()
			group := &domain.Group{ID: 3, Platform: domain.PlatformMultimodal}
			key := &domain.APIKey{ID: 7, UserID: 42, GroupID: &group.ID, Group: group}
			statusBody, statusCode := `{"status":"processing","progress":65}`, 200
			posts, reads, downloads := 0, 0, 0
			httpPort := videoProviderHTTP{serve: func(r *http.Request) (*http.Response, error) {
				require.NotEmpty(t, r.URL.Host)
				if r.URL.Host == "upstream.example" {
					require.Equal(t, "Bearer provider-secret", r.Header.Get("Authorization"))
					require.Empty(t, r.Header.Get("Cookie"))
					if r.Method == http.MethodPost {
						posts++
						require.Equal(t, "/prefix/v1/videos", r.URL.Path)
						raw, err := io.ReadAll(r.Body)
						require.NoError(t, err)
						json := gjson.ParseBytes(raw)
						require.Equal(t, "vendor/movie-15s-720p", json.Get("model").Str)
						require.Equal(t, "8", json.Get("seconds").Str)
						require.False(t, json.Get("mySeconds").Exists())
						require.Equal(t, "720p", json.Get("resolution").Str)
						require.False(t, json.Get("size").Exists())
						require.Equal(t, "https://inputs.example/frame.jpg", json.Get("reference_image_urls.0").Str)
						require.False(t, json.Get("stream").Exists())
						require.NotEmpty(t, json.Get("client_request_id").Str)
						require.NotContains(t, string(raw), "my-order")
						return videoHTTPResponse(200, "application/json", `{"id":"job_9","task_id":"wrong","status":"queued","url":"https://leak.example","quoted_price_usd":123}`), nil
					}
					reads++
					require.Equal(t, "/prefix/v1/videos/job_9", r.URL.Path)
					require.Empty(t, r.Header.Get("Range"))
					if statusCode == 0 {
						return nil, errors.New("temporary read error")
					}
					return videoHTTPResponse(statusCode, "application/json", statusBody), nil
				}
				downloads++
				require.Equal(t, appbilling.BalanceHoldStatusSettled, hold.Status)
				require.True(t, accounttransport.HTTPUpstreamPublicDestination(r.Context()))
				for _, name := range []string{"Authorization", "Cookie", "Referer", "X-Api-Key", "X-Media-Studio-Session"} {
					require.Empty(t, r.Header.Get(name))
				}
				require.Equal(t, "bytes=1-4", r.Header.Get("Range"))
				if r.URL.Host == "cdn.example" {
					require.Equal(t, "token=secret", r.URL.RawQuery)
					resp := videoHTTPResponse(302, "text/html", "")
					resp.Header.Set("Location", "https://media.example/result.mp4")
					return resp, nil
				}
				require.Equal(t, "media.example", r.URL.Host)
				resp := videoHTTPResponse(206, "video/mp4", "abcd")
				resp.Header.Set("Content-Range", "bytes 1-4/16")
				resp.Header.Set("Content-Disposition", "inline; filename=private.mp4")
				resp.Header.Set("Set-Cookie", "private")
				resp.Header.Set("Location", "https://leak.example/")
				return resp, nil
			}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, cache: &reproGatewayCache{}, usageBillingRepo: repo, httpUpstream: httpPort}
			call := func(op mediaprotocol.Operation, id string, body []byte, reservation *domain.BalanceHoldRecord) (*httptest.ResponseRecorder, *domain.OpenAIForwardResult, error) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Set("api_key", key)
				c.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/"+id, bytes.NewReader(body))
				c.Request.Header.Set("Authorization", "Bearer client-secret")
				c.Request.Header.Set("Cookie", "private")
				c.Request.Header.Set("X-Media-Studio-Session", "1")
				c.Request.Header.Set("Range", "bytes=1-4")
				result, err := svc.ForwardMultimodalMedia(c.Request.Context(), c, account, op, id, body, "application/json", reservation)
				require.NotContains(t, w.Body.String(), "secret")
				require.NotContains(t, w.Body.String(), ".example")
				require.Empty(t, w.Header().Get("Location"))
				return w, result, err
			}
			w, result, err := call(mediaprotocol.VideoGenerate, "", []byte(fmt.Sprintf(`{"model":"movie","prompt":"pan","duration":8,"resolution":"720p","images":["https://inputs.example/frame.jpg"],"stream":%t,"client_request_id":"my-order"}`, stream)), hold)
			require.NoError(t, err)
			require.Equal(t, 1, posts)
			require.Equal(t, "movie", result.BillingModel)
			require.Equal(t, "vendor/movie-15s-720p", result.UpstreamModel)
			require.Equal(t, stream, result.Stream)
			id := result.ResponseID
			require.Equal(t, id, hold.UpstreamRequestID)
			require.Contains(t, id, "s2m1.third_party_video.")
			require.NotContains(t, w.Body.String(), "quoted_price")
			require.Contains(t, w.Body.String(), id)
			if stream {
				require.Contains(t, w.Body.String(), "data: [DONE]")
			} else {
				require.Equal(t, "queued", gjson.Get(w.Body.String(), "status").Str)
			}
			// Reloading and changing the account's current protocol cannot
			// disclose the artifact or route the lookup through the relay.
			delete(account.Credentials, "media_protocol")
			svc.cache = nil
			for _, statusCode = range []int{0, 404, 429, 503, 200, 204} {
				w, _, err = call(mediaprotocol.VideoStatus, id, nil, nil)
				require.NoError(t, err)
				require.Equal(t, "in_progress", gjson.Get(w.Body.String(), "status").Str)
				if statusCode == 200 {
					require.Equal(t, int64(65), gjson.Get(w.Body.String(), "progress").Int())
				}
			}
			statusCode = 200
			for _, statusBody = range []string{"", "null", "{}", `{"status":"completed","video_url":null}`, `{"id":"other","status":"failed"}`} {
				w, _, err = call(mediaprotocol.VideoStatus, id, nil, nil)
				require.NoError(t, err)
				require.Equal(t, "in_progress", gjson.Get(w.Body.String(), "status").Str)
				require.Equal(t, id, gjson.Get(w.Body.String(), "task_id").Str)
			}
			w, _, err = call(mediaprotocol.VideoContent, id, nil, nil)
			require.NoError(t, err)
			require.Equal(t, 409, w.Code)
			require.Empty(t, repo.releaseCalls)
			require.Empty(t, repo.captureCalls)
			require.Zero(t, downloads)
			statusBody = `{"status":"completed","seconds":"1","video_url":"https://cdn.example/out.mp4?token=secret","url":"https://ignored.example/"}`
			repo.captureErr = errors.New("database unavailable")
			_, _, err = call(mediaprotocol.VideoContent, id, nil, nil)
			require.Error(t, err)
			require.Zero(t, downloads)
			repo.captureErr = nil
			w, _, err = call(mediaprotocol.VideoContent, id, nil, nil)
			require.NoError(t, err)
			require.Equal(t, 206, w.Code)
			require.Equal(t, "abcd", w.Body.String())
			require.Equal(t, "bytes 1-4/16", w.Header().Get("Content-Range"))
			require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
			require.Empty(t, w.Header().Get("Set-Cookie"))
			require.Empty(t, w.Header().Get("Content-Disposition"))
			require.Equal(t, 2, downloads)
			captures := len(repo.captureCalls)
			require.InDelta(t, 2, *hold.ActualAmount, 1e-9)
			for i := 0; i < 2; i++ {
				w, _, err = call(mediaprotocol.VideoStatus, id, nil, nil)
				require.NoError(t, err)
				for _, path := range []string{"video_url", "url", "result_url", "metadata.url"} {
					require.Equal(t, "/v1/videos/"+id+"/content", gjson.Get(w.Body.String(), path).Str)
				}
				require.Equal(t, "completed", gjson.Get(w.Body.String(), "status").Str)
				require.Equal(t, int64(8), gjson.Get(w.Body.String(), "seconds").Int())
			}
			require.Len(t, repo.captureCalls, captures)
			require.Equal(t, 1, posts)
			require.Greater(t, reads, 10)
		})
	}
}

func TestThirdPartyVideoSourceCatalog(t *testing.T) {
	gid := int64(9123)
	acc := fixtureVideoProvider()
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]domain.Account{gid: {*acc}}}
	svc := &GatewayService{accountRepo: repo, modelsListCache: gocache.New(time.Minute, time.Minute), modelsListCacheTTL: time.Minute}
	for i := 0; i < 2; i++ {
		ids, sources := svc.GetAvailableModelsWithVideoSources(t.Context(), &gid, domain.PlatformMultimodal)
		require.Equal(t, []string{"movie"}, ids)
		rules, ok := sources.Rules("movie")
		require.True(t, ok)
		require.Equal(t, 15, rules.MaxSeconds)
		require.Equal(t, "720p", rules.Resolution)
		_, ok = sources.Rules("vendor/movie-15s-720p")
		require.False(t, ok)
	}
	svc.InvalidateAvailableModelsCache(&gid, domain.PlatformMultimodal)
	delete(acc.Credentials, "model_mapping")
	ids := svc.GetAvailableModels(t.Context(), &gid, domain.PlatformMultimodal)
	require.NotNil(t, ids)
	require.Empty(t, ids)
	require.True(t, acc.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityThirdPartyVideo))
	require.False(t, acc.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityMultimodalImages))
	require.False(t, acc.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityChatCompletions))
}

func TestThirdPartyVideoAndSeedanceSharePricesWithoutChangingProtocol(t *testing.T) {
	const release = "doubao-seedance-2-6-261215"
	video := fixtureVideoProvider()
	video.Credentials["model_mapping"] = map[string]any{
		"movie": "vendor/movie-24s-gz-720p", "common-name": "vendor/movie-12s-gz", "ambiguous": "vendor/other-8s",
		release: release, "alias": release,
	}
	ark := domain.Account{ID: 100, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"media_protocol": "ark", "model_mapping": map[string]any{
			"native": release, "common-*": release, "ambiguous": release, release: release,
		}}}
	group := &domain.Group{ID: 3, RateMultiplier: 1, Platform: domain.PlatformMultimodal}
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]domain.Account{group.ID: {ark, *video}}}
	catalog := &GatewayService{accountRepo: repo, modelsListCache: gocache.New(time.Minute, time.Minute), modelsListCacheTTL: time.Minute}
	for range 2 {
		_, sources := catalog.GetAvailableModelsWithVideoSources(t.Context(), &group.ID, group.Platform)
		require.Equal(t, map[string]string{"native": release, release: release, "alias": release}, sources.SeedanceModels())
		_, exclusive := sources.Rules(release)
		require.False(t, exclusive)
		sharedRules, shared := sources.StudioRules(release)
		require.True(t, shared)
		require.Equal(t, release, sharedRules.SeedanceModel)
		rules, ok := sources.Rules("movie")
		require.True(t, ok)
		require.True(t, rules.Fixed)
		require.Equal(t, 24, rules.MaxSeconds)
		for _, name := range []string{"native", "common-name", "ambiguous"} {
			_, ok = sources.Rules(name)
			require.False(t, ok, name)
		}
	}
	require.Equal(t, int64(1), repo.listByGroupCalls.Load())

	price := appbilling.NewBillingService(&config.Config{}, nil)
	price.SetCNYPricingSource(func() bool { return true })
	service := &OpenAIGatewayService{billingService: price, resolver: appbilling.NewModelPricingResolver(nil, price)}
	key := &domain.APIKey{ID: 7, UserID: 42, GroupID: &group.ID, Group: group}
	body := []byte(`{"model":"doubao-seedance-2-6-261215","prompt":"clouds","duration":8,"resolution":"720p"}`)
	info := grokupstream.ParseGrokMediaRequest("application/json", body)
	req, err := NewVideoBalanceHoldRequest(key, video, info, body)
	require.NoError(t, err)
	require.Equal(t, release, req.SeedanceModel)
	require.True(t, req.ThirdPartyVideo)
	thirdPartyQuote, err := service.QuoteMultimodalVideoPricing(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, "CNY", thirdPartyQuote.Currency)
	require.Positive(t, thirdPartyQuote.ReservedOutputTokens)
	req, err = NewVideoBalanceHoldRequest(key, &ark, info, body)
	require.NoError(t, err)
	require.Equal(t, release, req.SeedanceModel)
	quote, err := service.QuoteMultimodalVideoPricing(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, quote, thirdPartyQuote)
	require.Equal(t, release, SeedanceModelForAccount(video, "alias"))
	require.Empty(t, SeedanceModelForAccount(video, "movie"))
	require.Empty(t, SeedanceModelForAccount(video, "doubao-seedance-2-6-unknown"))
	relay := &domain.Account{Type: domain.AccountTypeAPIKey, Platform: domain.PlatformMultimodal}
	require.Empty(t, SeedanceModelForAccount(relay, release))

	// An explicit price on the public model still takes precedence. A
	// missing tier in that price must not silently switch to the default.
	perSecond := .2
	group.ModelPricing = []domain.ChannelModelPricing{{Models: []string{release}, BillingMode: domain.BillingModeVideo,
		Intervals: []domain.PricingInterval{{TierLabel: "720p", PerRequestPrice: &perSecond}}}}
	group.CompileModelPricingIndex()
	req, err = NewVideoBalanceHoldRequest(key, video, info, body)
	require.NoError(t, err)
	explicit, err := service.QuoteMultimodalVideoPricing(t.Context(), req)
	require.NoError(t, err)
	require.InDelta(t, 1.60, explicit.ActualCost, 1e-8)
	require.Zero(t, explicit.ReservedOutputTokens)
	req.Resolution = "1080p"
	_, err = service.QuoteMultimodalVideoPricing(t.Context(), req)
	require.Error(t, err)
}

func TestThirdPartyVideoSeedanceReservationAndCapture(t *testing.T) {
	const model = "dreamina-seedance-2-5-260628"
	account := fixtureVideoProvider()
	account.Credentials["model_mapping"] = map[string]any{"movie": model}
	group := &domain.Group{ID: 3, RateMultiplier: 1, Platform: domain.PlatformMultimodal}
	key := &domain.APIKey{ID: 7, UserID: 42, GroupID: &group.ID, Group: group}
	repo := newReproVideoBillingRepo()
	engine := appbilling.NewBillingService(&config.Config{}, nil)
	cny := false
	engine.SetCNYPricingSource(func() bool { return cny })
	svc := &OpenAIGatewayService{
		cfg: &config.Config{}, cache: &reproGatewayCache{}, billingService: engine,
		resolver: appbilling.NewModelPricingResolver(nil, engine), usageBillingRepo: repo,
		httpUpstream: videoProviderHTTP{serve: func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodPost {
				require.Equal(t, "/prefix/v1/videos", r.URL.Path)
				raw, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.Equal(t, model, gjson.GetBytes(raw, "model").String())
				require.Equal(t, "24", gjson.GetBytes(raw, "seconds").Str)
				require.Equal(t, "https://cdn.example/ref.mp4", gjson.GetBytes(raw, "reference_videos.0").Str)
				require.False(t, gjson.GetBytes(raw, "content").Exists())
				return videoHTTPResponse(200, "application/json", `{"id":"v_123"}`), nil
			}
			require.Equal(t, "/prefix/v1/videos/v_123", r.URL.Path)
			return videoHTTPResponse(200, "application/json", `{"status":"completed","video_url":"https://cdn.example/secret.mp4","usage":{"completion_tokens":12345}}`), nil
		}},
	}
	body, err := mediaprotocol.NormalizeVideoInput([]byte(`{"model":"movie","prompt":"sea","seconds":24,"resolution":"1080p","reference_videos":["https://cdn.example/ref.mp4"]}`))
	require.NoError(t, err)
	body, err = mediaprotocol.PricedVideoInput(body, model)
	require.NoError(t, err)
	input, err := NewVideoBalanceHoldRequest(key, account, grokupstream.ParseGrokMediaRequest("application/json", body), body)
	require.NoError(t, err)
	require.True(t, input.VideoHasInput)
	hold, err := svc.ReserveMultimodalVideoBalance(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, "USD", hold.Currency)
	require.Equal(t, 24, hold.DurationSeconds)
	require.Positive(t, hold.ReservedOutputTokens)
	require.InDelta(t, 7e-6*float64(hold.ReservedOutputTokens), hold.HoldAmount, 1e-8)
	c := reproGinContext()
	c.Set("api_key", key)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewReader(body))
	result, err := svc.ForwardMultimodalMedia(t.Context(), c, account, mediaprotocol.VideoGenerate, "", body, "application/json", hold)
	require.NoError(t, err)
	require.Equal(t, model, result.SeedanceModel)
	require.True(t, result.ThirdPartyVideo)
	require.True(t, result.VideoHasInput)
	require.Contains(t, result.ResponseID, "s2m1.third_party_video.")
	cny = true
	for range 2 {
		w := httptest.NewRecorder()
		c, _ = gin.CreateTestContext(w)
		c.Set("api_key", key)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/"+result.ResponseID, nil)
		_, err = svc.ForwardMultimodalMedia(t.Context(), c, account, mediaprotocol.VideoStatus, result.ResponseID, nil, "", nil)
		require.NoError(t, err)
		require.Equal(t, "USD", gjson.Get(w.Body.String(), "currency").Str)
		require.InDelta(t, 7e-6*12345, gjson.Get(w.Body.String(), "cost").Float(), 1e-8)
		require.Equal(t, "/v1/videos/"+result.ResponseID+"/content", gjson.Get(w.Body.String(), "url").Str)
		require.NotContains(t, w.Body.String(), "secret.mp4")
	}
	require.Len(t, repo.captureCalls, 1)
}

func TestThirdPartyVideoReservationChangesWithMappedDuration(t *testing.T) {
	price := .10
	group := &domain.Group{ID: 3, RateMultiplier: 1, Platform: domain.PlatformMultimodal,
		ModelPricing: []domain.ChannelModelPricing{{
			Models: []string{"movie"}, BillingMode: domain.BillingModeVideo,
			Intervals: []domain.PricingInterval{{TierLabel: "720p", PerRequestPrice: &price}},
		}}}
	group.CompileModelPricingIndex()
	key := &domain.APIKey{ID: 7, UserID: 42, GroupID: &group.ID, Group: group}
	repo := newReproVideoBillingRepo()
	billing := appbilling.NewBillingService(&config.Config{}, nil)
	svc := &OpenAIGatewayService{usageBillingRepo: repo, billingService: billing, resolver: appbilling.NewModelPricingResolver(nil, billing)}
	input := VideoBalanceHoldRequest{APIKey: key, UserID: 42, GroupID: 3, AccountID: 99, Model: "movie", Resolution: "720p", DurationSeconds: 8}
	first, err := svc.ReserveMultimodalVideoBalance(t.Context(), input)
	require.NoError(t, err)
	require.InDelta(t, .8, first.HoldAmount, 1e-8)
	previous := input
	input.AccountID++
	require.True(t, previous.SamePriceInputs(input))
	video := fixtureVideoProvider()
	video.ID = input.AccountID
	video.Credentials["model_mapping"] = map[string]any{"movie": "vendor/movie-24s-gz-720p"}
	body, err := mediaprotocol.PricedVideoInput([]byte(`{"model":"movie","prompt":"clouds","duration":8}`), video.GetMappedModel("movie"))
	require.NoError(t, err)
	input, err = NewVideoBalanceHoldRequest(key, video, grokupstream.ParseGrokMediaRequest("application/json", body), body)
	require.NoError(t, err)
	require.Equal(t, 24, input.DurationSeconds)
	require.Equal(t, "720p", input.Resolution)
	require.False(t, previous.SamePriceInputs(input))
	require.NoError(t, svc.ReleaseMultimodalVideoBalance(t.Context(), first))
	changed, err := svc.ReserveMultimodalVideoBalance(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, appbilling.BalanceHoldStatusReleased, first.Status)
	require.NotEqual(t, first.HoldKey, changed.HoldKey)
	require.Equal(t, 24, changed.DurationSeconds)
	require.InDelta(t, 2.4, changed.HoldAmount, 1e-8)
	capture, err := svc.MultimodalVideoCapture(t.Context(), reproGinContext(), nil, changed, 18, 0)
	require.NoError(t, err)
	require.InDelta(t, 1.8, capture.UsageLog.ActualCost, 1e-8)
	require.Equal(t, 18, *capture.UsageLog.VideoDurationSeconds)
	// Long tasks must not use the previous 30-second settlement divisor.
	video.Credentials["model_mapping"] = map[string]any{"movie": "yb-happywan"}
	rules := mediaprotocol.ParseThirdPartyVideoRules("yb-happywan")
	rules.MaxSeconds = 45
	body, err = rules.PricedInput([]byte(`{"model":"movie","prompt":"clouds","duration":45,"resolution":"720p"}`))
	require.NoError(t, err)
	input, err = NewVideoBalanceHoldRequest(key, video, grokupstream.ParseGrokMediaRequest("application/json", body), body)
	require.NoError(t, err)
	require.Equal(t, 45, input.DurationSeconds)
	long, err := svc.ReserveMultimodalVideoBalance(t.Context(), input)
	require.NoError(t, err)
	require.InDelta(t, 4.5, long.HoldAmount, 1e-8)
	capture, err = svc.MultimodalVideoCapture(t.Context(), reproGinContext(), nil, long, 36, 0)
	require.NoError(t, err)
	require.Equal(t, 36, *capture.UsageLog.VideoDurationSeconds)
	require.InDelta(t, 3.6, capture.UsageLog.ActualCost, 1e-8)
	input.TierBilling, input.Resolution = true, ""
	_, err = svc.QuoteMultimodalVideoPricing(t.Context(), input)
	require.Error(t, err)
}

func TestThirdPartySeedanceAliasReservationAndCaptureUsesSamePrice(t *testing.T) {
	const public, mapped, canonical = "seedance-2.0-15s", "yb-seedance-2.0-15s", "doubao-seedance-2-0-260128"
	account := fixtureVideoProvider()
	account.Credentials["model_mapping"] = map[string]any{public: mapped}
	group := &domain.Group{ID: 3, Platform: domain.PlatformMultimodal, RateMultiplier: 1}
	key := &domain.APIKey{ID: 7, UserID: 42, GroupID: &group.ID, Group: group}
	repo := newReproVideoBillingRepo()
	engine := appbilling.NewBillingService(&config.Config{}, nil)
	cny := true
	engine.SetCNYPricingSource(func() bool { return cny })
	service := &OpenAIGatewayService{usageBillingRepo: repo, billingService: engine, resolver: appbilling.NewModelPricingResolver(nil, engine)}
	body := []byte(`{"model":"seedance-2.0-15s","prompt":"clouds","duration":6,"resolution":"720p"}`)
	input, err := NewVideoBalanceHoldRequest(key, account, grokupstream.ParseGrokMediaRequest("application/json", body), body)
	require.NoError(t, err)
	require.Equal(t, canonical, input.SeedanceModel)
	require.Equal(t, mapped, account.GetMappedModel(public))
	quote, err := service.QuoteMultimodalVideoPricing(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, "CNY", quote.Currency)
	hold, err := service.ReserveMultimodalVideoBalance(t.Context(), input)
	require.NoError(t, err)
	require.InDelta(t, quote.ActualCost, hold.HoldAmount, 1e-8)
	require.Positive(t, hold.ReservedOutputTokens)
	cny = false
	capture, err := service.MultimodalVideoCapture(t.Context(), reproGinContext(), account, hold, 6, 12345)
	require.NoError(t, err)
	require.InDelta(t, 46e-6*12345, capture.UsageLog.ActualCost, 1e-8)
	perSecond := .2
	group.ModelPricing = []domain.ChannelModelPricing{{Models: []string{public}, BillingMode: domain.BillingModeVideo,
		Intervals: []domain.PricingInterval{{TierLabel: "720p", PerRequestPrice: &perSecond}}}}
	group.CompileModelPricingIndex()
	explicit, err := service.QuoteMultimodalVideoPricing(t.Context(), input)
	require.NoError(t, err)
	require.InDelta(t, 1.2, explicit.ActualCost, 1e-8)
	input.Resolution = "1080p"
	_, err = service.QuoteMultimodalVideoPricing(t.Context(), input)
	require.Error(t, err)
}
