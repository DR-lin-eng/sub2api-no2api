package domain

import (
	"time"
)

type MCPOAuthGrant struct {
	ID           string     `json:"id"`
	ClientID     string     `json:"client_id"`
	ClientName   string     `json:"client_name"`
	Scope        string     `json:"scope"`
	ReadOnly     bool       `json:"read_only"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	LastUsedAt   *time.Time `json:"last_used_at"`
	RevokedAt    *time.Time `json:"revoked_at"`
	Invalidated  bool       `json:"invalidated"`
	UserID       int64      `json:"-"`
	TokenVersion int64      `json:"-"`
	Resource     string     `json:"-"`
}

// Authorization codes and credentials contain digests only; bearer secrets are
// returned directly to the client and never reach persistence.
type MCPOAuthCode struct {
	Hash, GrantID, ClientID, RedirectURI, Resource, CodeChallenge string
	ExpiresAt                                                     time.Time
	ConsumedAt                                                    *time.Time
}

type MCPOAuthCredential struct {
	Hash, GrantID, Kind string
	ExpiresAt           time.Time
	UsedAt              *time.Time
}
