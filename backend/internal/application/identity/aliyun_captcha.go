package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
)

var (
	ErrAliyunCaptchaVerificationFailed = infraerrors.BadRequest("ALIYUN_CAPTCHA_VERIFICATION_FAILED", "aliyun captcha verification failed")
	ErrAliyunCaptchaNotConfigured      = infraerrors.ServiceUnavailable("ALIYUN_CAPTCHA_NOT_CONFIGURED", "aliyun captcha not configured")
	ErrAliyunCaptchaInvalidCredentials = infraerrors.BadRequest("ALIYUN_CAPTCHA_INVALID_CREDENTIALS", "invalid aliyun captcha credentials")
)

type AliyunCaptchaAPIError struct {
	Code      string
	Message   string
	RequestID string
}

func (e *AliyunCaptchaAPIError) Error() string {
	return fmt.Sprintf("aliyun captcha API error: %s", e.Code)
}

func aliyunCaptchaEndpoint(region string) string {
	if appsettings.NormalizeAliyunCaptchaRegion(region) == appsettings.AliyunCaptchaRegionSGP {
		return appsettings.AliyunCaptchaEndpointSGP
	}
	return appsettings.AliyunCaptchaEndpointCN
}

func parseAliyunCaptchaCredentials(config domain.AliyunCaptchaConfig) (domain.AliyunCaptchaCredentials, bool) {
	credentials := domain.AliyunCaptchaCredentials{
		AccessKeyID:     strings.TrimSpace(config.AccessKeyID),
		AccessKeySecret: strings.TrimSpace(config.AccessKeySecret),
		SceneID:         strings.TrimSpace(config.SceneID),
		Endpoint:        aliyunCaptchaEndpoint(config.Region),
	}
	if credentials.AccessKeyID == "" || credentials.AccessKeySecret == "" || credentials.SceneID == "" {
		return domain.AliyunCaptchaCredentials{}, false
	}
	return credentials, true
}

func (s *TurnstileService) verifyAliyun(ctx context.Context, config domain.AliyunCaptchaConfig, token string) error {
	credentials, ok := parseAliyunCaptchaCredentials(config)
	if !ok || s.aliyunVerifier == nil {
		return ErrAliyunCaptchaNotConfigured
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return ErrAliyunCaptchaVerificationFailed
	}
	result, err := s.aliyunVerifier.VerifyCaptcha(ctx, credentials, token)
	if err != nil {
		logger.LegacyPrintf("service.aliyun_captcha", "%s", "[AliyunCaptcha] verification request failed")
		return fmt.Errorf("%w: verifier request failed", ErrAliyunCaptchaVerificationFailed)
	}
	if result == nil || !result.VerifyResult {
		if result != nil {
			logger.LegacyPrintf("service.aliyun_captcha", "[AliyunCaptcha] rejected code=%s request_id=%s", result.VerifyCode, result.RequestID)
		}
		return ErrAliyunCaptchaVerificationFailed
	}
	return nil
}

func (s *TurnstileService) ValidateAliyunCaptchaConfiguration(ctx context.Context, config domain.AliyunCaptchaConfig) error {
	credentials, ok := parseAliyunCaptchaCredentials(config)
	if !ok || s == nil || s.aliyunVerifier == nil {
		return ErrAliyunCaptchaNotConfigured
	}
	_, err := s.aliyunVerifier.VerifyCaptcha(ctx, credentials, appsettings.AliyunCredentialTestParameter)
	if err == nil {
		return nil
	}
	var apiErr *AliyunCaptchaAPIError
	if !errors.As(err, &apiErr) {
		return fmt.Errorf("validate aliyun captcha configuration: %w", err)
	}
	switch strings.TrimSpace(apiErr.Code) {
	case "InvalidAccessKeyId.NotFound", "InvalidAccessKeyId.Inactive", "SignatureDoesNotMatch",
		"Forbidden.AccessKeyDisabled", "IncompleteSignature", "InvalidSecurityToken.Expired":
		return ErrAliyunCaptchaInvalidCredentials
	default:
		return infraerrors.BadRequest("ALIYUN_CAPTCHA_CONFIGURATION_INVALID", "aliyun captcha configuration validation failed")
	}
}
