package accounts

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestSeedanceConnectionIsReadOnlyAndPrivate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		success bool
	}{
		{"empty", 200, `{"total":0,"items":[]}`, true},
		{"private", 200, `{"total":17,"items":[{"id":"private-task","content":{"video_url":"https://cdn.example/private"}}]}`, true},
		{"forbidden", 403, `{"error":"private-task"}`, false},
		{"redirect", 302, "", false},
		{"invalid", 200, `{"data":[]}`, false},
		{"oversize", 200, strings.Repeat(" ", 256<<10) + `{"total":0,"items":[]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, requests, c, rec := newTypeSafeAccountTestFixture(t, tc.status, tc.body)
			repo.account.Platform = domain.PlatformMultimodal
			repo.account.Credentials = map[string]any{
				"api_key": "ark-fixture-key", "media_protocol": "ark", "base_url": "https://ark.ap-southeast.bytepluses.com/api/v3/",
				"header_override_enabled": true, "header_overrides": map[string]any{"x-fixture": "yes"},
			}
			err := svc.TestAccountConnection(c, repo.account.ID, "seedance", "private prompt", "")
			if tc.success {
				require.NoError(t, err)
				require.Contains(t, rec.Body.String(), `"type":"test_complete"`)
			} else {
				require.Error(t, err)
				require.NotContains(t, rec.Body.String(), `"type":"test_complete"`)
			}
			require.Len(t, *requests, 1)
			req := (*requests)[0]
			require.Equal(t, http.MethodGet, req.Method)
			require.Equal(t, "ark.ap-southeast.bytepluses.com", req.URL.Host)
			require.Equal(t, "/api/v3/contents/generations/tasks", req.URL.Path)
			require.Equal(t, "1", req.URL.Query().Get("page_size"))
			require.Equal(t, "queued", req.URL.Query().Get("filter.status"))
			require.True(t, accounttransport.HTTPUpstreamRedirectsDisabled(req.Context()))
			require.Equal(t, "Bearer ark-fixture-key", req.Header.Get("Authorization"))
			var headers strings.Builder
			require.NoError(t, req.Header.Write(&headers))
			require.Contains(t, strings.ToLower(headers.String()), "x-fixture: yes\r\n")
			require.Empty(t, req.Header.Get("x-api-key"))
			for _, secret := range []string{"private-task", "private prompt", "ark-fixture-key", "cdn.example"} {
				require.NotContains(t, rec.Body.String(), secret)
			}
			// An inference key is never sent to /v1/models for the Ark provider.
			_, err = svc.FetchUpstreamSupportedModels(context.Background(), repo.account)
			require.ErrorContains(t, err, "Ark")
			require.Len(t, *requests, 1)
		})
	}
}

func TestMultimodalConnectionUsesConfiguredRelay(t *testing.T) {
	svc, repo, requests, c, _ := newTypeSafeAccountTestFixture(t, 200, `{"data":[{"id":"seedance"}]}`)
	repo.account.Platform = domain.PlatformMultimodal
	repo.account.Credentials["base_url"] = "https://media.example/v1"
	require.NoError(t, svc.TestAccountConnection(c, 31, "", "", ""))
	require.Len(t, *requests, 1)
	require.Equal(t, "https://media.example/v1/models", (*requests)[0].URL.String())
}
