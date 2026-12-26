package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/content"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"

	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
)

const cyberSessionOpsRecordedKey = "ops_cyber_session_block_recorded"
const openAISafetyRecordedKey = "ops_openai_safety_recorded"
const cyberPolicyRecordedKey = "ops_cyber_recorded"

// cyberPolicyOpsErrorMeta carries request-scoped fields captured outside the
// async goroutine for building the cyber ops_error_logs entry.
type cyberPolicyOpsErrorMeta struct {
	RequestID       string
	ClientRequestID string
	Platform        string
	Model           string
	RequestPath     string
	Stream          bool
	InboundEndpoint string
	UserAgent       string
	APIKeyPrefix    string
	UserID          int64
	APIKeyID        int64
	AccountID       int64
	GroupID         *int64
	ClientIP        string
	CreatedAt       time.Time
	SessionBlockKey string
}

// buildCyberPolicyOpsErrorEntry builds the ops_error_logs entry for an upstream
// cyber_policy hit. StatusCode mirrors what the codex client actually received
// (400 non-stream / 200 stream), per F6.
func buildCyberPolicyOpsErrorEntry(meta cyberPolicyOpsErrorMeta, mark *gatewaycore.CyberPolicyMark) *domain.OpsInsertErrorLogInput {
	rt := int16(domain.RequestTypeCyberBlocked)
	entry := &domain.OpsInsertErrorLogInput{
		RequestID:         meta.RequestID,
		ClientRequestID:   meta.ClientRequestID,
		Platform:          meta.Platform,
		Model:             meta.Model,
		RequestPath:       meta.RequestPath,
		Stream:            meta.Stream,
		InboundEndpoint:   meta.InboundEndpoint,
		RequestType:       &rt,
		UserAgent:         meta.UserAgent,
		APIKeyPrefix:      meta.APIKeyPrefix,
		ErrorPhase:        "request",
		ErrorType:         mark.EffectiveOpsErrorType(),
		Severity:          "P3",
		StatusCode:        mark.UpstreamStatus,
		IsBusinessLimited: true,
		ErrorMessage:      mark.EffectiveOpsErrorType() + ": " + content.RedactUpstreamPolicyEvidence(mark.Message),
		ErrorBody:         content.RedactUpstreamPolicyEvidence(mark.Body),
		ErrorSource:       "upstream_http",
		ErrorOwner:        "provider",
		CreatedAt:         meta.CreatedAt,
	}
	if meta.UserID > 0 {
		entry.UserID = &meta.UserID
	}
	if meta.APIKeyID > 0 {
		entry.APIKeyID = &meta.APIKeyID
	}
	if meta.AccountID > 0 {
		entry.AccountID = &meta.AccountID
	}
	entry.GroupID = meta.GroupID
	if meta.ClientIP != "" {
		entry.ClientIP = &meta.ClientIP
	}
	return entry
}

// 双语单串：网关客户端面向中英用户，且本错误无 i18n 协商通道。
const cyberSessionBlockedClientMsg = "该会话已被网络安全策略屏蔽，请开启新会话 / This session is blocked by cyber-security policy, please start a new session"

// buildCyberSessionBlockedOpsEntry builds the ops_error_logs entry for a request
// rejected locally by the cyber session block (F5a). Distinct error_type from
// upstream `cyber_policy`; never feeds moderation logs / violation counting
// (the request never reached upstream — see spec).
func buildCyberSessionBlockedOpsEntry(meta cyberPolicyOpsErrorMeta) *domain.OpsInsertErrorLogInput {
	rt := int16(domain.RequestTypeCyberBlocked)
	entry := &domain.OpsInsertErrorLogInput{
		RequestID:         meta.RequestID,
		ClientRequestID:   meta.ClientRequestID,
		Platform:          meta.Platform,
		Model:             meta.Model,
		RequestPath:       meta.RequestPath,
		Stream:            meta.Stream,
		InboundEndpoint:   meta.InboundEndpoint,
		RequestType:       &rt,
		UserAgent:         meta.UserAgent,
		APIKeyPrefix:      meta.APIKeyPrefix,
		ErrorPhase:        "request",
		ErrorType:         "cyber_policy_session_blocked",
		Severity:          "P3",
		StatusCode:        http.StatusForbidden,
		IsBusinessLimited: true,
		ErrorMessage:      "cyber_policy_session_blocked: request rejected locally by session block",
		ErrorSource:       "gateway_local",
		ErrorOwner:        "platform",
		CreatedAt:         meta.CreatedAt,
		// AccountID 有意不设：请求在账号选择前即被拒绝。
	}
	if meta.SessionBlockKey != "" {
		entry.ErrorBody = "session_block_key=" + meta.SessionBlockKey
	}
	if meta.UserID > 0 {
		entry.UserID = &meta.UserID
	}
	if meta.APIKeyID > 0 {
		entry.APIKeyID = &meta.APIKeyID
	}
	entry.GroupID = meta.GroupID
	if meta.ClientIP != "" {
		entry.ClientIP = &meta.ClientIP
	}
	return entry
}

