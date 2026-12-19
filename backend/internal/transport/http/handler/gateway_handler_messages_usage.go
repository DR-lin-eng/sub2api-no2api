package handler

import (
	"context"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func (h *GatewayHandler) incrementMessagesRPM(c *gin.Context, reqLog *zap.Logger, account *domain.Account) {
	// RPM 计数递增（Forward 成功后）
	// 注意：TOCTOU 竞态是已知且可接受的设计权衡，与 WindowCost 一致的 soft-limit 模式。
	// 在高并发下可能短暂超出 RPM 限制，但不会导致请求失败。
	if account.IsAnthropicOAuthOrSetupToken() && account.GetBaseRPM() > 0 {
		if err := h.gatewayService.IncrementAccountRPM(c.Request.Context(), account.ID); err != nil {
			reqLog.Warn("gateway.rpm_increment_failed", zap.Int64("account_id", account.ID), zap.Error(err))
		}
	}
}

func (h *GatewayHandler) submitMessagesUsage(c *gin.Context, req *messagesRequest, group messagesBillingGroup, account *domain.Account, attemptParsedReq *gatewayprotocol.ParsedRequest, forceCacheBilling bool, usageResult *domain.ForwardResult) {
	logNonStreamDisconnectBilling(c, req.log, req.drain, account, usageResult)
	billingMapping := req.mapping
	if req.billingMapping != nil {
		billingMapping = *req.billingMapping
	}

	if req.delegatedOpenAIResult != nil {
		quota := gatewaycore.QuotaPlatform(req.forwardCtx, group.key)
		h.submitDelegatedOpenAIUsage(c, delegatedOpenAIUsage{Result: req.delegatedOpenAIResult, APIKey: group.key, Account: account, Subscription: group.subscription, QuotaPlatform: quota, PricingAt: req.pricingAt, RequestPayloadHash: appbilling.HashUsageRequestPayload(attemptParsedReq.Body.Bytes()), ChannelUsageFields: clientRequestedUsageFields(c, billingMapping, req.model, req.delegatedOpenAIResult.UpstreamModel)})
		return
	}
	if usageResult == nil {
		return
	}
	// Only capture billing inputs for the worker. The request and retry state remain with the handler.
	apiKey, subscription := group.key, group.subscription
	userID, reqModel, pricingAt := req.subject.UserID, req.model, req.pricingAt
	channelMapping := billingMapping
	userAgent := c.GetHeader("User-Agent")
	clientIP := ip.GetClientIP(c)
	requestPayloadHash := appbilling.HashUsageRequestPayload(attemptParsedReq.Body.Bytes())
	inboundEndpoint := GetInboundEndpoint(c)
	upstreamEndpoint := GetUpstreamEndpoint(c, account.Platform)

	if usageResult.ReasoningEffort == nil {
		usageResult.ReasoningEffort = gatewaycore.NormalizeClaudeOutputEffort(attemptParsedReq.OutputEffort)
	}
	if usageResult.ReasoningEffort == nil && attemptParsedReq.ThinkingEnabled {
		protocolModel := usageResult.UpstreamModel
		if protocolModel == "" {
			protocolModel = usageResult.Model
		}
		usageResult.ReasoningEffort = gatewayprotocol.DefaultEffortForThinkingEnabled(protocolModel)
	}

	quotaCtx := req.forwardCtx
	if quotaCtx == nil {
		quotaCtx = c.Request.Context()
	}
	quotaPlatform := gatewaycore.QuotaPlatform(quotaCtx, apiKey)
	sessionID := gatewaycore.ExtractClientSessionID(c)
	channelUsageFields := clientRequestedUsageFields(c, channelMapping, reqModel, usageResult.UpstreamModel)
	cyber := gatewaycore.GetOpsCyberPolicy(c) != nil
	h.submitUsageRecordTask(c.Request.Context(), func(ctx context.Context) {
		if err := h.gatewayService.RecordUsage(ctx, &gatewaycore.RecordUsageInput{
			Result:             usageResult,
			CyberBlocked:       cyber,
			QuotaPlatform:      quotaPlatform,
			APIKey:             apiKey,
			User:               apiKey.User,
			Account:            account,
			Subscription:       subscription,
			PricingAt:          pricingAt,
			InboundEndpoint:    inboundEndpoint,
			UpstreamEndpoint:   upstreamEndpoint,
			UserAgent:          userAgent,
			IPAddress:          clientIP,
			SessionID:          sessionID,
			RequestPayloadHash: requestPayloadHash,
			ForceCacheBilling:  forceCacheBilling,
			APIKeyService:      h.apiKeyService,
			ChannelUsageFields: channelUsageFields,
		}); err != nil {
			logger.L().With(
				zap.String("component", "handler.gateway.messages"),
				zap.Int64("user_id", userID),
				zap.Int64("api_key_id", apiKey.ID),
				zap.Any("group_id", apiKey.GroupID),
				zap.String("model", reqModel),
				zap.Int64("account_id", account.ID),
			).Error("gateway.record_usage_failed", zap.Error(err))
		}
	})
}
