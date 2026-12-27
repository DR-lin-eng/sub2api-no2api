package handler

import (
	"errors"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/gin-gonic/gin"
)

// Keep settlement on the original gateway with the original subscription,
// group, price timestamp and cache classification. A partial result already
// owns its usage. Only synthesize a row for a terminal rejection with none.
func (h *GatewayHandler) recordGatewaySafety(c *gin.Context, key *domain.APIKey, account *domain.Account, subscription *domain.UserSubscription, model string, body []byte, mapping appbilling.ChannelMappingResult, result *domain.ForwardResult, err error, stream bool) *domain.ForwardResult {
	mark := gatewaycore.GetOpsCyberPolicy(c)
	if mark == nil && gatewayprotocol.GetOpsOpenAISafety(c) == nil {
		return result
	}
	if result != nil && mark != nil {
		u := result.Usage
		gatewayprotocol.UpdateOpsCyberPolicyUsage(c, u.InputTokens+u.CacheCreationInputTokens+u.CacheReadInputTokens, u.OutputTokens)
	}
	if h.openAIHandler != nil {
		h.recordDelegatedCyberPolicyIfMarked(c.Request.Context(), c, key, account, subscription, model, body, false, mapping)
	} else if h.contentModerationService != nil {
		audit := &OpenAIGatewayHandler{contentModerationService: h.contentModerationService, gatewayService: h.openAIGatewayService, usageRecordWorkerPool: h.usageRecordWorkerPool}
		audit.recordCyberPolicyIfMarkedWithUsageContext(c.Request.Context(), c, key, account, subscription, model, false, gatewaycore.CyberSessionBlockKey(key.ID, c, body), clientRequestedUsageFields(c, mapping, model, ""), "", body)
	}
	if result != nil || mark == nil || err == nil {
		return result
	}
	upstream := mapping.MappedModel
	if upstream == "" {
		upstream = model
	}
	return &domain.ForwardResult{RequestID: c.Writer.Header().Get("X-Request-Id"), Model: model, UpstreamModel: account.GetMappedModel(upstream), Stream: stream, Usage: domain.ClaudeUsage{InputTokens: mark.UpstreamInTok, OutputTokens: mark.UpstreamOutTok}}
}

// A protocol bridge can return both a terminal safety error and observed
// usage. Keep those tokens on the normal accounting path exactly once.
func settleMarkedOpenAIResult(c *gin.Context, result *domain.OpenAIForwardResult) bool {
	if result == nil {
		return false
	}
	if gatewaycore.GetOpsCyberPolicy(c) != nil {
		return true
	}
	return gatewayprotocol.GetOpsOpenAISafety(c) != nil && (result.Usage.InputTokens > 0 || result.Usage.OutputTokens > 0)
}

func updateMarkedOpenAIUsage(c *gin.Context, result *domain.OpenAIForwardResult) {
	if result != nil {
		gatewayprotocol.UpdateOpsCyberPolicyUsage(c, result.Usage.InputTokens, result.Usage.OutputTokens)
	}
}

// A failed routing attempt is not a terminal content refusal.
func clearAttemptSafety(c *gin.Context, err error) {
	if err == nil || gatewayprotocol.GetOpsOpenAISafety(c) == nil {
		return
	}
	var failure *domain.UpstreamFailoverError
	if errors.As(err, &failure) {
		gatewayprotocol.ClearOpsOpenAISafety(c)
	}
}
