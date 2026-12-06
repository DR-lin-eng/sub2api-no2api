package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type MCPOAuthRepository interface {
	// ClientIDKey returns the persistent key that signs stateless client IDs.
	ClientIDKey(context.Context) ([]byte, error)
	CreateAuthorization(context.Context, *domain.MCPOAuthGrant, *domain.MCPOAuthCode, int) error
	GetCode(context.Context, string) (*domain.MCPOAuthCode, error)
	GetCredential(context.Context, string) (*domain.MCPOAuthCredential, error)
	GetGrant(context.Context, string) (*domain.MCPOAuthGrant, error)
	// ExchangeCode and RotateRefresh atomically consume and issue credentials.
	// Replays revoke the entire grant and COMMIT that revocation before erroring.
	ExchangeCode(context.Context, string, string, time.Time, *domain.MCPOAuthCredential, *domain.MCPOAuthCredential) error
	RotateRefresh(context.Context, string, string, time.Time, *domain.MCPOAuthCredential, *domain.MCPOAuthCredential) error
	TouchGrant(context.Context, string, time.Time) error
	ListGrants(context.Context, int64) ([]*domain.MCPOAuthGrant, error)
	RevokeGrant(context.Context, int64, string, time.Time) error
	RevokeUserGrants(context.Context, int64, time.Time) error
}
