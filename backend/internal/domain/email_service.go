package domain

import (
	"time"
)

// VerificationCodeData represents verification code data
type VerificationCodeData struct {
	Code      string
	Attempts  int
	CreatedAt time.Time
	ExpiresAt time.Time // absolute expiry; used to preserve remaining TTL when updating attempts
}

// PasswordResetTokenData represents password reset token data
type PasswordResetTokenData struct {
	// New values are prefixed SHA-256 digests; unprefixed values are legacy tokens.
	Token     string
	CreatedAt time.Time
}
