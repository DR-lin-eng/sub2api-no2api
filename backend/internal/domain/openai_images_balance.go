package domain

import (
	"time"
)

const (
	OpenAIImagesInsufficientBalanceReason  GatewayFailureReason = "openai_images_insufficient_balance"
	OpenAIImagesInsufficientBalanceCode                         = "insufficient_balance"
	OpenAIImagesInsufficientBalanceMessage                      = "Upstream image account has insufficient balance"
	OpenAIImagesBalanceCooldown                                 = 5 * time.Minute
	OpenAIImagesBalanceRateLimitReason                          = "openai_images_insufficient_balance"
)
