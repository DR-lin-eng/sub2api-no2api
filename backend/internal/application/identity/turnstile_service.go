package identity

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

var (
	ErrTurnstileVerificationFailed      = infraerrors.BadRequest("TURNSTILE_VERIFICATION_FAILED", "turnstile verification failed")
	ErrTurnstileNotConfigured           = infraerrors.ServiceUnavailable("TURNSTILE_NOT_CONFIGURED", "turnstile not configured")
	ErrTurnstileInvalidSecretKey        = infraerrors.BadRequest("TURNSTILE_INVALID_SECRET_KEY", "invalid turnstile secret key")
	ErrRecaptchaVerificationFailed      = infraerrors.BadRequest("RECAPTCHA_VERIFICATION_FAILED", "reCAPTCHA verification failed")
	ErrRecaptchaNotConfigured           = infraerrors.ServiceUnavailable("RECAPTCHA_NOT_CONFIGURED", "reCAPTCHA not configured")
	ErrRecaptchaInvalidSecretKey        = infraerrors.BadRequest("RECAPTCHA_INVALID_SECRET_KEY", "invalid reCAPTCHA secret key")
	ErrCapVerificationFailed            = infraerrors.BadRequest("CAP_VERIFICATION_FAILED", "Cap verification failed")
	ErrCapNotConfigured                 = infraerrors.ServiceUnavailable("CAP_NOT_CONFIGURED", "Cap not configured")
	ErrCapInvalidSecretKey              = infraerrors.BadRequest("CAP_INVALID_SECRET_KEY", "invalid Cap site key or secret")
	ErrTencentCaptchaVerificationFailed = infraerrors.BadRequest("TENCENT_CAPTCHA_VERIFICATION_FAILED", "tencent captcha verification failed")
	ErrTencentCaptchaNotConfigured      = infraerrors.ServiceUnavailable("TENCENT_CAPTCHA_NOT_CONFIGURED", "tencent captcha not configured")
	ErrHumanVerificationConflict        = infraerrors.ServiceUnavailable("HUMAN_VERIFICATION_CONFLICT", "multiple human verification providers are enabled")
	ErrHumanVerificationUnavailable     = infraerrors.ServiceUnavailable("HUMAN_VERIFICATION_UNAVAILABLE", "human verification is temporarily unavailable")
)

const (
	TencentCaptchaEndpointCN   = "https://captcha.tencentcloudapi.com"
	TencentCaptchaEndpointINTL = "https://captcha.intl.tencentcloudapi.com"
)

func tencentCaptchaEndpoint(region string) string {
	if appsettings.NormalizeTencentCaptchaRegion(region) == appsettings.TencentCaptchaRegionINTL {
		return TencentCaptchaEndpointINTL
	}
	return TencentCaptchaEndpointCN
}

// HumanVerificationProof keeps the legacy one-token providers and Tencent's
// two-field proof in one transport-independent value.
type HumanVerificationProof struct {
	Token          string
	TencentTicket  string
	TencentRandstr string
}

// TurnstileService Turnstile 验证服务
type TurnstileService struct {
	settingService    HumanVerificationSettingsReader
	verifier          ports.TurnstileVerifier
	recaptchaVerifier ports.RecaptchaVerifier
	capVerifier       ports.CapVerifier
	tencentVerifier   ports.TencentCaptchaVerifier
	aliyunVerifier    ports.AliyunCaptchaVerifier
}

// NewTurnstileService 创建 Turnstile 服务实例
func NewTurnstileService(settingService HumanVerificationSettingsReader, verifier ports.TurnstileVerifier) *TurnstileService {
	return &TurnstileService{
		settingService: nilcontract.Normalize(settingService),
		verifier:       verifier,
	}
}

// NewHumanVerificationService 创建支持全部外部渠道的人机验证服务。
// 返回旧类型名以保持现有依赖注入和内部调用兼容。
func NewHumanVerificationService(settingService HumanVerificationSettingsReader, turnstileVerifier ports.TurnstileVerifier, recaptchaVerifier ports.RecaptchaVerifier, capVerifier ports.CapVerifier, tencentVerifier ports.TencentCaptchaVerifier) *TurnstileService {
	return &TurnstileService{
		settingService:    nilcontract.Normalize(settingService),
		verifier:          turnstileVerifier,
		recaptchaVerifier: recaptchaVerifier,
		capVerifier:       capVerifier,
		tencentVerifier:   tencentVerifier,
	}
}

