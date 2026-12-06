//go:build unit

package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func headerKeysFold(h http.Header, name string) []string {
	var keys []string
	for k := range h {
		if strings.EqualFold(k, name) {
			keys = append(keys, k)
		}
	}
	return keys
}

// The count_tokens passthrough builder copies client headers under their wire casing
// (lowercase content-type / anthropic-version). It must look those up under the same
// key before filling in defaults, so the upstream request carries exactly one of each.
func TestCountTokensPassthroughSendsOneContentTypeAndVersion(t *testing.T) {
	tests := []struct {
		name        string
		clientSends bool
		wantType    string
		wantVersion string
	}{
		{"client sent both", true, "application/json; charset=utf-8", "2024-01-01"},
		{"client sent neither", false, "application/json", "2023-06-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil)
			if tt.clientSends {
				c.Request.Header.Set("Anthropic-Version", tt.wantVersion)
				c.Request.Header.Set("Content-Type", tt.wantType)
			}
			account := &domain.Account{
				ID:          1,
				Platform:    domain.PlatformAnthropic,
				Type:        domain.AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "test-key"},
				Status:      domain.StatusActive,
				Schedulable: true,
			}
			svc := &GatewayService{cfg: &config.Config{}}
			body := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}]}`)

			req, err := svc.buildCountTokensRequestAnthropicAPIKeyPassthrough(context.Background(), c, account, body, "test-key")
			require.NoError(t, err)

			require.Equal(t, []string{"content-type"}, headerKeysFold(req.Header, "content-type"))
			require.Equal(t, []string{tt.wantType}, req.Header["content-type"])
			require.Equal(t, []string{"anthropic-version"}, headerKeysFold(req.Header, "anthropic-version"))
			require.Equal(t, []string{tt.wantVersion}, req.Header["anthropic-version"])
		})
	}
}

// The Claude mimic debug line must report headers stored under their wire casing.
func TestBuildClaudeMimicDebugLineReadsRawCasedHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://upstream.example/v1/messages", nil)
	clientidentity.SetHeaderRaw(req.Header, "anthropic-version", "2023-06-01")
	clientidentity.SetHeaderRaw(req.Header, "anthropic-beta", "beta-a")
	clientidentity.SetHeaderRaw(req.Header, "content-type", "application/json")
	clientidentity.SetHeaderRaw(req.Header, "x-app", "cli")
	clientidentity.SetHeaderRaw(req.Header, "X-Stainless-OS", "Linux")

	line := buildClaudeMimicDebugLine(req, []byte(`{}`), nil, "oauth", true)

	require.Contains(t, line, `anthropic-version="2023-06-01"`)
	require.Contains(t, line, `anthropic-beta="beta-a"`)
	require.Contains(t, line, `content-type="application/json"`)
	require.Contains(t, line, `x-app="cli"`)
	require.Contains(t, line, `x-stainless-os="Linux"`)
}
