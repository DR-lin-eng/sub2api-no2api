package routing

import (
	"testing"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestDetectModelPlatform(t *testing.T) {
	tests := []struct {
		name     string
		model    string
		platform string
		ok       bool
	}{
		{name: "claude", model: "claude-sonnet-4-5", platform: domain.PlatformAnthropic, ok: true},
		{name: "anthropic prefix", model: "anthropic/claude-opus-4-5", platform: domain.PlatformAnthropic, ok: true},
		{name: "gpt", model: "gpt-5.1", platform: domain.PlatformOpenAI, ok: true},
		{name: "o series", model: "o3-mini", platform: domain.PlatformOpenAI, ok: true},
		{name: "embedding", model: "text-embedding-3-large", platform: domain.PlatformOpenAI, ok: true},
		{name: "gemini", model: "gemini-3-pro", platform: domain.PlatformGemini, ok: true},
		{name: "gemini models prefix", model: "models/gemini-2.5-flash", platform: domain.PlatformGemini, ok: true},
		{name: "learnlm", model: "learnlm-2.0-flash-experimental", platform: domain.PlatformGemini, ok: true},
		{name: "grok", model: "grok-4", platform: domain.PlatformGrok, ok: true},
		{name: "xai prefix", model: "xai/grok-4", platform: domain.PlatformGrok, ok: true},
		{name: "unknown", model: "llama-4-maverick", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			platform, ok := DetectModelPlatform(tt.model)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.platform, platform)
		})
	}
}

func TestCompositeGroupSchedulerHasAllCanonicalPlatformBuckets(t *testing.T) {
	seen := make(map[string]struct{})
	for _, bucket := range appscheduler.SchedulerCanonicalBuckets(99) {
		seen[bucket.Platform] = struct{}{}
	}
	platforms := make([]string, 0, len(seen))
	for platform := range seen {
		platforms = append(platforms, platform)
	}
	require.ElementsMatch(t,
		[]string{
			domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformOpenAI, domain.PlatformAntigravity, domain.PlatformGrok,
			domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformTypeSafe,
			domain.PlatformMultimodal, domain.PlatformCommandCode, domain.PlatformCline,
		},
		platforms,
	)
}
