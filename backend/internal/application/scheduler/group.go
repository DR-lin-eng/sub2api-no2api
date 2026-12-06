package scheduler

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func ProfitControlPlatformSupported(platform string) bool {
	switch platform {
	case domain.PlatformOpenAI, domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformGrok, domain.PlatformAntigravity,
		domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformMultimodal:
		return true
	default:
		return false
	}
}
