//go:build unit

package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/idempotency"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type videoManualUpstream struct {
	ports.HTTPUpstream
	do func(*http.Request) (*http.Response, error)
}

func (u videoManualUpstream) Do(r *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.do(r)
}
func videoTestResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
}
func manualVideoFixture(t *testing.T, protocol string, run func(*http.Request) (*http.Response, error)) (*AccountTestService, *domain.Account, *testutil.InMemoryIdempotencyRepo) {
	t.Helper()
	old := idempotency.DefaultIdempotencyCoordinator()
	t.Cleanup(func() { idempotency.SetDefaultIdempotencyCoordinator(old) })
	db := testutil.NewInMemoryIdempotencyRepo()
	idempotency.SetDefaultIdempotencyCoordinator(idempotency.NewIdempotencyCoordinator(db, idempotency.DefaultIdempotencyConfig()))
	group := &domain.Group{ID: 7, Name: "Video test", Platform: domain.PlatformMultimodal, Status: domain.StatusActive}
	target := "vendor/movie-720p"
	if protocol == "ark" {
		target = "doubao-seedance-2-0-260128"
	}
	account := &domain.Account{ID: 31, Type: domain.AccountTypeAPIKey, Platform: domain.PlatformMultimodal, Status: domain.StatusActive,
		Groups: []*domain.Group{group}, GroupIDs: []int64{7},
		Credentials: map[string]any{"base_url": "https://provider.example", "api_key": "private-fixture-key", "media_protocol": protocol,
			"model_mapping": map[string]any{"movie": target}},
	}
	repo := &batchModelsRepoStub{accounts: map[int64]*domain.Account{31: account}, writes: map[int64][]string{}}
	upstream := videoManualUpstream{do: run}
	cfg := &config.Config{}
	gateway := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{cfg: cfg, httpUpstream: upstream})
	svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: cfg, videoTestGateway: gateway}
	return svc, account, db
}
func videoSpec() VideoTestRequest {
	return VideoTestRequest{GroupID: 7, Model: "movie", Prompt: "A lighthouse at sunrise", Duration: 4, Resolution: "720p", AspectRatio: "16:9", ConfirmCharge: true}
}

