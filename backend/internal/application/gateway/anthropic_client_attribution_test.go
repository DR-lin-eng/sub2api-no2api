//go:build unit

package gateway

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAnthropicThirdPartyAttribution(t *testing.T) {
	const ua = "claude-cli/2.9.0 (external, claude-desktop-3p)"
	body := []byte(`{"model":"claude-sonnet-4-5","system":[{"type":"text","text":"x-anthropic-billing-header: cc_entrypoint=claude-desktop-3p;"}],"messages":[{"role":"user","content":"hello"}]}`)
	account := &domain.Account{Type: domain.AccountTypeOAuth, Platform: domain.PlatformAnthropic}
	svc := &GatewayService{cfg: &config.Config{}}
	for _, probe := range []bool{false, true} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		c.Request.Header.Set("User-Agent", ua)
		var req *http.Request
		var out []byte
		var err error
		if probe {
			req, out, err = svc.buildCountTokensRequest(t.Context(), c, account, body, "test", "oauth", "claude-sonnet-4-5", true)
		} else {
			req, out, err = svc.BuildUpstreamRequest(t.Context(), c, account, body, "test", "oauth", "claude-sonnet-4-5", false, true)
		}
		require.NoError(t, err)
		require.Equal(t, ua, req.Header.Get("User-Agent"))
		require.Contains(t, string(out), "cc_entrypoint=claude-desktop-3p")
	}
}