// cyberSessionBlockFormat selects the per-endpoint error envelope for a locally
// blocked session (用户决策：兼容路径各自格式).
type cyberSessionBlockFormat int

const (
	cyberBlockFormatResponses cyberSessionBlockFormat = iota
	cyberBlockFormatChat
	cyberBlockFormatAnthropic
)

// rejectIfCyberSessionBlocked checks the session-block table BEFORE account
// selection. Returns true when the request was rejected (response already
// written + ops entry enqueued). Fail-open: disabled switch / empty key /
// store error → false.
func (h *OpenAIGatewayHandler) rejectIfCyberSessionBlocked(c *gin.Context, apiKey *domain.APIKey, body []byte, model string, format cyberSessionBlockFormat) bool {
	if h == nil || h.gatewayService == nil || apiKey == nil {
		return false
	}
	// 开关默认关：先走 ~ns 级缓存开关检查，再付出 key 派生(gjson+sha256)成本。
	if enabled, _ := h.gatewayService.CyberSessionBlockRuntime(c.Request.Context()); !enabled {
		return false
	}
	// 可信用户只审计：不读取会话屏蔽表，避免本地自动拦截。
	if h.gatewayService.CyberPolicyLogOnly(c.Request.Context(), apiKey) {
		return false
	}
	key := gatewaycore.CyberSessionBlockKey(apiKey.ID, c, body)
	if key == "" {
		return false
	}
	if !h.gatewayService.IsCyberSessionBlocked(c.Request.Context(), key) {
		return false
	}
	writeCyberSessionBlockedResponse(c, format)
	h.enqueueCyberSessionBlockedOpsEntry(c, apiKey, model, key)
	return true
}

func writeCyberSessionBlockedResponse(c *gin.Context, format cyberSessionBlockFormat) {
	ops.MarkResponseCommitted(c)
	if gatewaycore.StopOpenAICompactSSEKeepaliveCommitted(c) || (c.Writer.Written() && strings.HasPrefix(strings.ToLower(c.Writer.Header().Get("Content-Type")), "text/event-stream")) {
		ops.MarkOpsStreamError(c, "permission_error", cyberSessionBlockedClientMsg, http.StatusForbidden)
		if format == cyberBlockFormatResponses || inboundIsResponses(c) {
			writeResponsesFailedSSEWithCode(c, "permission_error", "session_blocked_by_cyber_policy", cyberSessionBlockedClientMsg)
		} else if format == cyberBlockFormatAnthropic {
			c.SSEvent("error", gin.H{"type": "error", "error": gin.H{"type": "permission_error", "message": cyberSessionBlockedClientMsg}})
			c.Writer.Flush()
		} else {
			payload, _ := json.Marshal(gin.H{"error": gin.H{"type": "permission_error", "code": "session_blocked_by_cyber_policy", "message": cyberSessionBlockedClientMsg}})
			_, _ = fmt.Fprintf(c.Writer, "data: %s\n\n", payload)
			c.Writer.Flush()
		}
		return
	}
	switch format {
	case cyberBlockFormatAnthropic:
		c.JSON(http.StatusForbidden, gin.H{"type": "error", "error": gin.H{
			"type":    "permission_error",
			"message": cyberSessionBlockedClientMsg,
		}})
	default: // cyberBlockFormatResponses 与 cyberBlockFormatChat：同构的 OpenAI error envelope
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{
			"type":    "permission_error",
			"code":    "session_blocked_by_cyber_policy",
			"message": cyberSessionBlockedClientMsg,
		}})
	}
}

