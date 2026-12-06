package domain

import (
	"time"
)

const (
	OpenAIImageRateLimitDefaultCooldown = time.Minute
	OpenAIImageRateLimitReason          = "openai_image_rate_limited"
	OpenAIModelRateLimitReason          = "openai_model_rate_limited"
)

const UpstreamModelNotFoundReason = "upstream_404_model_not_found"

const UpstreamCodexPlanGatedModelReason = "upstream_400_codex_plan_gated_model"
