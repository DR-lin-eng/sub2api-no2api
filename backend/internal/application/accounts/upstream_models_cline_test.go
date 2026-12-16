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
