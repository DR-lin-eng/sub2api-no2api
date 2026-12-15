package middleware

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	clientip "github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/gin-gonic/gin"
)

const (
	// CSPNonceKey is the context key for storing the CSP nonce
	CSPNonceKey = "csp_nonce"
	// NonceTemplate is the placeholder in CSP policy for nonce
	NonceTemplate = "__CSP_NONCE__"
	// CloudflareInsightsDomain is the domain for Cloudflare Web Analytics
	CloudflareInsightsDomain = "https://static.cloudflareinsights.com"
	// StripeDomain is the domain for Stripe.js SDK
	StripeDomain = "https://*.stripe.com"
	// AirwallexStaticDomain 是 Airwallex 生产环境 SDK 脚本域名。
	AirwallexStaticDomain = "https://static.airwallex.com"
	// AirwallexCheckoutDomain 是 Airwallex 生产环境收银台元素和 iframe 域名。
	AirwallexCheckoutDomain = "https://checkout.airwallex.com"
	// AirwallexDemoStaticDomain 是 Airwallex 沙箱环境 SDK 脚本域名。
	AirwallexDemoStaticDomain = "https://static-demo.airwallex.com"
	// AirwallexDemoCheckoutDomain 是 Airwallex 沙箱环境收银台元素和 iframe 域名。
	AirwallexDemoCheckoutDomain = "https://checkout-demo.airwallex.com"
	GoogleRecaptchaDomain       = "https://www.google.com"
	GoogleRecaptchaFrameDomain  = "https://recaptcha.google.com"
	GoogleStaticDomain          = "https://www.gstatic.com"
	JSDelivrDomain              = "https://cdn.jsdelivr.net"
	TencentCaptchaDomain        = "https://turing.captcha.qcloud.com"
	TencentCaptchaStaticDomain  = "https://*.captcha.gtimg.com"
	TencentCaptchaCDNDomain     = "https://turing.captcha.gtimg.com"
	TencentCaptchaGlobalDomain  = "https://ca.turing.captcha.qcloud.com"
	TencentCaptchaGlobalCDN     = "https://global.turing.captcha.gtimg.com"
	TencentCaptchaPrehandle     = "https://www.tycaptcha.com"
	AliyunCaptchaLoaderDomain   = "https://o.alicdn.com"
	AliyunCaptchaCDNDomain      = "https://g.alicdn.com"
	AliyunCaptchaFallbackDomain = "https://x.alicdn.com"
	AliyunCaptchaImageCNDomain  = "https://static-captcha.aliyuncs.com"
	AliyunCaptchaImageSGPDomain = "https://static-captcha-sgp.aliyuncs.com"
	WASMUnsafeEval              = "'wasm-unsafe-eval'"
)

var requiredCSPDirectiveValues = []struct {
	directive string
	value     string
}{
	{"script-src", CloudflareInsightsDomain},
	{"script-src", GoogleRecaptchaDomain},
	{"script-src", GoogleStaticDomain},
	{"script-src", JSDelivrDomain},
	{"connect-src", JSDelivrDomain},
	{"script-src", TencentCaptchaDomain},
	{"connect-src", TencentCaptchaDomain},
	{"frame-src", TencentCaptchaDomain},
	{"style-src", TencentCaptchaStaticDomain},
	{"script-src", TencentCaptchaCDNDomain},
	{"script-src", TencentCaptchaGlobalDomain},
	{"script-src", TencentCaptchaGlobalCDN},
	{"script-src", TencentCaptchaPrehandle},
	{"connect-src", TencentCaptchaPrehandle},
	{"frame-src", TencentCaptchaGlobalDomain},
	{"frame-src", TencentCaptchaPrehandle},
	{"script-src", AliyunCaptchaLoaderDomain},
	{"script-src", AliyunCaptchaCDNDomain},
	{"script-src", AliyunCaptchaFallbackDomain},
	{"style-src", AliyunCaptchaCDNDomain},
	{"style-src", AliyunCaptchaFallbackDomain},
	{"img-src", AliyunCaptchaImageCNDomain},
	{"img-src", AliyunCaptchaImageSGPDomain},
	{"script-src", WASMUnsafeEval},
	{"frame-src", "'self'"},
	{"frame-src", GoogleRecaptchaDomain},
	{"frame-src", GoogleRecaptchaFrameDomain},
	{"worker-src", "'self'"},
	{"worker-src", "blob:"},
	// 媒体工坊把生成的视频/音频挂在 blob: URL 上播放，缺少 media-src 时
	// <video> 会回落到 default-src 'self' 而被静默阻断，表现为拿到地址却黑屏。
	{"media-src", "'self'"},
	{"media-src", "blob:"},
	{"media-src", "https:"},
	{"script-src", StripeDomain},
	{"frame-src", StripeDomain},
	{"script-src", AirwallexStaticDomain},
	{"script-src", AirwallexCheckoutDomain},
	{"style-src", AirwallexStaticDomain},
	{"style-src", AirwallexCheckoutDomain},
	{"frame-src", AirwallexCheckoutDomain},
	{"script-src", AirwallexDemoStaticDomain},
	{"script-src", AirwallexDemoCheckoutDomain},
	{"style-src", AirwallexDemoStaticDomain},
	{"style-src", AirwallexDemoCheckoutDomain},
	{"frame-src", AirwallexDemoCheckoutDomain},
}

