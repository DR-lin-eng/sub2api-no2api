package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBuildUpstreamRequestPreservesConfiguredTUIAccountIdentity(t *testing.T) {
	clientidentity.SetCodexIdentityEnforcementEnabled(true)
	t.Cleanup(func() { clientidentity.SetCodexIdentityEnforcementEnabled(true) })

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Request.Header.Set("originator", "codex-tui")
	account := &domain.Account{
		ID:       44,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token":       "token",
			"chatgpt_account_id": "account",
			"user_agent":         "codex-tui/0.146.0 (Mac OS X 14.0; arm64) iTerm (codex-tui; 0.146.0)",
		},
	}

	req, err := (&OpenAIGatewayService{}).buildUpstreamRequest(
		context.Background(), c, account,
		[]byte(`{"model":"gpt-5.5","stream":true,"input":[]}`),
		"token", true, "", true,
	)
	require.NoError(t, err)
	require.Equal(t, "codex-tui", req.Header.Get("originator"))
	require.Equal(t, account.GetOpenAIUserAgent(), req.Header.Get("user-agent"))
}
