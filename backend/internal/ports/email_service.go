package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// NotificationEmailSender is the template-delivery contract used by application consumers.
type NotificationEmailSender interface {
	Send(context.Context, domain.NotificationEmailSendInput) error
}

// EmailCache defines cache operations for email service
type EmailCache interface {
	GetVerificationCode(ctx context.Context, email string) (*domain.VerificationCodeData, error)
	SetVerificationCode(ctx context.Context, email string, data *domain.VerificationCodeData, ttl time.Duration) error
	DeleteVerificationCode(ctx context.Context, email string) error
	// VerifyVerificationCode validates, counts failures and consumes a matching code atomically.
	VerifyVerificationCode(ctx context.Context, email, code string, maxAttempts int) error

	// Notify email verification code methods
	GetNotifyVerifyCode(ctx context.Context, email string) (*domain.VerificationCodeData, error)
	SetNotifyVerifyCode(ctx context.Context, email string, data *domain.VerificationCodeData, ttl time.Duration) error
	DeleteNotifyVerifyCode(ctx context.Context, email string) error
	VerifyNotifyVerificationCode(ctx context.Context, email, code string, maxAttempts int) error

	// Password reset token methods
	GetPasswordResetToken(ctx context.Context, email string) (*domain.PasswordResetTokenData, error)
	SetPasswordResetToken(ctx context.Context, email string, data *domain.PasswordResetTokenData, ttl time.Duration) error
	DeletePasswordResetToken(ctx context.Context, email string) error
	// ConsumePasswordResetToken compares and deletes a hash or unexpired legacy token atomically.
	ConsumePasswordResetToken(ctx context.Context, email, token, tokenHash string) (bool, error)

	// Password reset email cooldown methods
	// Returns true if in cooldown period (email was sent recently)
	IsPasswordResetEmailInCooldown(ctx context.Context, email string) bool
	SetPasswordResetEmailCooldown(ctx context.Context, email string, ttl time.Duration) error

	// Notify code rate limiting per user
	IncrNotifyCodeUserRate(ctx context.Context, userID int64, window time.Duration) (int64, error)
	GetNotifyCodeUserRate(ctx context.Context, userID int64) (int64, error)
}