// GenerateNonce generates a cryptographically secure random nonce.
// 返回 error 以确保调用方在 crypto/rand 失败时能正确降级。
func GenerateNonce() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate CSP nonce: %w", err)
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

// GetNonceFromContext retrieves the CSP nonce from gin context
func GetNonceFromContext(c *gin.Context) string {
	if nonce, exists := c.Get(CSPNonceKey); exists {
		if s, ok := nonce.(string); ok {
			return s
		}
	}
	return ""
}

// SecurityHeaders sets baseline security headers for all responses.
// getFrameSrcOrigins and getConnectSrcOrigins return dynamic origins for the
// corresponding CSP directives. The variadic connect callback keeps existing
// callers source-compatible.
func SecurityHeaders(cfg config.CSPConfig, getFrameSrcOrigins func() []string, getConnectSrcOrigins ...func() []string) gin.HandlerFunc {
	policy := strings.TrimSpace(cfg.Policy)
	if policy == "" {
		policy = config.DefaultCSPPolicy
	}

	// Enhance policy with required directives (nonce placeholder and Cloudflare Insights)
	policy = enhanceCSPPolicy(policy)

	return func(c *gin.Context) {
		finalPolicy := policy
		if getFrameSrcOrigins != nil {
			finalPolicy = addOriginsToDirective(finalPolicy, "frame-src", getFrameSrcOrigins())
		}
		if len(getConnectSrcOrigins) > 0 && getConnectSrcOrigins[0] != nil {
			finalPolicy = addOriginsToDirective(finalPolicy, "connect-src", getConnectSrcOrigins[0]())
		}

		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Cross-Origin-Opener-Policy", "same-origin-allow-popups")
		c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if RequestIsHTTPS(c) {
			c.Header("Strict-Transport-Security", "max-age=31536000")
		}
		if isAPIRoutePath(c) {
			c.Next()
			return
		}

		if cfg.Enabled {
			// Generate nonce for this request
			nonce, err := GenerateNonce()
			if err != nil {
				// crypto/rand 失败时降级为无 nonce 的 CSP 策略
				log.Printf("[SecurityHeaders] %v — 降级为无 nonce 的 CSP", err)
				c.Header("Content-Security-Policy", strings.ReplaceAll(finalPolicy, NonceTemplate, "'unsafe-inline'"))
			} else {
				c.Set(CSPNonceKey, nonce)
				c.Header("Content-Security-Policy", strings.ReplaceAll(finalPolicy, NonceTemplate, "'nonce-"+nonce+"'"))
			}
		}
		c.Next()
	}
}

// AllowFrontendAssets is called only for the selected HTML variant. Restrict
// script/style permissions to that immutable build; API CORS is unrelated.
func AllowFrontendAssets(c *gin.Context, prefix string) {
	policy := c.Writer.Header().Get("Content-Security-Policy")
	if policy == "" {
		return
	}
	for _, name := range []string{"script-src", "style-src", "font-src", "img-src"} {
		policy = addOriginsToDirective(policy, name, []string{prefix})
	}
	// Vite's modulepreload polyfill uses fetch(). The default policy already
	// permits HTTPS. For narrower policies allow only this build's assets.
	if !directiveHasValue(policy, "connect-src", "https:") {
		policy = addOriginsToDirective(policy, "connect-src", []string{prefix + "assets/"})
	}
	for _, name := range []string{"script-src-elem", "style-src-elem"} {
		if strings.Contains(policy, name+" ") {
			policy = addOriginsToDirective(policy, name, []string{prefix})
		}
	}
	c.Header("Content-Security-Policy", policy)
}