// NewHumanVerificationServiceWithAliyun is the production DI entrypoint. The
// legacy constructor remains available to focused tests and partial graphs.
func NewHumanVerificationServiceWithAliyun(settingService HumanVerificationSettingsReader, turnstileVerifier ports.TurnstileVerifier, recaptchaVerifier ports.RecaptchaVerifier, capVerifier ports.CapVerifier, tencentVerifier ports.TencentCaptchaVerifier, aliyunVerifier ports.AliyunCaptchaVerifier) *TurnstileService {
	service := NewHumanVerificationService(settingService, turnstileVerifier, recaptchaVerifier, capVerifier, tencentVerifier)
	service.aliyunVerifier = aliyunVerifier
	return service
}

// VerifyToken 验证 Turnstile token
func (s *TurnstileService) VerifyToken(ctx context.Context, token string, remoteIP string) error {
	return s.VerifyProof(ctx, HumanVerificationProof{Token: token}, remoteIP, false)
}

// VerifyProof verifies the configured provider from one immutable setting
// snapshot. requireProvider is used by release deployments where a provider is
// mandatory; local captcha still counts because middleware validates it first.
func (s *TurnstileService) VerifyProof(ctx context.Context, proof HumanVerificationProof, remoteIP string, requireProvider bool) error {
	if s == nil || s.settingService == nil {
		if requireProvider {
			return ErrHumanVerificationUnavailable
		}
		return nil
	}

	config, err := s.settingService.GetHumanVerificationConfig(ctx)
	if err != nil {
		return ErrHumanVerificationUnavailable
	}

	switch config.Provider {
	case appsettings.HumanVerificationProviderNone:
		if requireProvider {
			return ErrTurnstileNotConfigured
		}
		return nil
	case appsettings.HumanVerificationProviderLocal:
		return nil
	case appsettings.HumanVerificationProviderTurnstile:
		return s.verifyTurnstile(ctx, config.TurnstileSecretKey, proof.Token, remoteIP)
	case appsettings.HumanVerificationProviderRecaptcha:
		return s.verifyRecaptcha(ctx, config.RecaptchaSecretKey, proof.Token, remoteIP)
	case appsettings.HumanVerificationProviderCap:
		return s.verifyCap(ctx, config.CapAPIEndpoint, config.CapSecretKey, proof.Token)
	case appsettings.HumanVerificationProviderTencent:
		return s.verifyTencent(ctx, config.Tencent, domain.TencentCaptchaProof{
			Ticket:  proof.TencentTicket,
			Randstr: proof.TencentRandstr,
		}, remoteIP)
	case appsettings.HumanVerificationProviderAliyun:
		return s.verifyAliyun(ctx, config.Aliyun, proof.Token)
	default:
		return ErrHumanVerificationConflict
	}
}

// VerifyTencentIfEnabled protects new OAuth/passkey action entry points without
// broadening the existing coverage of other providers.
func (s *TurnstileService) VerifyTencentIfEnabled(ctx context.Context, proof HumanVerificationProof, remoteIP string) error {
	return s.VerifyActionCaptchaIfEnabled(ctx, proof, remoteIP)
}

// VerifyActionCaptchaIfEnabled protects OAuth/passkey action entry points for
// popup providers without broadening legacy Turnstile/reCAPTCHA/CAP coverage.
func (s *TurnstileService) VerifyActionCaptchaIfEnabled(ctx context.Context, proof HumanVerificationProof, remoteIP string) error {
	if s == nil || s.settingService == nil {
		return ErrHumanVerificationUnavailable
	}
	config, err := s.settingService.GetHumanVerificationConfig(ctx)
	if err != nil {
		return ErrHumanVerificationUnavailable
	}
	if config.Provider == appsettings.HumanVerificationProviderInvalid {
		return ErrHumanVerificationConflict
	}
	switch config.Provider {
	case appsettings.HumanVerificationProviderTencent:
		return s.verifyTencent(ctx, config.Tencent, domain.TencentCaptchaProof{
			Ticket:  proof.TencentTicket,
			Randstr: proof.TencentRandstr,
		}, remoteIP)
	case appsettings.HumanVerificationProviderAliyun:
		return s.verifyAliyun(ctx, config.Aliyun, proof.Token)
	default:
		return nil
	}
}