func TestManualVideoGenerationSubmitPollDownloadAndReplay(t *testing.T) {
	for _, protocol := range []string{"third_party_video", "ark", "relay"} {
		t.Run(protocol, func(t *testing.T) {
			var posts, gets int
			var wire []byte
			svc, account, db := manualVideoFixture(t, protocol, func(req *http.Request) (*http.Response, error) {
				if req.URL.Host == "cdn.example" {
					require.Empty(t, req.Header.Get("Authorization"))
					require.Empty(t, req.Header.Get("Cookie"))
					require.Empty(t, req.Header.Get("Referer"))
					require.True(t, accounttransport.HTTPUpstreamRedirectsDisabled(req.Context()))
					return &http.Response{StatusCode: 200, ContentLength: 24, Header: http.Header{"Content-Type": {"video/mp4"}},
						Body: io.NopCloser(strings.NewReader("\x00\x00\x00\x18ftypisom000000000000"))}, nil
				}
				require.Equal(t, "Bearer private-fixture-key", req.Header.Get("Authorization"))
				require.True(t, accounttransport.HTTPUpstreamRedirectsDisabled(req.Context()))
				if req.Method == http.MethodPost {
					posts++
					var err error
					wire, err = io.ReadAll(req.Body)
					require.NoError(t, err)
					expected := "/v1/videos"
					if protocol == "ark" {
						expected = "/api/v3/contents/generations/tasks"
					}
					if protocol == "relay" {
						expected = "/v1/videos/generations"
					}
					require.Equal(t, expected, req.URL.Path)
					if protocol == "ark" {
						return videoTestResponse(200, `{"id":"job-1"}`), nil
					}
					return videoTestResponse(200, `{"id":"job-1","status":"completed","url":"https://ignored.example"}`), nil
				}
				gets++
				require.Contains(t, req.URL.Path, "job-1")
				if gets == 1 {
					if protocol == "ark" {
						return videoTestResponse(200, `{"id":"job-1","status":"running"}`), nil
					}
					return videoTestResponse(200, `{"id":"job-1","status":"in_progress","progress":40}`), nil
				}
				if protocol == "ark" {
					return videoTestResponse(200, `{"id":"job-1","status":"succeeded","content":{"video_url":"https://cdn.example/result.mp4?sig=private"},"usage":{"completion_tokens":42}}`), nil
				}
				return videoTestResponse(200, `{"id":"job-1","status":"completed","video_url":"https://cdn.example/result.mp4?sig=private"}`), nil
			})
			id := uuid.NewString()
			initial, err := svc.SubmitAccountVideoTest(t.Context(), 80, 31, id, videoSpec())
			require.NoError(t, err)
			require.Equal(t, "queued", initial.Status, "a receipt is never generation success")
			require.Equal(t, "job-1", initial.ProviderTaskID)
			require.Equal(t, 1, posts)
			require.NotEqual(t, "movie", gjson.GetBytes(wire, "model").Str)
			require.NotContains(t, string(wire), "confirm_charge")
			again, err := svc.SubmitAccountVideoTest(t.Context(), 80, 31, id, videoSpec())
			require.NoError(t, err)
			require.True(t, again.Replay)
			require.Equal(t, 1, posts)
			require.Equal(t, "movie", again.Model)
			pending, err := svc.GetAccountVideoTest(t.Context(), 80, 31, id)
			require.NoError(t, err)
			require.Equal(t, "in_progress", pending.Status)
			// A new service on another node can resolve the same SQL receipt.
			other := &AccountTestService{accountRepo: svc.accountRepo, httpUpstream: svc.httpUpstream, cfg: svc.cfg, videoTestGateway: svc.videoTestGateway}
			completed, err := other.GetAccountVideoTest(t.Context(), 80, 31, id)
			require.NoError(t, err)
			require.Equal(t, "completed", completed.Status)
			raw, err := json.Marshal(completed)
			require.NoError(t, err)
			require.NotContains(t, string(raw), "cdn.example")
			rec, err := db.GetByScopeAndKeyHash(t.Context(), videoTestScope(80, 31), idempotency.HashIdempotencyKey(id))
			require.NoError(t, err)
			require.NotNil(t, rec.ResponseBody)
			require.NotContains(t, *rec.ResponseBody, "private-fixture-key")
			require.NotContains(t, *rec.ResponseBody, "sig=private")
			require.NotContains(t, *rec.ResponseBody, "A lighthouse")
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "/admin/accounts/31/video-test/"+id+"/content", nil)
			require.NoError(t, other.DownloadAccountVideoTest(t.Context(), c, 80, 31, id))
			require.Equal(t, 1, posts)
			before := gets
			_, err = svc.GetAccountVideoTest(t.Context(), 81, 31, id)
			require.Error(t, err)
			require.Equal(t, before, gets)
			saved := account.Credentials["base_url"]
			account.Credentials["base_url"] = "https://changed.example"
			_, err = svc.GetAccountVideoTest(t.Context(), 80, 31, id)
			require.ErrorContains(t, err, "configuration has changed")
			require.Equal(t, before, gets)
			account.Credentials["base_url"] = saved
			changed := videoSpec()
			changed.Prompt = "different"
			_, err = svc.SubmitAccountVideoTest(t.Context(), 80, 31, id, changed)
			require.ErrorIs(t, err, domain.ErrIdempotencyKeyConflict)
			require.Equal(t, 1, posts)
		})
	}
}

