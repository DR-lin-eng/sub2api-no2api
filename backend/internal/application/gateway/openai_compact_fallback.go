package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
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
	return signal, errors.As(err, &signal) && signal != nil
}

func isExplicitOpenAICompactRequest(c *gin.Context, body []byte) bool {
	return gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) ||
		IsOpenAINativeCompactionV2(c) ||
		HasCompactionTriggerInInput(body)
}

func (s *OpenAIGatewayService) newOpenAICompactFallbackSignal(c *gin.Context, payload []byte, message string) error {
	if !isExplicitOpenAICompactRequest(c, payload) || !isOpenAICompactModelFailure(http.StatusBadRequest, message, payload) {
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
	if gatewayprotocol.IsOpenAIContextWindowError(message, body) {
		return true
	}
	if statusCode != http.StatusBadRequest && statusCode != http.StatusNotFound {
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
		case "model_not_found", "model_not_available", "unsupported_model", "invalid_model":
			return true
		}
		if (strings.HasPrefix(value, "the model ") || strings.HasPrefix(value, "model ")) &&
			(strings.Contains(value, " does not exist") || strings.Contains(value, " was not found") || strings.Contains(value, " is unavailable") || strings.Contains(value, " is not available") || strings.Contains(value, " is unsupported") || strings.Contains(value, " is not supported")) {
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
	if alreadyRetried || !isExplicitOpenAICompactRequest(c, body) || !isOpenAICompactModelFailure(statusCode, message, upstreamBody) {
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
	retryBody, err = s.prepareGPT63HTTP(ctx, c, account, retryBody, fallback, false, nil)
	if err != nil || strings.EqualFold(strings.TrimSpace(gjson.GetBytes(retryBody, "model").String()), current) {
		return body, "", false
	}
	return retryBody, fallback, true
}

func normalizeOpenAICompactFallbackError(signal *openAICompactFallbackSignal) []byte {
	if signal == nil {
		return nil
	}
	var envelope struct {
		Error    json.RawMessage `json:"error"`
		Response struct {
			Error json.RawMessage `json:"error"`
		} `json:"response"`
	}
	payload := append([]byte(nil), signal.payload...)
	if json.Unmarshal(payload, &envelope) != nil || len(bytes.TrimSpace(envelope.Response.Error)) == 0 || bytes.Equal(bytes.TrimSpace(envelope.Response.Error), []byte("null")) {
		return payload
	}
	normalized, err := json.Marshal(struct {
		Error json.RawMessage `json:"error"`
	}{Error: envelope.Response.Error})
	if err != nil {
		return payload
	}
	return normalized
}