func (s *TurnstileService) verifyTurnstile(ctx context.Context, secretKey, token string, remoteIP string) error {
	if s.verifier == nil {
		return ErrTurnstileNotConfigured
	}

	if secretKey == "" {
		logger.LegacyPrintf("service.turnstile", "%s", "[Turnstile] Secret key not configured")
		return ErrTurnstileNotConfigured
	}

	// 如果 token 为空，返回错误
	if token == "" {
		logger.LegacyPrintf("service.turnstile", "%s", "[Turnstile] Token is empty")
		return ErrTurnstileVerificationFailed
	}

	logger.LegacyPrintf("service.turnstile", "[Turnstile] Verifying token for IP: %s", remoteIP)
	result, err := s.verifier.VerifyToken(ctx, secretKey, token, remoteIP)
	if err != nil {
		logger.LegacyPrintf("service.turnstile", "[Turnstile] Request failed: %v", err)
		return fmt.Errorf("send request: %w", err)
	}

	if result == nil {
		logger.LegacyPrintf("service.turnstile", "%s", "[Turnstile] Verification failed: empty response")
		return ErrTurnstileVerificationFailed
	}
	if !result.Success {
		logger.LegacyPrintf("service.turnstile", "[Turnstile] Verification failed, error codes: %v", result.ErrorCodes)
		return ErrTurnstileVerificationFailed
	}

	logger.LegacyPrintf("service.turnstile", "%s", "[Turnstile] Verification successful")
	return nil
}

func (s *TurnstileService) verifyRecaptcha(ctx context.Context, secretKey, token string, remoteIP string) error {
	if secretKey == "" || s.recaptchaVerifier == nil {
		return ErrRecaptchaNotConfigured
	}
	if strings.TrimSpace(token) == "" {
		return ErrRecaptchaVerificationFailed
	}
	result, err := s.recaptchaVerifier.VerifyToken(ctx, secretKey, token, remoteIP)
	if err != nil {
		return fmt.Errorf("verify reCAPTCHA token: %w", err)
	}
	if result == nil || !result.Success {
		return ErrRecaptchaVerificationFailed
	}
	return nil
}

func (s *TurnstileService) verifyCap(ctx context.Context, apiEndpoint, secretKey, token string) error {
	if apiEndpoint == "" || secretKey == "" || s.capVerifier == nil {
		return ErrCapNotConfigured
	}
	if strings.TrimSpace(token) == "" {
		return ErrCapVerificationFailed
	}
	result, err := s.capVerifier.VerifyToken(ctx, apiEndpoint, secretKey, token)
	if err != nil {
		return fmt.Errorf("verify Cap token: %w", err)
	}
	if result == nil || !result.Success {
		return ErrCapVerificationFailed
	}
	return nil
}

func (s *TurnstileService) verifyTencent(ctx context.Context, config domain.TencentCaptchaConfig, proof domain.TencentCaptchaProof, remoteIP string) error {
	credentials, ok := parseTencentCaptchaCredentials(config)
	if !ok || s.tencentVerifier == nil {
		return ErrTencentCaptchaNotConfigured
	}
	proof.Ticket = strings.TrimSpace(proof.Ticket)
	proof.Randstr = strings.TrimSpace(proof.Randstr)
	if proof.Ticket == "" || proof.Randstr == "" || strings.HasPrefix(proof.Ticket, "trerror_") {
		return ErrTencentCaptchaVerificationFailed
	}
	result, err := s.tencentVerifier.VerifyTicket(ctx, credentials, proof, remoteIP)
	if err != nil {
		logger.LegacyPrintf(
			"service.tencent_captcha",
			"[TencentCaptcha] verification request failed region=%s endpoint=%s error=%v",
			appsettings.NormalizeTencentCaptchaRegion(config.Region),
			credentials.Endpoint,
			err,
		)
		return fmt.Errorf("%w: verifier request failed", ErrTencentCaptchaVerificationFailed)
	}
	if result == nil || result.CaptchaCode != 1 {
		if result != nil {
			logger.LegacyPrintf(
				"service.tencent_captcha",
				"[TencentCaptcha] rejected region=%s code=%d message=%q request_id=%q",
				appsettings.NormalizeTencentCaptchaRegion(config.Region),
				result.CaptchaCode,
				result.CaptchaMsg,
				result.RequestID,
			)
		} else {
			logger.LegacyPrintf(
				"service.tencent_captcha",
				"[TencentCaptcha] rejected region=%s empty_response=true",
				appsettings.NormalizeTencentCaptchaRegion(config.Region),
			)
		}
		return ErrTencentCaptchaVerificationFailed
	}
	return nil
}

