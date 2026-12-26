package accounts

import (
	"os"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestMultimodalCatalogAcceptsProviderFixtureAndFiltersByProtocol(t *testing.T) {
	body, err := os.ReadFile("testdata/multimodal_models.json")
	require.NoError(t, err)
	for _, protocol := range []string{"relay", "third_party_video"} {
		t.Run(protocol, func(t *testing.T) {
			account := &domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
				Credentials: map[string]any{"media_protocol": protocol, "base_url": "https://media.example/v1", "api_key": "fixture"}}
			upstream := &testutil.HttpUpstreamRecorder{Resp: catalogHTTPResponse(string(body))}
			svc := &AccountTestService{httpUpstream: upstream, cfg: upstreamModelSyncTestConfig()}
			catalog, err := svc.FetchUpstreamModelCatalog(t.Context(), account)
			require.NoError(t, err)
			count := 56
			if protocol == "third_party_video" {
				count = 54
				require.NotContains(t, catalog.Models, "gpt-image-2.6-flare-sync")
			} else {
				require.Equal(t, "破甲图片-Seedream-5.0-pro2k", catalog.RecommendedMappings["Seedream-5.0-pro2"])
			}
			require.Len(t, catalog.Models, count)
			require.Contains(t, catalog.Models, "ov-seedance2.5 720p-flash")
			require.Contains(t, catalog.Models, "wan 3.0-480p-nsfw")
			modes, present := modelcatalog.OutputModalities(catalog.Metadata["cf-超分-720p-15s"])
			require.True(t, present)
			require.Equal(t, []string{"video"}, modes)
			snapshot, err := catalog.Snapshot(account.Platform, time.Now())
			require.NoError(t, err)
			require.NotNil(t, modelcatalog.ReadSnapshot(map[string]any{modelcatalog.ExtraKey: snapshot}))
		})
	}
}

func TestMultimodalCatalogParsesMixedStringAndObjectIDs(t *testing.T) {
	for _, body := range []string{
		`{"data":["wan 3.0",{"id":"中文模型"},{"model_id":"provider-seedream-5.0"}]}`,
		`["wan 3.0",{"id":"中文模型"},{"model_id":"provider-seedream-5.0"}]`,
	} {
		ids, err := extractMultimodalUpstreamModelIDs([]byte(body))
		require.NoError(t, err)
		require.ElementsMatch(t, []string{"wan 3.0", "中文模型", "provider-seedream-5.0"}, ids)
		_, err = modelcatalog.ParseMultimodal([]byte(body), ids)
		require.NoError(t, err)
	}
	for _, body := range []string{`{"data":[null]}`, `{"data":[{}]}`, `{"data":["bad\nmodel"]}`, `{"error":"failed","data":["valid"]}`} {
		_, err := extractMultimodalUpstreamModelIDs([]byte(body))
		require.Error(t, err)
	}
}
