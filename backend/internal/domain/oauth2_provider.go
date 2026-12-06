package domain

import (
	"time"
)

type OAuth2AuthorizationCodeData struct {
	ClientID            string    `json:"client_id"`
	UserID              int64     `json:"user_id"`
	RedirectURI         string    `json:"redirect_uri"`
	Scopes              []string  `json:"scopes"`
	CodeChallenge       string    `json:"code_challenge"`
	CodeChallengeMethod string    `json:"code_challenge_method"`
	TokenVersion        int64     `json:"token_version"`
	IssuedAt            time.Time `json:"issued_at"`
}

type OAuth2AccessTokenData struct {
	ClientID     string    `json:"client_id"`
	UserID       int64     `json:"user_id"`
	Scopes       []string  `json:"scopes"`
	Issuer       string    `json:"issuer"`
	TokenVersion int64     `json:"token_version"`
	ExpiresAt    time.Time `json:"expires_at"`
}
