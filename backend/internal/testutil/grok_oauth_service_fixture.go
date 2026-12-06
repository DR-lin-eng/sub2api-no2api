package testutil

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
)

type GrokOAuthClientStub struct {
	RefreshResponse *xai.TokenResponse `json:"-" yaml:"-"`
	SsoResponse     *xai.TokenResponse `json:"-" yaml:"-"`
	ExchangeCalls   int                `json:"-" yaml:"-"`
}

func (s *GrokOAuthClientStub) ExchangeCode(context.Context, string, string, string, string, string) (*xai.TokenResponse, error) {
	s.ExchangeCalls++
	return &xai.TokenResponse{}, nil
}

func (s *GrokOAuthClientStub) RefreshToken(context.Context, string, string, string) (*xai.TokenResponse, error) {
	return s.RefreshResponse, nil
}

func (s *GrokOAuthClientStub) ConvertSSOToBuild(context.Context, string, string) (*xai.TokenResponse, error) {
	return s.SsoResponse, nil
}
