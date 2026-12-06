package accounts

import (
	context "context"
	io "io"
	http "net/http"
	strings "strings"
	testing "testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	modelcatalog "github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	testutil "github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	require "github.com/stretchr/testify/require"
)

func catalogHTTPResponse(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestUpstreamCatalogPaginationUsesSameTransportAndIsBounded(t *testing.T) {
	account := &domain.Account{ID: 1, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture", "base_url": "https://upstream.example/v1"}, Concurrency: 2}
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{catalogHTTPResponse(`{"data":[{"id":"model-1","context_window":777}],"has_more":true,"last_id":"model-1"}`), catalogHTTPResponse(`{"data":[{"id":"model-2","max_output_tokens":123}],"has_more":false}`)}}
	svc := &AccountTestService{httpUpstream: upstream, cfg: upstreamModelSyncTestConfig()}
	catalog, err := svc.FetchUpstreamModelCatalog(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, []string{"model-1", "model-2"}, catalog.Models)
	require.Len(t, upstream.Requests, 2)
	require.Equal(t, "model-1", upstream.Requests[1].URL.Query().Get("after_id"))
	require.Equal(t, "777", string(catalog.Metadata["model-1"]["context_window"]))
	upstream.Responses = []*http.Response{catalogHTTPResponse(`{"data":[{"id":"model-1"}],"has_more":true}`)}
	_, err = svc.FetchUpstreamModelCatalog(context.Background(), account)
	require.Error(t, err)
}

type catalogSyncRepoStub struct{ *oauthModelSyncRepoStub }

func (r *catalogSyncRepoStub) UpdateUpstreamModelCatalog(ctx context.Context, account *domain.Account, snapshot *modelcatalog.Snapshot) error {
	return r.UpdateExtra(ctx, account.ID, map[string]any{modelcatalog.ExtraKey: snapshot})
}

func TestOAuthModelSyncCatalogFailurePreservesPreviousSnapshot(t *testing.T) {
	repo := &catalogSyncRepoStub{&oauthModelSyncRepoStub{}}
	fetcher := &openAIModelsManifestFetcherStub{manifest: &gatewaycore.CodexModelsManifest{Body: []byte(`{"models":[{"slug":"gpt-6.1-sol","context_window":777777,"input_modalities":[]}]}`)}}
	service := openaiupstream.NewOAuthModelSyncService(repo, &AccountTestService{openAIModelsManifest: fetcher}, openaiupstream.OAuthModelSyncOptions{})
	account := domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	require.True(t, service.SyncAccount(context.Background(), account))
	before := repo.updates[account.ID][modelcatalog.ExtraKey]
	require.NotNil(t, before)
	fetcher.manifest.Body = []byte(`{"models":[{"slug":"bad model"}]}`)
	require.False(t, service.SyncAccount(context.Background(), account))
	require.Same(t, before, repo.updates[account.ID][modelcatalog.ExtraKey])
	fetcher.manifest.Body = []byte(`{"models":[{"slug":"new-model"}]}`)
	require.True(t, service.SyncAccount(context.Background(), account))
	snapshot, ok := repo.updates[account.ID][modelcatalog.ExtraKey].(*modelcatalog.Snapshot)
	require.True(t, ok)
	require.Contains(t, snapshot.Models, "new-model")
	require.NotContains(t, snapshot.Models, "gpt-6.1-sol")
}