// RequestIsHTTPS accepts native TLS or HTTPS asserted by a trusted TCP peer.
func RequestIsHTTPS(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	if c.Request.TLS != nil {
		return true
	}
	if clientip.ForwardedHeadersTrusted(c) {
		values := c.Request.Header.Values("X-Forwarded-Proto")
		return len(values) == 1 && strings.EqualFold(strings.TrimSpace(values[0]), "https")
	}
	return false
}

func addOriginsToDirective(policy, directive string, origins []string) string {
	if len(origins) == 0 {
		return policy
	}
	missing := make([]string, 0, len(origins))
	seen := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		origin = strings.TrimSpace(origin)
		if origin == "" {
			continue
		}
		if _, exists := seen[origin]; exists {
			continue
		}
		seen[origin] = struct{}{}
		if directiveHasValue(policy, directive, origin) {
			continue
		}
		missing = append(missing, origin)
	}
	if len(missing) == 0 {
		return policy
	}
	return addToDirective(policy, directive, strings.Join(missing, " "))
}

func isAPIRoutePath(c *gin.Context) bool {
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return false
	}
	path := c.Request.URL.Path
	return strings.HasPrefix(path, "/v1/") ||
		strings.HasPrefix(path, "/v1beta/") ||
		strings.HasPrefix(path, "/antigravity/") ||
		strings.HasPrefix(path, "/responses") ||
		strings.HasPrefix(path, "/images")
}

// enhanceCSPPolicy 确保 CSP 策略包含 nonce 支持和支付 SDK 必需域名。
// 这样旧配置文件没有及时补域名时，前端支付组件仍能正常加载。
func enhanceCSPPolicy(policy string) string {
	// Add nonce placeholder to script-src if not present
	if !strings.Contains(policy, NonceTemplate) && !strings.Contains(policy, "'nonce-") {
		policy = addToDirective(policy, "script-src", NonceTemplate)
	}

	for _, required := range requiredCSPDirectiveValues {
		if !directiveHasValue(policy, required.directive, required.value) {
			policy = addToDirective(policy, required.directive, required.value)
		}
	}

	return policy
}

func directiveHasValue(policy, directive, value string) bool {
	for _, rawDirective := range strings.Split(policy, ";") {
		fields := strings.Fields(strings.TrimSpace(rawDirective))
		if len(fields) == 0 || fields[0] != directive {
			continue
		}
		for _, field := range fields[1:] {
			if field == value {
				return true
			}
		}
		return false
	}
	return false
}

// addToDirective adds a value to a specific CSP directive.
// If the directive doesn't exist, it will be added after default-src.
func addToDirective(policy, directive, value string) string {
	// Find the directive in the policy
	directivePrefix := directive + " "
	idx := strings.Index(policy, directivePrefix)

	if idx == -1 {
		newDirective := directive + " 'self'"
		if value != "'self'" {
			newDirective += " " + value
		}
		// Directive not found, add it after default-src or at the beginning
		defaultSrcIdx := strings.Index(policy, "default-src ")
		if defaultSrcIdx != -1 {
			// Find the end of default-src directive (next semicolon)
			endIdx := strings.Index(policy[defaultSrcIdx:], ";")
			if endIdx != -1 {
				insertPos := defaultSrcIdx + endIdx + 1
				// Insert new directive after default-src
				return policy[:insertPos] + " " + newDirective + ";" + policy[insertPos:]
			}
		}
		// Fallback: prepend the directive
		return newDirective + "; " + policy
	}

	// Find the end of this directive (next semicolon or end of string)
	endIdx := strings.Index(policy[idx:], ";")

	if endIdx == -1 {
		// No semicolon found, directive goes to end of string
		return policy + " " + value
	}

	// Insert value before the semicolon
	insertPos := idx + endIdx
	return policy[:insertPos] + " " + value + policy[insertPos:]
}
