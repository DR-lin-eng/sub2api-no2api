package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// TurnstileVerifier 验证 Turnstile token 的接口
type TurnstileVerifier interface {
	VerifyToken(ctx context.Context, secretKey, token, remoteIP string) (*domain.TurnstileVerifyResponse, error)
}

// RecaptchaVerifier 验证 Google reCAPTCHA token 的接口。
type RecaptchaVerifier interface {
	VerifyToken(ctx context.Context, secretKey, token, remoteIP string) (*domain.RecaptchaVerifyResponse, error)
}

// CapVerifier 验证 Cap token 的接口。
type CapVerifier interface {
	VerifyToken(ctx context.Context, apiEndpoint, secretKey, token string) (*domain.CapVerifyResponse, error)
}

type TencentCaptchaVerifier interface {
	VerifyTicket(context.Context, domain.TencentCaptchaCredentials, domain.TencentCaptchaProof, string) (*domain.TencentCaptchaVerifyResponse, error)
}
