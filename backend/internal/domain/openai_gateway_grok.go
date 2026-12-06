package domain

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
)

const (
	GrokComposerImageBridgeVisionModel     = "grok-build-0.1"
	GrokComposerImageBridgeMaxOutputTokens = 512
	GrokCLIVersion                         = xai.CLIClientVersion
	GrokDefaultResponsesModel              = "grok-4.5"
	GrokRateLimitFallbackCooldown          = 2 * time.Minute
	GrokRateLimitRepeatCooldown            = 10 * time.Minute
	GrokRateLimitSustainedCooldown         = 30 * time.Minute
	GrokRateLimitMaxAdaptiveCooldown       = time.Hour
	GrokRateLimitBackoffQuietPeriod        = time.Hour
	GrokModelCapacityCooldown              = 3 * time.Minute
)
