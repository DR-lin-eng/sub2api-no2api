//go:build unit || benchmark || schedulerfixture

package service

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

type openaiOAuthClientRefreshStub struct {
	refreshCalls    int32
	refreshResponse *openai.TokenResponse
}

func (s *openaiOAuthClientRefreshStub) ExchangeCode(ctx context.Context, code, codeVerifier, redirectURI, proxyURL, clientID string) (*openai.TokenResponse, error) {
	return nil, errors.New("not implemented")
}

func (s *openaiOAuthClientRefreshStub) RefreshToken(ctx context.Context, refreshToken, proxyURL string) (*openai.TokenResponse, error) {
	atomic.AddInt32(&s.refreshCalls, 1)
	return nil, errors.New("not implemented")
}

func (s *openaiOAuthClientRefreshStub) RefreshTokenWithClientID(ctx context.Context, refreshToken, proxyURL string, clientID string) (*openai.TokenResponse, error) {
	atomic.AddInt32(&s.refreshCalls, 1)
	if s.refreshResponse != nil {
		return s.refreshResponse, nil
	}
	return nil, errors.New("not implemented")
}