func TestManualVideoGenerationValidationAndUncertainOutcomes(t *testing.T) {
	var count int
	svc, account, _ := manualVideoFixture(t, "third_party_video", func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodPost {
			count++
		}
		return videoTestResponse(503, `{"error":"private-fixture-key https://private.example"}`), nil
	})
	for _, edit := range []func(*VideoTestRequest){
		func(r *VideoTestRequest) { r.ConfirmCharge = false },
		func(r *VideoTestRequest) { r.GroupID = 99 },
		func(r *VideoTestRequest) { r.Model = "missing" },
		func(r *VideoTestRequest) { r.Duration = 46 },
		func(r *VideoTestRequest) { r.Resolution = "wrong" },
		func(r *VideoTestRequest) { r.Images = []string{"http://127.0.0.1/private"} },
		func(r *VideoTestRequest) { r.Audios = []string{"file:///etc/passwd"} },
		func(r *VideoTestRequest) { r.Videos = make([]string, 11) },
		func(r *VideoTestRequest) { r.Prompt = strings.Repeat("x", 18001) },
	} {
		r := videoSpec()
		edit(&r)
		_, err := svc.SubmitAccountVideoTest(t.Context(), 80, 31, uuid.NewString(), r)
		require.Error(t, err)
		require.Zero(t, count)
	}
	account.Extra = map[string]any{modelcatalog.ExtraKey: &modelcatalog.Snapshot{Version: 1, Source: domain.PlatformMultimodal,
		Models: map[string]modelcatalog.Descriptor{"vendor/movie-720p": {"output_modalities": json.RawMessage(`["text"]`)}}}}
	_, err := svc.SubmitAccountVideoTest(t.Context(), 80, 31, uuid.NewString(), videoSpec())
	require.Error(t, err)
	require.Zero(t, count)
	account.Extra = nil
	id := uuid.NewString()
	result, err := svc.SubmitAccountVideoTest(t.Context(), 80, 31, id, videoSpec())
	require.NoError(t, err)
	require.Equal(t, "unknown", result.Status)
	require.NotContains(t, result.Message, "private-fixture-key")
	require.NotContains(t, result.Message, "private.example")
	for range 3 {
		_, err = svc.SubmitAccountVideoTest(t.Context(), 80, 31, id, videoSpec())
		require.NoError(t, err)
		_, err = svc.GetAccountVideoTest(t.Context(), 80, 31, id)
		require.NoError(t, err)
	}
	require.Equal(t, 1, count)
}

func TestManualVideoGenerationConcurrentSubmitAndStatusFailure(t *testing.T) {
	var posts atomic.Int32
	var ready atomic.Bool
	svc, _, _ := manualVideoFixture(t, "third_party_video", func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodPost {
			posts.Add(1)
			return videoTestResponse(200, `{"id":"job-1"}`), nil
		}
		if !ready.Load() {
			return videoTestResponse(404, `{"error":"private detail"}`), nil
		}
		return videoTestResponse(200, `{"id":"job-1","status":"failed","error":"private detail"}`), nil
	})
	id := uuid.NewString()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			_, _ = svc.SubmitAccountVideoTest(context.Background(), 80, 31, id, videoSpec())
		})
	}
	wg.Wait()
	require.Equal(t, int32(1), posts.Load())
	_, err := svc.GetAccountVideoTest(t.Context(), 80, 31, id)
	require.ErrorContains(t, err, "same test")
	replay, err := svc.SubmitAccountVideoTest(t.Context(), 80, 31, id, videoSpec())
	require.NoError(t, err)
	require.True(t, replay.Replay)
	ready.Store(true)
	task, err := svc.GetAccountVideoTest(t.Context(), 80, 31, id)
	require.NoError(t, err)
	require.Equal(t, "failed", task.Status)
	require.NotContains(t, task.Message, "private detail")
	require.Equal(t, int32(1), posts.Load())
}

type videoTestSaveFailure struct {
	ports.IdempotencyRepository
	calls int
	at    int
}

func (r *videoTestSaveFailure) MarkSucceeded(ctx context.Context, id int64, status int, body string, expiryTime time.Time) error {
	r.calls++
	if r.calls == r.at {
		return errors.New("database unavailable")
	}
	return r.IdempotencyRepository.MarkSucceeded(ctx, id, status, body, expiryTime)
}
func TestManualVideoGenerationPersistenceFailureNeverReposts(t *testing.T) {
	for _, at := range []int{1, 2} {
		t.Run(strconv.Itoa(at), func(t *testing.T) {
			var posts int
			svc, _, db := manualVideoFixture(t, "third_party_video", func(req *http.Request) (*http.Response, error) {
				posts++
				return videoTestResponse(200, `{"id":"job-1"}`), nil
			})
			repo := &videoTestSaveFailure{IdempotencyRepository: db, at: at}
			idempotency.SetDefaultIdempotencyCoordinator(idempotency.NewIdempotencyCoordinator(repo, idempotency.DefaultIdempotencyConfig()))
			id := uuid.NewString()
			_, err := svc.SubmitAccountVideoTest(t.Context(), 80, 31, id, videoSpec())
			require.Error(t, err)
			before := posts
			for range 2 {
				_, _ = svc.SubmitAccountVideoTest(t.Context(), 80, 31, id, videoSpec())
			}
			require.Equal(t, before, posts)
			require.Equal(t, at-1, posts)
		})
	}
}

