package handler

import (
	"context"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
)

func firstHumanVerificationToken(captchaToken, turnstileToken string) string {
	if token := strings.TrimSpace(captchaToken); token != "" {
		return token
	}
	return strings.TrimSpace(turnstileToken)
}

func humanVerificationProof(captchaToken, turnstileToken, tencentTicket, tencentRandstr string) identity.HumanVerificationProof {
	return identity.HumanVerificationProof{
		Token:          firstHumanVerificationToken(captchaToken, turnstileToken),
		TencentTicket:  strings.TrimSpace(tencentTicket),
		TencentRandstr: strings.TrimSpace(tencentRandstr),
	}
}

// verifyActionCaptcha keeps partial dependency graphs compatible while failing
// closed when a popup captcha provider is selected without its verifier.
func verifyActionCaptcha(
	ctx context.Context,
	authService *identity.AuthService,
	settingService *appsettings.SettingService,
	proof identity.HumanVerificationProof,
	remoteIP string,
) error {
	if authService != nil {
		return authService.VerifyActionCaptchaIfEnabled(ctx, proof, remoteIP)
	}
	if settingService == nil {
		return nil
	}

	config, err := settingService.GetHumanVerificationConfig(ctx)
	if err != nil {
		return identity.ErrHumanVerificationUnavailable
	}
	switch config.Provider {
	case appsettings.HumanVerificationProviderTencent:
		return identity.ErrTencentCaptchaNotConfigured
	case appsettings.HumanVerificationProviderAliyun:
		return identity.ErrAliyunCaptchaNotConfigured
	case appsettings.HumanVerificationProviderInvalid:
		return identity.ErrHumanVerificationConflict
	default:
		return nil
	}
}
