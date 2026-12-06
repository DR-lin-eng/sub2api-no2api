package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type AliyunCaptchaVerifier interface {
	VerifyCaptcha(context.Context, domain.AliyunCaptchaCredentials, string) (*domain.AliyunCaptchaVerifyResult, error)
}
