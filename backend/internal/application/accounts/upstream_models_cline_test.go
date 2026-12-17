//go:build unit

package accounts

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestAppendClineRecommendedModelsOnlyForOfficialCline(t *testing.T) {
	account := &domain.Account{ID: 9, Platform: domain.PlatformCline, Type: domain.AccountTypeAPIKey}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"clinePass":[{"id":"cline-pass/model"}],"free":[{"id":"cline-free/model"}]}`)),
	}}
	service := &AccountTestService{httpUpstream: upstream, cfg: &config.Config{}}
	req, err := http.NewRequest(http.MethodGet, "https://api.cline.bot/api/v1/models", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer fixture")

	models := service.appendClineRecommendedModels(req, account, []string{"base-model"}, 1<<20)
	require.Equal(t, []string{"base-model", "cline-free/model", "cline-pass/model"}, models)
	require.Len(t, upstream.Requests, 1)
	require.Equal(t, "https://api.cline.bot/api/v1/ai/cline/recommended-models", upstream.LastReq.URL.String())
	require.Equal(t, "Bearer fixture", upstream.LastReq.Header.Get("Authorization"))

	relay, err := http.NewRequest(http.MethodGet, "https://relay.example/v1/models", nil)
	require.NoError(t, err)
	require.Equal(t, []string{"base-model"}, service.appendClineRecommendedModels(relay, account, []string{"base-model"}, 1<<20))
	require.Len(t, upstream.Requests, 1)
}

func TestClineRecommendedModelCatalogFallback(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		want        []string
	}{
		{"recommended", `{"clinePass":[{"id":"cline-pass/a"}],"free":[{"id":"free/b"},{"id":"base"}]}`, []string{"base", "cline-pass/a", "free/b"}},
		{"malformed", `<html>bad gateway</html>`, []string{"base"}},
		{"invalid supplemental ID", `{"free":[{"id":"invalid *"}]}`, []string{"base"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := func(raw string) *http.Response {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}
			}
			upstream := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{response(`{"data":[{"id":"base"}]}`), response(tc.extra)}}
			svc := &AccountTestService{cfg: upstreamModelSyncTestConfig(), httpUpstream: upstream}
			account := &domain.Account{ID: 9, Platform: domain.PlatformCline, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture", "api_protocol": domain.APIProtocolAdaptive}}
			models, err := svc.FetchUpstreamSupportedModels(t.Context(), account)
			require.NoError(t, err)
			require.Equal(t, tc.want, models)
			require.Len(t, upstream.Requests, 2)
			require.Equal(t, "https://api.cline.bot/api/v1/models", upstream.Requests[0].URL.String())
			require.Equal(t, "Bearer fixture", upstream.Requests[1].Header.Get("Authorization"))
		})
	}
}