// enqueueCyberSessionBlockedOpsEntry captures request meta and enqueues the
// ops_error_logs entry for a locally blocked request.
func (h *OpenAIGatewayHandler) enqueueCyberSessionBlockedOpsEntry(c *gin.Context, apiKey *domain.APIKey, model string, sessionBlockKey string) {
	if h.opsService == nil {
		return
	}
	meta := cyberPolicyOpsErrorMeta{Model: model, InboundEndpoint: GetInboundEndpoint(c), CreatedAt: time.Now(), SessionBlockKey: sessionBlockKey}
	meta.RequestID = c.Writer.Header().Get("X-Request-Id")
	if c.Request != nil && c.Request.URL != nil {
		meta.RequestPath = c.Request.URL.Path
	}
	if v, ok := c.Get(opsStreamKey); ok {
		if b, ok := v.(bool); ok {
			meta.Stream = b
		}
	}
	requestCtx := context.Background()
	if c.Request != nil {
		requestCtx = c.Request.Context()
	}
	meta.Platform = resolveOpsPlatform(requestCtx, apiKey, guessPlatformFromPath(meta.RequestPath))
	if c.Request != nil {
		meta.ClientRequestID, _ = c.Request.Context().Value(ctxkey.ClientRequestID).(string)
		meta.UserAgent = c.GetHeader("User-Agent")
		meta.ClientIP = strings.TrimSpace(ip.GetClientIP(c))
	}
	meta.APIKeyID = apiKey.ID
	meta.GroupID = apiKey.GroupID
	meta.APIKeyPrefix = keyPrefix(apiKey.Key, 8)
	if apiKey.User != nil {
		meta.UserID = apiKey.User.ID
	}
	enqueueOpsErrorLog(h.opsService, buildCyberSessionBlockedOpsEntry(meta))
	c.Set(cyberSessionOpsRecordedKey, true)
}

// recordCyberPolicyIfMarked 在 gateway forward 返回后检查 cyber 标记，异步写风控日志/邮件，
// 仅在 forward 出错且无结果时按已观测用量补写一条记录。标记由 gateway 设置。
// 当前请求已发给用户，本方法只做事后记录，不影响响应。forwardErrored 为 true 时才写用量行，
// 避免与正常 RecordUsage(forward 成功路径)重复。每请求至多记录一次。
func (h *OpenAIGatewayHandler) recordCyberPolicyIfMarked(c *gin.Context, apiKey *domain.APIKey, account *domain.Account, subscription *domain.UserSubscription, model string, forwardErrored bool, cyberBlockKey string, channelFields appbilling.ChannelUsageFields, requestPayloadHash string) {
	var usageCtx context.Context
	if c.Request != nil {
		usageCtx = c.Request.Context()
	}
	h.recordCyberPolicyIfMarkedWithUsageContext(usageCtx, c, apiKey, account, subscription, model, forwardErrored, cyberBlockKey, channelFields, requestPayloadHash)
}

