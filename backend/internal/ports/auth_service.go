package ports

import (
	"context"
)

type TotpEmailVerifier interface {
	VerifyCode(ctx context.Context, email string, code string) error
}
