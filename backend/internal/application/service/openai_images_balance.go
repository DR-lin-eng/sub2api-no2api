package service

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

const (
	OpenAIImagesInsufficientBalanceReason  GatewayFailureReason = "openai_images_insufficient_balance"
	OpenAIImagesInsufficientBalanceCode                         = "insufficient_balance"
	OpenAIImagesInsufficientBalanceMessage                      = "Upstream image account has insufficient balance"
	openAIImagesBalanceCooldown                                 = 5 * time.Minute
	openAIImagesBalanceRateLimitReason                          = "openai_images_insufficient_balance"
)

// coolOpenAIImagesInsufficientBalance keeps an out-of-balance API-key account
// off the image scope for a short window. Pool-mode accounts stay request-local.
func (s *OpenAIGatewayService) coolOpenAIImagesInsufficientBalance(ctx context.Context, account *Account) {
	if s == nil || s.accountRepo == nil || account == nil || account.IsPoolMode() {
		return
	}
	stateCtx, cancel := openAIAccountStateContext(ctx)
	defer cancel()
	resetAt := time.Now().Add(openAIImagesBalanceCooldown)
	if err := s.accountRepo.SetModelRateLimit(stateCtx, account.ID, openAIImageGenerationRateLimitKey, resetAt, openAIImagesBalanceRateLimitReason); err != nil {
		slog.Warn("openai_images_balance_cooldown_failed", "account_id", account.ID, "error", err)
	}
}

func newOpenAIImagesInsufficientBalanceFailoverError(statusCode int, headers http.Header, body []byte) *UpstreamFailoverError {
	return &UpstreamFailoverError{
		StatusCode:        statusCode,
		ResponseHeaders:   headers.Clone(),
		ResponseBody:      body,
		Reason:            OpenAIImagesInsufficientBalanceReason,
		ClientStatusCode:  http.StatusPaymentRequired,
		ClientMessage:     OpenAIImagesInsufficientBalanceMessage,
		NextAccountAction: NextAccountRetry,
	}
}