func (h *OpenAIGatewayHandler) recordCyberPolicyIfMarkedWithUsageContext(usageCtx context.Context, c *gin.Context, apiKey *domain.APIKey, account *domain.Account, subscription *domain.UserSubscription, model string, forwardErrored bool, cyberBlockKey string, channelFields appbilling.ChannelUsageFields, requestPayloadHash string, requestBodies ...[]byte) {
	var body []byte
	if len(requestBodies) > 0 {
		body = requestBodies[0]
	}
	mark := gatewaycore.GetOpsCyberPolicy(c)
	if mark == nil {
		h.recordOpenAISafetyIfMarked(c, apiKey, account, model, body)
		return
	}
	if c.GetBool(cyberPolicyRecordedKey) {
		return
	}
	c.Set(cyberPolicyRecordedKey, true)
	model = clientRequestedModel(c, model)

	requestID := c.Writer.Header().Get("X-Request-Id")
	var userID, apiKeyID int64
	var userEmail, apiKeyName, groupName string
	var groupID *int64
	if apiKey != nil {
		apiKeyID = apiKey.ID
		apiKeyName = apiKey.Name
		groupID = apiKey.GroupID
		if apiKey.User != nil {
			userID = apiKey.User.ID
			userEmail = apiKey.User.Email
		}
		if apiKey.Group != nil {
			groupName = apiKey.Group.Name
		}
	}
	inboundEndpoint := GetInboundEndpoint(c)
	upstreamEndpoint := ""
	var accountID int64
	if account != nil {
		accountID = account.ID
		upstreamEndpoint = resolveOpenAIUpstreamEndpoint(c, account, nil)
	}
	stream := false
	if v, ok := c.Get(opsStreamKey); ok {
		if b, ok := v.(bool); ok {
			stream = b
		}
	}
	cmSvc := h.contentModerationService
	gwSvc := h.gatewayService
	opsSvc := h.opsService
	apiKeySvc := h.apiKeyService
	requestPath := ""
	if c.Request != nil && c.Request.URL != nil {
		requestPath = c.Request.URL.Path
	}
	requestCtx := context.Background()
	if c.Request != nil {
		requestCtx = c.Request.Context()
	}
	platform := resolveOpsPlatform(requestCtx, apiKey, guessPlatformFromPath(requestPath))
	logOnly := gwSvc != nil && gwSvc.CyberPolicyLogOnly(requestCtx, apiKey)
	var clientRequestID, userAgent, clientIPStr string
	if c.Request != nil {
		clientRequestID, _ = c.Request.Context().Value(ctxkey.ClientRequestID).(string)
		userAgent = c.GetHeader("User-Agent")
		clientIPStr = strings.TrimSpace(ip.GetClientIP(c))
	}
	// Snapshot request-scoped data before the asynchronous writer starts.
	sessionID := gatewaycore.ExtractClientSessionID(c)
	nativeCompactionV2 := gatewaycore.IsOpenAINativeCompactionV2(c)
	apiKeyPrefix := ""
	if apiKey != nil {
		apiKeyPrefix = keyPrefix(apiKey.Key, 8)
	}
	opsMeta := cyberPolicyOpsErrorMeta{
		RequestID:       requestID,
		ClientRequestID: clientRequestID,
		Platform:        platform,
		Model:           model,
		RequestPath:     requestPath,
		Stream:          stream,
		InboundEndpoint: inboundEndpoint,
		UserAgent:       userAgent,
		APIKeyPrefix:    apiKeyPrefix,
		UserID:          userID,
		APIKeyID:        apiKeyID,
		AccountID:       accountID,
		GroupID:         groupID,
		ClientIP:        clientIPStr,
		CreatedAt:       time.Now(),
	}
	if gwSvc != nil && cyberBlockKey != "" && !logOnly {
		blockCtx, cancel := context.WithTimeout(context.WithoutCancel(requestCtx), 500*time.Millisecond)
		gwSvc.MarkCyberSessionBlocked(blockCtx, cyberBlockKey)
		cancel()
	}
	prompt := ""
	if cmSvc != nil {
		prompt = content.ExtractPostModerationAuditText(content.InferContentModerationProtocol(inboundEndpoint, body), body)
	}
	accountPlatform := ""
	if account != nil {
		accountPlatform = account.Platform
	}
	provider := mark.EffectiveProvider(accountPlatform)
	h.submitUsageRecordTask(usageCtx, func(ctx context.Context) {
		if forwardErrored && gwSvc != nil {
			gwSvc.RecordCyberPolicyUsageLog(ctx, gatewaycore.CyberPolicyUsageInput{
				APIKey:             apiKey,
				Account:            account,
				Subscription:       subscription,
				RequestID:          requestID,
				Model:              model,
				Stream:             stream,
				InputTokens:        mark.UpstreamInTok,
				OutputTokens:       mark.UpstreamOutTok,
				ReasoningTokens:    mark.ReasoningTokens,
				InboundEndpoint:    inboundEndpoint,
				UpstreamEndpoint:   upstreamEndpoint,
				UserAgent:          userAgent,
				IPAddress:          clientIPStr,
				SessionID:          sessionID,
				RequestPayloadHash: requestPayloadHash,
				APIKeyService:      apiKeySvc,
				NativeCompactionV2: nativeCompactionV2,
				ChannelUsageFields: channelFields,
			})
		}

		if cmSvc != nil {
			cmSvc.RecordCyberPolicyEvent(ctx, content.CyberPolicyRecordInput{
				Provider: provider, Action: mark.EffectiveAction(), Category: mark.EffectiveCategory(), Prompt: prompt,
				RequestID:       requestID,
				UserID:          userID,
				UserEmail:       userEmail,
				APIKeyID:        apiKeyID,
				APIKeyName:      apiKeyName,
				GroupID:         groupID,
				GroupName:       groupName,
				Endpoint:        inboundEndpoint,
				Model:           model,
				UpstreamMessage: mark.Message,
				UpstreamBody:    mark.Body,
				UpstreamStatus:  mark.UpstreamStatus,
				UpstreamInTok:   mark.UpstreamInTok,
				UpstreamOutTok:  mark.UpstreamOutTok,
				LogOnly:         logOnly,
			})
		}
		if opsSvc != nil {
			enqueueOpsErrorLog(opsSvc, buildCyberPolicyOpsErrorEntry(opsMeta, mark))
		}
	})
}

