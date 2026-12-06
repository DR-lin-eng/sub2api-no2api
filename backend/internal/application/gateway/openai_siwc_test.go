package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/stretchr/testify/require"
)

type siwcOAuthClientStub struct {
	openaiOAuthClientStateStub
	exchangeCalls, refreshCalls                      int
	code, verifier, redirect, clientID, refreshToken string
	token                                            *openai.TokenResponse
}

func (s *siwcOAuthClientStub) ExchangeSIWCCode(_ context.Context, code, verifier, redirect, _ string, clientID string) (*openai.TokenResponse, error) {
	s.exchangeCalls++
	s.code, s.verifier, s.redirect, s.clientID = code, verifier, redirect, clientID
	return s.token, nil
}

func (s *siwcOAuthClientStub) RefreshSIWCToken(_ context.Context, refreshToken, _ string, clientID string) (*openai.TokenResponse, error) {
	s.refreshCalls++
	s.refreshToken, s.clientID = refreshToken, clientID
	return s.token, nil
}

func siwcTestIDToken(t *testing.T, nonce string) string {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"aud": "oaiapp_issued", "nonce": nonce, "email": "siwc@example.com", "exp": time.Now().Add(time.Hour).Unix(),
		"https://api.openai.com/auth": map[string]any{"chatgpt_account_id": "acct-siwc", "chatgpt_user_id": "user-siwc", "chatgpt_plan_type": "plus"},
	})
	require.NoError(t, err)
	return "e30." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
}

func TestSIWCCallbackRejectsInvalidGrantsBeforeUpstream(t *testing.T) {
	session := &openai.OAuthSession{State: "expected", RedirectURI: openai.SIWCRedirectURI}
	valid := openai.SIWCRedirectURI + "?code=code&state=expected&client_id=oaiapp_issued"
	for _, callback := range []string{
		strings.Replace(valid, "127.0.0.1", "evil.example", 1),
		strings.Replace(valid, "state=expected", "state=other", 1),
		valid + "&client_id=other",
		valid + "&code=other",
		valid + "#fragment",
		strings.Replace(valid, "client_id=oaiapp_issued", "client_id=dynamic_agent_client", 1),
		strings.Replace(valid, "&client_id=oaiapp_issued", "", 1),
	} {
		t.Run(callback, func(t *testing.T) {
			_, _, err := openaiupstream.ParseSIWCCallback(&openaiupstream.OpenAIExchangeCodeInput{Code: callback, State: session.State}, session)
			require.Error(t, err)
		})
	}
	_, _, err := openaiupstream.ParseSIWCCallback(&openaiupstream.OpenAIExchangeCodeInput{Code: "code", State: "expected"}, session)
	require.Error(t, err)
	_, _, err = openaiupstream.ParseSIWCCallback(&openaiupstream.OpenAIExchangeCodeInput{Code: valid, State: "expected", ClientID: "different"}, session)
	require.Error(t, err)
}

func TestSIWCRefreshRehydratesPrincipalFromRotatedAccessToken(t *testing.T) {
	client := &siwcOAuthClientStub{token: &openai.TokenResponse{
		AccessToken: siwcTestIDToken(t, "unused-on-refresh"), RefreshToken: "rotated-rt", ExpiresIn: 3600, Scope: openai.SIWCScope,
	}}
	svc := openaiupstream.NewOpenAIOAuthService(nil, client)
	defer svc.Stop()
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{
		"auth_mode": "siwc", "refresh_token": "old-rt", "client_id": "oaiapp_issued", "chatgpt_account_id": "stale-account",
	}}
	info, err := svc.RefreshAccountToken(context.Background(), account)
	require.NoError(t, err)
	require.Empty(t, info.IDToken)
	require.Equal(t, "acct-siwc", info.ChatGPTAccountID)
	require.Equal(t, "user-siwc", info.ChatGPTUserID)
	require.Equal(t, "plus", info.PlanType)
}