func TestManualVideoGenerationUsesChannelPublicNamesAndRules(t *testing.T) {
	var posts int
	var body []byte
	svc, account, _ := manualVideoFixture(t, "third_party_video", func(req *http.Request) (*http.Response, error) {
		posts++
		var err error
		body, err = io.ReadAll(req.Body)
		require.NoError(t, err)
		return videoTestResponse(200, `{"id":"job-channel"}`), nil
	})
	fixture := testutil.NewChannelFixture()
	fixture.GroupPlatform[7] = domain.PlatformMultimodal
	fixture.ChannelByGroupID[7] = &domain.Channel{ID: 21, Status: domain.StatusActive, RestrictModels: true,
		BillingModelSource: domain.BillingModelSourceChannelMapped,
		ModelMapping:       map[string]map[string]string{domain.PlatformMultimodal: {"external movie": "movie"}},
		ModelPricing:       []domain.ChannelModelPricing{{Platform: domain.PlatformMultimodal, Models: []string{"movie"}}},
		FeaturesConfig: map[string]any{"video_model_rules": map[string]any{domain.PlatformMultimodal: map[string]any{
			"external movie": map[string]any{"note": "private channel note", "limits": map[string]any{
				"file_types": []any{"image"}, "min_files": map[string]any{"image": 1}, "max_files": map[string]any{"image": 2},
				"duration": map[string]any{"min": 4, "max": 10}, "resolutions": []any{"720p"},
			}},
		}}},
	}
	channels := newTestChannelServiceFromFixture(fixture)
	gw := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{cfg: svc.cfg, httpUpstream: svc.httpUpstream, channelService: channels})
	svc.videoTestGateway = gw
	options, err := svc.AccountVideoTestOptions(t.Context(), 31, 7, 21)
	require.NoError(t, err)
	var names []string
	for _, model := range options.Models {
		names = append(names, model.ID)
	}
	require.Contains(t, names, "external movie")
	serialized, err := json.Marshal(options)
	require.NoError(t, err)
	require.NotContains(t, string(serialized), "private channel note")
	r := videoSpec()
	r.Model = "external movie"
	r.ChannelID = 22
	_, err = svc.SubmitAccountVideoTest(t.Context(), 80, 31, uuid.NewString(), r)
	require.ErrorContains(t, err, "no longer active")
	require.Zero(t, posts)
	r.ChannelID = 21
	_, err = svc.SubmitAccountVideoTest(t.Context(), 80, 31, uuid.NewString(), r)
	require.ErrorContains(t, err, "at least")
	require.Zero(t, posts)
	r.Images = []string{"https://cdn.example/image.png"}
	accepted, err := svc.SubmitAccountVideoTest(t.Context(), 80, 31, uuid.NewString(), r)
	require.NoError(t, err)
	require.Equal(t, "external movie", accepted.Model)
	require.Equal(t, account.GetMappedModel("movie"), gjson.GetBytes(body, "model").Str)
	require.NotContains(t, string(body), "private channel note")
	require.Equal(t, 1, posts)
}

