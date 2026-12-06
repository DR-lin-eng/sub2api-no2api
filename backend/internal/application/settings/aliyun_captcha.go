package settings

import (
	"fmt"
	"strings"
)

const (
	AliyunCaptchaEndpointCN       = "captcha.cn-shanghai.aliyuncs.com"
	AliyunCaptchaEndpointSGP      = "captcha.ap-southeast-1.aliyuncs.com"
	AliyunCredentialTestParameter = "sub2api-credential-validation"
	aliyunCaptchaPrefixMaxLength  = 63
)

// ValidateAliyunCaptchaPrefix limits the SDK prefix to one DNS label. Besides
// matching Alibaba Cloud's endpoint format, this keeps dynamically generated
// CSP origins from accepting separators or additional directives.
func ValidateAliyunCaptchaPrefix(value string) error {
	prefix := strings.TrimSpace(value)
	if prefix == "" || len(prefix) > aliyunCaptchaPrefixMaxLength {
		return fmt.Errorf("aliyun captcha prefix must be 1-%d characters", aliyunCaptchaPrefixMaxLength)
	}
	for i := 0; i < len(prefix); i++ {
		character := prefix[i]
		if (character >= 'a' && character <= 'z') ||
			(character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') {
			continue
		}
		if character == '-' && i > 0 && i < len(prefix)-1 {
			continue
		}
		return fmt.Errorf("aliyun captcha prefix must be a valid DNS label")
	}
	return nil
}
