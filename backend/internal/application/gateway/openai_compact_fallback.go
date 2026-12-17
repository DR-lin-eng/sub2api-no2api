package gateway

import (
	"context"
	"errors"
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type openAICompactFallbackSignal struct {
	payload []byte
	message string
}

func (e *openAICompactFallbackSignal) Error() string {
	if e == nil || strings.TrimSpace(e.message) == "" {
		return "upstream compact request failed"
	}
	return e.message
}

func asOpenAICompactFallbackSignal(err error) (*openAICompactFallbackSignal, bool) {
	var signal *openAICompactFallbackSignal
	ok := errors.As(err, &signal)
	return signal, ok && signal != nil
}

func isExplicitOpenAICompactRequest(c *gin.Context, body []byte) bool {
	return gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) ||
		IsOpenAINativeCompactionV2(c) ||
		HasCompactionTriggerInInput(body)
}

func (s *OpenAIGatewayService) newOpenAICompactFallbackSignal(c *gin.Context, payload []byte, message string) error {
	// An upstream error may echo input. Only the request can opt into a model switch.
	if !gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) && !IsOpenAINativeCompactionV2(c) {
		return nil
	}
	status := openAIStreamUpstreamErrorStatus(payload)
	if status == 0 {
		status = http.StatusBadRequest
	}
	if !isOpenAICompactModelFailure(status, message, payload) || openAIResponseFailureReportsUsage(payload) || openAIJSONFailureHasSemanticOutput(payload) {
		return nil
	}
	return &openAICompactFallbackSignal{payload: append([]byte(nil), payload...), message: strings.TrimSpace(message)}
}

func (s *OpenAIGatewayService) resolveOpenAICompactFallbackModel(account *domain.Account, requestedModel string) string {
	requestedModel = strings.TrimSpace(requestedModel)
	if account != nil {
		if mapped, matched := account.ResolveCompactMappedModel(requestedModel); matched {
			if mapped = strings.TrimSpace(mapped); mapped != "" {
				if domain.IsRetiredOpenAISubscriptionModel(account, mapped) {
					return ""
				}
				return mapped
			}
		}
	}
	if s == nil || s.cfg == nil {
		return ""
	}
	fallback := strings.TrimSpace(s.cfg.Gateway.OpenAICompactModel)
	if fallback == "" || !accountServesGlobalOpenAICompactModel(account, fallback) {
		return ""
	}
	resolved := strings.TrimSpace(domain.ResolveOpenAIAccountUpstreamModelForRequest(account, fallback, false))
	if domain.IsRetiredOpenAISubscriptionModel(account, resolved) {
		return ""
	}
	return resolved
}

func accountServesGlobalOpenAICompactModel(account *domain.Account, model string) bool {
	if account == nil || account.IsOpenAI() {
		return true
	}
	return len(account.GetModelMapping()) > 0 && account.IsModelSupported(model)
}

func isOpenAICompactModelFailure(statusCode int, message string, body []byte) bool {
	if statusCode != http.StatusBadRequest && statusCode != http.StatusNotFound && statusCode != http.StatusRequestEntityTooLarge {
		return false
	}
	if _, policy := openAIUpstreamPolicyErrorDetails(body); policy {
		return false
	}
	if gatewayprotocol.IsOpenAIContextWindowError(message, body) {
		return true
	}
	if statusCode == http.StatusRequestEntityTooLarge {
		return false
	}
	for _, value := range []string{
		gatewayprotocol.ExtractUpstreamErrorCode(body),
		message,
		gjson.GetBytes(body, "error.type").String(),
		gjson.GetBytes(body, "response.error.code").String(),
		gjson.GetBytes(body, "response.error.type").String(),
	} {
		value = strings.ToLower(strings.TrimSpace(value))
		switch value {
		case "model_not_found", "model_not_available", "model_not_supported", "unsupported_model", "invalid_model":
			return true
		}
		for _, phrase := range [...]string{"model not found", "model does not exist", "model is unavailable", "model is not available", "model is unsupported", "model is not supported", "unsupported model"} {
			if strings.Contains(value, phrase) {
				return true
			}
		}
		// A named model may appear between subject and predicate. Do not
		// misclassify feature errors such as "model output is not supported".
		if (strings.HasPrefix(value, "the model ") || strings.HasPrefix(value, "model ")) &&
			(strings.Contains(value, " does not exist") || strings.Contains(value, " was not found") || strings.Contains(value, " is unavailable") || strings.Contains(value, " is not available")) {
			return true
		}
	}
	if strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, "response.status").String()), "failed") ||
		strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, "status").String()), "failed") {
		for _, path := range []string{"error.message", "error.code", "error.type", "response.error.message", "response.error.code", "response.error.type"} {
			if strings.TrimSpace(gjson.GetBytes(body, path).String()) != "" {
				return false
			}
		}
		return strings.TrimSpace(message) == ""
	}
	return false
}

func (s *OpenAIGatewayService) prepareOpenAICompactFallbackRetry(
	ctx context.Context, c *gin.Context, account *domain.Account, requestedModel string, body []byte,
	statusCode int, message string, upstreamBody []byte, alreadyRetried bool,
) ([]byte, string, bool) {
	if alreadyRetried || (ctx != nil && ctx.Err() != nil) || (c != nil && c.Request != nil && c.Request.Context().Err() != nil) ||
		!isOpenAICompactModelFailure(statusCode, message, upstreamBody) ||
		!isExplicitOpenAICompactRequest(c, body) || openAIStreamClientOutputStarted(c, false) ||
		openAIResponseFailureReportsUsage(upstreamBody) || openAIJSONFailureHasSemanticOutput(upstreamBody) {
		return body, "", false
	}
	fallback := s.resolveOpenAICompactFallbackModel(account, requestedModel)
	current := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	if fallback == "" || strings.EqualFold(fallback, current) {
		return body, "", false
	}
	retryBody, err := sjson.SetBytes(body, "model", fallback)
	if err != nil {
		return body, "", false
	}
	// Preparation is speculative. A denied fallback must not write a second
	// response over the original failure or bypass the target model's tier rules.
	if account != nil && account.IsOpenAI() && openai.IsGPT63AstraModelSpelling(fallback) {
		ceiling, overLimit := resolvedGPT63Ceiling(ctx, c)
		retryBody, err = s.prepareGPT63(retryBody, fallback, ceiling, overLimit, true)
		if err != nil {
			return body, "", false
		}
	}
	retryBody, err = s.ApplyOpenAIFastPolicyToBody(ctx, account, fallback, retryBody)
	if err != nil || strings.EqualFold(strings.TrimSpace(gjson.GetBytes(retryBody, "model").String()), current) {
		return body, "", false
	}
	return retryBody, fallback, true
}
