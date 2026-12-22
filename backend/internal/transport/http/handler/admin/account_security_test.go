package admin

import (
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRejectDelegatedAccountEndpointChange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set(string(middleware.ContextKeyUserRole), "accounts_staff")
	account := &service.Account{Credentials: map[string]any{"base_url": "https://approved.example/v1"}}

	require.False(t, rejectDelegatedAccountEndpointChange(c, account, map[string]any{"base_url": "https://approved.example/v1"}, nil))
	require.True(t, rejectDelegatedAccountEndpointChange(c, account, map[string]any{"base_url": "https://attacker.example/v1"}, nil))
	require.Equal(t, 403, recorder.Code)
}

func TestRejectDelegatedAccountCustomRelayChange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set(string(middleware.ContextKeyUserRole), "accounts_staff")
	account := &service.Account{Extra: map[string]any{
		"custom_base_url_enabled": true,
		"custom_base_url":         "https://approved.example/backend-api/codex",
	}}

	require.True(t, rejectDelegatedAccountEndpointChange(c, account, nil, map[string]any{
		"custom_base_url_enabled": true,
		"custom_base_url":         "https://attacker.example/backend-api/codex",
	}))
	require.Equal(t, 403, recorder.Code)
}

func TestSeedanceDelegatedUpdateKeepsOriginalProtocol(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set(string(middleware.ContextKeyUserRole), "accounts_staff")
	account := &service.Account{Platform: service.PlatformMultimodal, Credentials: map[string]any{"media_protocol": "ark"}}
	require.False(t, rejectDelegatedAccountEndpointChange(c, account, map[string]any{"media_protocol": "ark"}, nil))
	require.True(t, rejectDelegatedAccountEndpointChange(c, account, map[string]any{"media_protocol": "relay"}, nil))
	require.Equal(t, 403, recorder.Code)
}
