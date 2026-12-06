//go:build unit

package accounts

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestGrokCatalogMalformedResponsesNeverPersist(t *testing.T) {
	for _, raw := range []string{`{"error":"failed","data":[{"id":"grok-4.6"}]}`, `{"data":null}`, `{"data":[null]}`, `{"data":[1]}`, `{"data":[{}]}`, `{"data":["bad id"]}`, `{}`, `null`} {
		ids, err := extractGrokUpstreamModelIDs([]byte(raw))
		require.Error(t, err, raw)
		require.Empty(t, ids)
	}
	ids, err := extractGrokUpstreamModelIDs([]byte(`{"data":["grok-4.6",{"name":"Display","_meta":{"model":"grok-4.5"}}]}`))
	require.NoError(t, err)
	require.Equal(t, []string{"grok-4.5", "grok-4.6"}, ids)
	account := &domain.Account{ID: 1, Platform: domain.PlatformGrok, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture", "base_url": "https://upstream.example/v1"}, Extra: map[string]any{"other": "kept"}}
	upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{catalogHTTPResponse(`{"data":[{"id":"grok-4.6"}]}`)}}
	repo := &sync20261027Repo{updates: map[int64]map[string]any{}}
	svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: upstreamModelSyncTestConfig()}
	catalog, err := svc.SyncUpstreamModelCatalog(context.Background(), account)
	require.NoError(t, err)
	require.NotEmpty(t, catalog.DiscoveryScope)
	require.Equal(t, "fresh", grokupstream.GetGrokModelDiagnostics(account).State)
	before, _ := json.Marshal(repo.updates)
	upstream.Responses = []*http.Response{catalogHTTPResponse(`{"data":[{"id":"grok-4.5"}],"has_more":true}`)}
	_, err = svc.SyncUpstreamModelCatalog(context.Background(), account)
	require.Error(t, err)
	after, _ := json.Marshal(repo.updates)
	require.Equal(t, string(before), string(after))
	account.Credentials["base_url"] = "https://changed.example/v1"
	require.Equal(t, "source_changed", grokupstream.GetGrokModelDiagnostics(account).State)
}

type sync20261027Repo struct {
	ports.AccountRepository
	updates map[int64]map[string]any
}

func (r *sync20261027Repo) UpdateUpstreamModelCatalog(_ context.Context, a *domain.Account, s *modelcatalog.Snapshot) error {
	r.updates[a.ID] = map[string]any{modelcatalog.ExtraKey: s}
	return nil
}