func TestManualVideoGenerationRecoverUnknownByBusinessID(t *testing.T) {
	var posts, lookups, reads int
	var supplierKey string
	svc, _, _ := manualVideoFixture(t, "third_party_video", func(req *http.Request) (*http.Response, error) {
		require.True(t, accounttransport.HTTPUpstreamRedirectsDisabled(req.Context()))
		require.Equal(t, "provider.example", req.URL.Host)
		switch {
		case req.Method == http.MethodPost:
			posts++
			wire, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			supplierKey = gjson.GetBytes(wire, "client_request_id").Str
			require.NotEmpty(t, supplierKey)
			return nil, errors.New("connection closed after acceptance")
		case req.URL.Path == "/v1/tasks/by-client-request-id":
			lookups++
			require.Equal(t, http.MethodGet, req.Method)
			require.Equal(t, supplierKey, req.URL.Query().Get("client_request_id"))
			if lookups == 1 {
				return videoTestResponse(200, `{"id":"foreign","client_request_id":"different"}`), nil
			}
			return videoTestResponse(200, `{"id":"original-1"}`), nil
		default:
			reads++
			require.Equal(t, "/v1/videos/original-1", req.URL.Path)
			return videoTestResponse(200, `{"id":"original-1","status":"completed","url":"https://cdn.example/sample.mp4"}`), nil
		}
	})
	id := uuid.NewString()
	result, err := svc.SubmitAccountVideoTest(t.Context(), 7, 31, id, videoSpec())
	require.NoError(t, err)
	require.Equal(t, "unknown", result.Status)
	require.NotContains(t, supplierKey, id)
	result, err = svc.GetAccountVideoTest(t.Context(), 7, 31, id)
	require.NoError(t, err)
	require.Equal(t, "unknown", result.Status)
	require.Zero(t, reads)
	for range 2 {
		result, err = svc.GetAccountVideoTest(t.Context(), 7, 31, id)
		require.NoError(t, err)
		require.Equal(t, "original-1", result.ProviderTaskID)
		require.Equal(t, "completed", result.Status)
		require.Equal(t, 100, result.Progress)
	}
	require.Equal(t, 1, posts)
	require.Equal(t, 2, lookups)
	require.Equal(t, 2, reads)
}

func TestManualVideoGenerationStatusMustMatchReceipt(t *testing.T) {
	var statusBody string
	var requests int
	svc, _, _ := manualVideoFixture(t, "third_party_video", func(req *http.Request) (*http.Response, error) {
		requests++
		if req.Method == http.MethodPost {
			return videoTestResponse(200, `{"task_id":"test-only"}`), nil
		}
		require.Equal(t, "/v1/videos/test-only", req.URL.Path)
		return videoTestResponse(200, statusBody), nil
	})
	id := uuid.NewString()
	_, err := svc.SubmitAccountVideoTest(t.Context(), 80, 31, id, videoSpec())
	require.NoError(t, err)
	statusBody = `{"id":"test-only","status":"completed"}`
	pending, err := svc.GetAccountVideoTest(t.Context(), 80, 31, id)
	require.NoError(t, err)
	require.Equal(t, "in_progress", pending.Status)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	require.Error(t, svc.DownloadAccountVideoTest(t.Context(), c, 80, 31, id))
	for _, raw := range []string{
		`{"id":"other","status":"completed","url":"https://cdn.example/other.mp4"}`,
		`{"id":"test-only","status":"completed","url":"http://127.0.0.1/video.mp4"}`,
		`<html>not a receipt</html>`,
	} {
		statusBody = raw
		require.Error(t, svc.DownloadAccountVideoTest(t.Context(), c, 80, 31, id))
	}
	require.Equal(t, 6, requests)
}

func (u videoManualUpstream) DoWithTLS(r *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.do(r)
}

func TestManualVideoGenerationDoesNotDependOnDiscovery(t *testing.T) {
	var lists, posts int
	svc, account, _ := manualVideoFixture(t, "third_party_video", func(r *http.Request) (*http.Response, error) {
		if r.Method == "GET" {
			lists++
			require.Equal(t, "/v1/models", r.URL.Path)
			return videoTestResponse(404, "{}"), nil
		}
		posts++
		require.Equal(t, "/v1/videos", r.URL.Path)
		return videoTestResponse(200, `{"id":"manual-task"}`), nil
	})
	delete(account.Credentials, "model_mapping")
	options, err := svc.AccountVideoTestOptions(t.Context(), 31, 7, 0)
	require.NoError(t, err)
	require.Empty(t, options.Models)
	require.Equal(t, 1, lists)
	require.Zero(t, posts)
	result, err := svc.SubmitAccountVideoTest(t.Context(), 80, 31, uuid.NewString(), videoSpec())
	require.NoError(t, err)
	require.Equal(t, "manual-task", result.ProviderTaskID)
	require.Equal(t, 1, lists)
	require.Equal(t, 1, posts)
}
