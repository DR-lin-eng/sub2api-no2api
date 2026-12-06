package gateway

import (
	"net/http"
	"testing"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestExtractUpstreamErrorCode_TokenExpiredEnvelope(t *testing.T) {
	body := []byte(`{
  "detail": {"code": "token_expired", "message": "Your authentication token has expired."},
  "error": {"code": "token_expired", "message": "Your authentication token has expired.", "param": null, "type": "invalid_request_error"},
  "status": 401
}`)

	require.Equal(t, "token_expired", gatewayprotocol.ExtractUpstreamErrorCode(body))
}

func TestIsOpenAIWSDialTokenExpired(t *testing.T) {
	err := &openaiws.OpenAIWSDialError{
		StatusCode:   http.StatusUnauthorized,
		ResponseBody: []byte(`{"error":{"code":"token_expired"}}`),
	}

	require.True(t, openaiws.IsOpenAIWSDialTokenExpired(err))
	require.False(t, openaiws.IsOpenAIWSDialTokenExpired(&openaiws.OpenAIWSDialError{
		StatusCode:   http.StatusUnauthorized,
		ResponseBody: []byte(`{"error":{"code":"token_revoked"}}`),
	}))
}

func TestIsOpenAIWSTokenExpiredEvent(t *testing.T) {
	require.True(t, openaiws.IsOpenAIWSTokenExpiredEvent([]byte(`{"type":"error","error":{"code":"token_expired"}}`)))
	require.False(t, openaiws.IsOpenAIWSTokenExpiredEvent([]byte(`{"type":"error","error":{"code":"token_revoked"}}`)))
}

func TestShouldRefreshOpenAIOAuth401_TeamGenericUnauthorizedIsRecoverable(t *testing.T) {
	account := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token":  "old-access-token",
			"refresh_token": "refresh-token",
		},
	}

	require.True(t, shouldRefreshOpenAIOAuth401(account, http.StatusUnauthorized, []byte(`{"detail":"Unauthorized"}`)))
	require.True(t, shouldRefreshOpenAIOAuth401(account, http.StatusUnauthorized, []byte(`{"error":{"code":"token_expired"}}`)))
	require.False(t, shouldRefreshOpenAIOAuth401(account, http.StatusUnauthorized, []byte(`{"error":{"code":"token_revoked"}}`)))
	require.False(t, shouldRefreshOpenAIOAuth401(account, http.StatusUnauthorized, []byte(`{"error":{"code":"invalid_api_key"}}`)))
	require.False(t, shouldRefreshOpenAIOAuth401(account, http.StatusBadRequest, []byte(`{"detail":"Unauthorized"}`)))

	account.Credentials["auth_mode"] = domain.OpenAIAuthModePersonalAccessToken
	require.False(t, shouldRefreshOpenAIOAuth401(account, http.StatusUnauthorized, []byte(`{"detail":"Unauthorized"}`)))
}

func TestIsOpenAIWSTokenAuthRecoveryCandidate_OnlyAuthErrors(t *testing.T) {
	account := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"refresh_token": "refresh-token",
		},
	}

	require.True(t, isOpenAIWSTokenAuthRecoveryCandidate([]byte(`{"type":"error","error":{"code":"token_expired"}}`), account))
	require.True(t, isOpenAIWSTokenAuthRecoveryCandidate([]byte(`{"type":"error","error":{"message":"Unauthorized"}}`), account))
	require.False(t, isOpenAIWSTokenAuthRecoveryCandidate([]byte(`{"type":"error","error":{"code":"server_error","message":"try again"}}`), account))
}
