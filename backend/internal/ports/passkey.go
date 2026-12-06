package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/go-webauthn/webauthn/webauthn"
)

type PasskeyRepository interface {
	EnsureUserHandle(ctx context.Context, userID int64, candidate []byte) ([]byte, error)
	GetUserHandle(ctx context.Context, userID int64) ([]byte, error)
	GetByCredentialID(ctx context.Context, credentialID []byte) (*domain.PasskeyCredentialRecord, error)
	ListByUserID(ctx context.Context, userID int64) ([]domain.PasskeyCredentialRecord, error)
	Create(ctx context.Context, record *domain.PasskeyCredentialRecord) (*domain.PasskeyCredentialRecord, error)
	UpdateCredential(ctx context.Context, userID int64, credential *webauthn.Credential, usedAt time.Time) error
	Rename(ctx context.Context, userID, credentialID int64, name string) error
	Delete(ctx context.Context, userID, credentialID int64) error
}

type PasskeySessionStore interface {
	Store(ctx context.Context, session *domain.PasskeySession, ttl time.Duration) (string, error)
	Consume(ctx context.Context, token string) (*domain.PasskeySession, error)
}
