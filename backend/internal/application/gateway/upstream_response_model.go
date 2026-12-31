package gateway

import (
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func ObserveOpenAISSEBody(observer *gatewayprotocol.UpstreamResponseModelObserver, body string) {
	if observer == nil || strings.TrimSpace(body) == "" {
		return
	}
	gatewayprotocol.ForEachOpenAISSEDataPayload(body, func(payload []byte) {
		eventType := strings.TrimSpace(gjson.GetBytes(payload, "type").String())
		observer.ObserveOpenAI(payload, eventType)
	})
}

func UpstreamModelMismatch(sentModel, responseModel string) *bool {
	responseModel = strings.TrimSpace(responseModel)
	if responseModel == "" {
		return nil
	}
	sentModel = strings.TrimSpace(sentModel)
	mismatch := sentModel == "" || !upstreamModelsMatchForAudit(sentModel, responseModel)
	return &mismatch
}

// xAI may report a build identifier for a supported public Grok alias. Keep
// this normalization scoped to audit mismatch detection; billing and raw
// observability continue to use the original response model.
func upstreamModelsMatchForAudit(sentModel, responseModel string) bool {
	if strings.EqualFold(sentModel, responseModel) {
		return true
	}
	if isGeminiThinkingTierBaseResponse(sentModel, responseModel) {
		return true
	}
	return canonicalGrokBuildRuntimeModel(sentModel) != "" &&
		canonicalGrokBuildRuntimeModel(sentModel) == canonicalGrokBuildRuntimeModel(responseModel)
}

func canonicalGrokBuildRuntimeModel(model string) string {
	switch strings.ToLower(strings.TrimSpace(model)) {
	case "grok-4.5", "grok-4.5-latest", "grok-4.5-build":
		return "grok-4.5-build"
	case "grok-4.6", "grok-4.6-latest", "grok-4.6-build":
		return "grok-4.6-build"
	default:
		return ""
	}
}

func upstreamSentModel(requestedModel, upstreamModel string) string {
	if sentModel := strings.TrimSpace(upstreamModel); sentModel != "" {
		return sentModel
	}
	return strings.TrimSpace(requestedModel)
}

func beginAccountUpstreamResponseModelObservation(c *gin.Context, account *domain.Account) *gatewayprotocol.UpstreamResponseModelObserver {
	observer := gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	if c != nil {
		c.Set("grok_buffered_model_audit", account != nil && account.IsGrok())
	}
	return observer
}

func isGeminiThinkingTierBaseResponse(sentModel, responseModel string) bool {
	sent := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(sentModel)), "models/")
	if !strings.HasPrefix(sent, "gemini-") {
		return false
	}
	base, ok := gatewayprotocol.TrimGeminiThinkingTierSuffix(sent)
	if !ok || base == "gemini" {
		return false
	}
	response := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(responseModel)), "models/")
	return canonicalGeminiAuditBaseModel(response) == canonicalGeminiAuditBaseModel(base)
}

// Antigravity reports the versioned base for Helium tier requests.
// Only audit comparisons use this alias. Routing and billing retain both IDs.
func canonicalGeminiAuditBaseModel(model string) string {
	if model == "gemini-4-helium" {
		return "gemini-helium"
	}
	return model
}