// clearCyberPolicyTurnState resets the cyber mark and the per-request recorded
// guard. WS-only: called at the END of AfterTurn, after recordCyberPolicyIfMarked
// and RecordUsage (which reads CyberBlocked) have both consumed the mark.
func clearCyberPolicyTurnState(c *gin.Context) {
	clearCyberPolicyAttemptState(c, true)
}

func clearCyberPolicyAttemptState(c *gin.Context, resetRecorded bool) {
	if c == nil {
		return
	}
	gatewaycore.ClearOpsCyberPolicy(c)
	gatewayprotocol.ClearOpsOpenAISafety(c)
	gatewaycore.ClearOpenAIVerificationRecommendation(c)
	if resetRecorded {
		c.Set(cyberPolicyRecordedKey, false)
		c.Set(openAISafetyRecordedKey, false)
	}
}

func summarizeWSCloseErrorForLog(err error) (string, string) {
	if err == nil {
		return "-", "-"
	}
	statusCode := coderws.CloseStatus(err)
	if statusCode == -1 {
		return "-", "-"
	}
	closeStatus := fmt.Sprintf("%d(%s)", int(statusCode), statusCode.String())
	closeReason := "-"
	var closeErr coderws.CloseError
	if errors.As(err, &closeErr) {
		reason := strings.TrimSpace(closeErr.Reason)
		if reason != "" {
			closeReason = reason
		}
	}
	return closeStatus, closeReason
}

func (h *OpenAIGatewayHandler) recordOpenAISafetyIfMarked(c *gin.Context, apiKey *domain.APIKey, account *domain.Account, model string, requestBody []byte) {
	if h == nil || c == nil || gatewaycore.GetOpsCyberPolicy(c) != nil {
		return
	}
	mark := gatewayprotocol.GetOpsOpenAISafety(c)
	if mark == nil {
		return
	}
	if c.GetBool(openAISafetyRecordedKey) {
		return
	}
	c.Set(openAISafetyRecordedKey, true)
	cmSvc := h.contentModerationService
	if cmSvc == nil {
		return
	}
	requestCtx := context.Background()
	if c.Request != nil {
		requestCtx = c.Request.Context()
	}
	routeModel := model
	model = clientRequestedModel(c, model)
	requestID := c.Writer.Header().Get("X-Request-Id")
	inboundEndpoint := GetInboundEndpoint(c)
	upstreamModel := strings.TrimSpace(c.GetString(ops.OpsUpstreamModelKey))
	if upstreamModel == "" && account != nil {
		upstreamModel = account.GetMappedModel(routeModel)
	}
	imageGeneration := gatewaycore.IsExplicitImageGenerationIntent(inboundEndpoint, model, requestBody)
	promptExcerpt := content.ExtractPostModerationAuditText(
		content.InferContentModerationProtocol(inboundEndpoint, requestBody),
		requestBody,
	)
	in := content.OpenAISafetyRecordInput{
		RequestID:         requestID,
		LogOnly:           h.gatewayService.CyberPolicyLogOnly(requestCtx, apiKey),
		Endpoint:          inboundEndpoint,
		Model:             model,
		UpstreamModel:     upstreamModel,
		IsImageGeneration: imageGeneration,
		Prompt:            promptExcerpt,
		Category:          mark.Category,
		UpstreamStatus:    mark.UpstreamStatus,
		UpstreamType:      mark.ErrorType,
		UpstreamCode:      mark.Code,
		UpstreamMessage:   mark.Message,
		UpstreamBody:      mark.Body,
		UpstreamRequestID: mark.UpstreamRequestID,
	}
	if apiKey != nil {
		in.UserID = apiKey.UserID
		in.APIKeyID = apiKey.ID
		in.APIKeyName = apiKey.Name
		if apiKey.GroupID != nil {
			gid := *apiKey.GroupID
			in.GroupID = &gid
		}
		if apiKey.User != nil {
			in.UserID = apiKey.User.ID
			in.UserEmail = apiKey.User.Email
		}
		if apiKey.Group != nil {
			in.GroupName = apiKey.Group.Name
		}
	}
	if account != nil {
		in.Provider = account.Platform
	}
	cmSvc.SubmitOpenAISafetyEvent(requestCtx, in)
}
