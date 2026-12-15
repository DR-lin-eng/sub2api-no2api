package repository

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

func (s *openaiOAuthService) ExchangeSIWCCode(ctx context.Context, code, codeVerifier, redirectURI, proxyURL, clientID string) (*openai.TokenResponse, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID},
		"code": {code}, "code_verifier": {codeVerifier}, "redirect_uri": {redirectURI},
		"resource": {openai.SIWCResource},
	}
	return s.requestSIWCToken(ctx, form, proxyURL, true)
}

func (s *openaiOAuthService) RefreshSIWCToken(ctx context.Context, refreshToken, proxyURL, clientID string) (*openai.TokenResponse, error) {
	form := url.Values{
		"grant_type": {"refresh_token"}, "client_id": {clientID},
		"refresh_token": {refreshToken}, "resource": {openai.SIWCResource},
	}
	return s.requestSIWCToken(ctx, form, proxyURL, false)
}

func (s *openaiOAuthService) requestSIWCToken(ctx context.Context, form url.Values, proxyURL string, requireIDToken bool) (*openai.TokenResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	clientID := strings.TrimSpace(form.Get("client_id"))
	if clientID == "" || clientID == openai.SIWCDynamicClientID {
		return nil, infraerrors.BadRequest("OPENAI_SIWC_CLIENT_ID_REQUIRED", "SIWC requires the issued client_id")
	}
	client, err := createOpenAIReqClientForContext(ctx, proxyURL)
	if err != nil {
		return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_OAUTH_CLIENT_INIT_FAILED", "create OpenAI OAuth HTTP client failed")
	}
	endpoint := s.siwcTokenURL
	if endpoint == "" {
		endpoint = openai.SIWCTokenURL
	}
	var token openai.TokenResponse
	resp, err := client.R().SetContext(ctx).
		SetHeader("User-Agent", openai.SIWCAgentNameHint).
		SetHeader("Accept", "application/json").
		SetFormDataFromValues(form).SetSuccessResult(&token).Post(endpoint)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if shouldReturnOpenAINoProxyHint(ctx, proxyURL, err) {
			return nil, newOpenAINoProxyHintError(err)
		}
		return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_OAUTH_REQUEST_FAILED", "SIWC token request failed")
	}
	if !resp.IsSuccessState() {
		return nil, gatewayprotocol.OpenAIAuthenticatedError(http.StatusBadGateway, "OPENAI_SIWC_TOKEN_FAILED", "SIWC token request failed", resp.StatusCode, resp.Header, resp.Bytes())
	}
	if err := openai.ValidateSIWCTokenResponse(&token, requireIDToken); err != nil {
		return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_SIWC_GRANT_INVALID", err.Error())
	}
	return &token, nil
}
