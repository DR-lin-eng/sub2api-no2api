package accounts

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestThirdPartyVideoModelsSyncAndConnection(t *testing.T) {
	for _, tc := range []struct{ name, base, expectedURL string }{
		{"root", "https://provider.example", "https://provider.example/v1/models"},
		{"versioned", "https://provider.example/prefix/v1/", "https://provider.example/prefix/v1/models"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acc := &domain.Account{ID: 12, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "provider-key", "base_url": tc.base, "media_protocol": "third_party_video",
					"model_mapping": map[string]any{"movie": "channel/movie-15s-gz"}}}
			repo := &batchModelsRepoStub{accounts: map[int64]*domain.Account{12: acc}, writes: map[int64][]string{}}
			httpPort := &testutil.HttpUpstreamRecorder{}
			svc := &AccountTestService{cfg: upstreamModelSyncTestConfig(), accountRepo: repo, httpUpstream: httpPort}
			refresh := func() {
				httpPort.Resp = &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}},
					Body: io.NopCloser(strings.NewReader(`{"object":"list","data":[{"id":"channel/movie-15s-gz","owned_by":"provider","output_modalities":["video"]},{"id":"vendor/other-8s"},{"id":"chat-only","output_modalities":["text"]},{"id":"static-image","modalities":{"output":["image"]}}]}`))}
			}
			verify := func() {
				require.Equal(t, http.MethodGet, httpPort.LastReq.Method)
				require.Equal(t, tc.expectedURL, httpPort.LastReq.URL.String())
				require.True(t, accounttransport.HTTPUpstreamRedirectsDisabled(httpPort.LastReq.Context()))
				require.Equal(t, "Bearer provider-key", httpPort.LastReq.Header.Get("Authorization"))
			}
			refresh()
			ids, err := svc.FetchUpstreamSupportedModels(t.Context(), acc)
			require.NoError(t, err)
			require.Equal(t, []string{"channel/movie-15s-gz", "vendor/other-8s"}, ids)
			verify()
			refresh()
			batch, err := svc.BatchSyncUpstreamModels(t.Context(), []int64{12})
			require.NoError(t, err)
			require.Equal(t, 1, batch.Success)
			require.Equal(t, ids, repo.writes[12])
			require.Len(t, repo.catalogs[12].Models, len(ids))
			verify()
			for _, model := range []string{"movie", "missing"} {
				refresh()
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest("POST", "/api/v1/admin/accounts/12/test", nil)
				err := svc.TestAccountConnection(c, 12, model, "ignored", "")
				verify()
				require.NotContains(t, rec.Body.String(), "provider-key")
				if model == "movie" {
					require.NoError(t, err)
					require.Contains(t, rec.Body.String(), "test_complete")
				} else {
					require.Error(t, err)
					require.NotContains(t, rec.Body.String(), "test_complete")
				}
			}
		})
	}
}
