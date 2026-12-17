//go:build unit

package cnprovider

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

func TestZhipuTeamQuotaRequest(t *testing.T) {
	for _, tc := range []struct{ org, project, wantOrg, wantProject, team string }{
		{"alpha", "beta", "org-alpha", "proj_beta", "2"},
		{" ORG-alpha ", "PROJ_beta", "org-alpha", "proj_beta", "2"},
		{"org-alpha", "proj_", "org-alpha", "", "2"},
		{"", "ignored", "", "", ""},
		{"org-", "ignored", "", "", ""},
	} {
		t.Run(tc.org, func(t *testing.T) {
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("{}"))}}
			svc := NewCNProviderQuotaService(nil, nil, upstream, &config.Config{})
			account := &domain.Account{ID: 17, Platform: domain.PlatformZhipu, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
				"account_mode": domain.AccountModeCoding, "api_key": "fixture", "zhipu_organization": tc.org, "zhipu_project": tc.project,
			}}
			_, err := svc.queryUsageForAccount(t.Context(), account)
			require.NoError(t, err)
			req := upstream.LastReq
			require.NotNil(t, req)
			require.Equal(t, tc.team, req.URL.Query().Get("type"))
			require.Equal(t, tc.wantOrg, req.Header.Get("bigmodel-organization"))
			require.Equal(t, tc.wantProject, req.Header.Get("bigmodel-project"))
			require.Equal(t, tc.org, account.Credentials["zhipu_organization"])
			require.Equal(t, tc.project, account.Credentials["zhipu_project"])
		})
	}
}