func parseTencentCaptchaCredentials(config domain.TencentCaptchaConfig) (domain.TencentCaptchaCredentials, bool) {
	appID, err := strconv.ParseUint(strings.TrimSpace(config.AppID), 10, 64)
	if err != nil || appID == 0 {
		return domain.TencentCaptchaCredentials{}, false
	}
	credentials := domain.TencentCaptchaCredentials{
		AppID:          appID,
		AppSecretKey:   strings.TrimSpace(config.AppSecretKey),
		CloudSecretID:  strings.TrimSpace(config.CloudSecretID),
		CloudSecretKey: strings.TrimSpace(config.CloudSecretKey),
		Endpoint:       tencentCaptchaEndpoint(config.Region),
	}
	if credentials.AppSecretKey == "" || credentials.CloudSecretID == "" || credentials.CloudSecretKey == "" {
		return domain.TencentCaptchaCredentials{}, false
	}
	return credentials, true
}

// IsEnabled 检查 Turnstile 是否启用
func (s *TurnstileService) IsEnabled(ctx context.Context) bool {
	if s == nil || s.settingService == nil {
		return false
	}
	provider := s.settingService.GetHumanVerificationProvider(ctx)
	return provider != appsettings.HumanVerificationProviderNone && provider != appsettings.HumanVerificationProviderInvalid
}

// ValidateRecaptchaSecretKey 检查 Google 是否接受该 Secret Key。
func (s *TurnstileService) ValidateRecaptchaSecretKey(ctx context.Context, secretKey string) error {
	if s == nil || s.recaptchaVerifier == nil {
		return ErrRecaptchaNotConfigured
	}
	result, err := s.recaptchaVerifier.VerifyToken(ctx, secretKey, "test-validation", "")
	if err != nil {
		return fmt.Errorf("validate reCAPTCHA secret key: %w", err)
	}
	if result == nil {
		return ErrRecaptchaInvalidSecretKey
	}
	for _, code := range result.ErrorCodes {
		if code == "invalid-input-secret" {
			return ErrRecaptchaInvalidSecretKey
		}
	}
	return nil
}

// ValidateCapAPIEndpoint 规范并校验 Cap widget 使用的站点 endpoint。
func ValidateCapAPIEndpoint(raw string) error {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("cap API Endpoint must be a valid HTTP(S) URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("cap API Endpoint must not contain credentials, query parameters, or fragments")
	}
	if strings.Trim(strings.TrimSuffix(parsed.Path, "/"), "/") == "" {
		return fmt.Errorf("cap API Endpoint must include the site key path")
	}
	return nil
}

// ValidateCapConfiguration 验证 Cap endpoint 可达且 site secret 匹配。
func (s *TurnstileService) ValidateCapConfiguration(ctx context.Context, apiEndpoint, secretKey string) error {
	if err := ValidateCapAPIEndpoint(apiEndpoint); err != nil {
		return err
	}
	if s == nil || s.capVerifier == nil {
		return ErrCapNotConfigured
	}
	parsed, _ := url.Parse(apiEndpoint)
	testToken := path.Base(strings.TrimRight(parsed.Path, "/")) + ":test-validation:token"
	result, err := s.capVerifier.VerifyToken(ctx, apiEndpoint, secretKey, testToken)
	if err != nil {
		return fmt.Errorf("validate Cap configuration: %w", err)
	}
	if result == nil {
		return ErrCapInvalidSecretKey
	}
	if strings.Contains(strings.ToLower(result.Error), "site key or secret") {
		return ErrCapInvalidSecretKey
	}
	return nil
}

// ValidateSecretKey 验证 Turnstile Secret Key 是否有效
func (s *TurnstileService) ValidateSecretKey(ctx context.Context, secretKey string) error {
	if s == nil || s.verifier == nil {
		return ErrTurnstileNotConfigured
	}
	// 发送一个测试token的验证请求来检查secret_key是否有效
	result, err := s.verifier.VerifyToken(ctx, secretKey, "test-validation", "")
	if err != nil {
		return fmt.Errorf("validate secret key: %w", err)
	}

	if result == nil {
		return ErrTurnstileInvalidSecretKey
	}
	// 检查是否有 invalid-input-secret 错误
	for _, code := range result.ErrorCodes {
		if code == "invalid-input-secret" {
			return ErrTurnstileInvalidSecretKey
		}
	}

	// 其他错误（如 invalid-input-response）说明 secret key 是有效的
	return nil
}
