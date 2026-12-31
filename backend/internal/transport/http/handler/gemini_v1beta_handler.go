package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	appgemini "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/gemini"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/googleapi"
	pkghttputil "github.com/DR-lin-eng/sub2api-no2api/internal/shared/httputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// geminiCLITmpDirRegex 用于从 Gemini CLI 请求体中提取 tmp 目录的哈希值
// 匹配格式: /Users/xxx/.gemini/tmp/[64位十六进制哈希]
var geminiCLITmpDirRegex = regexp.MustCompile(`/\.gemini/tmp/([A-Fa-f0-9]{64})`)

// GeminiV1BetaListModels proxies:
// GET /v1beta/models
func (h *GatewayHandler) GeminiV1BetaListModels(c *gin.Context) {
	apiKey, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		googleError(c, http.StatusUnauthorized, "Invalid API key")
		return
	}
	listQuery, err := appgemini.ParseGeminiListModelsQuery(c.Query("pageSize"), c.Query("pageToken"))
	if err != nil {
		googleError(c, http.StatusBadRequest, err.Error())
		return
	}
	// 检查平台：优先使用强制平台（/antigravity 路由），否则要求 gemini 分组（composite 分组允许路由到 antigravity）
	forcePlatform, hasForcePlatform := middleware.GetForcePlatformFromContext(c)
	effectivePlatform := effectiveAPIKeyPlatform(c, apiKey)
	if !hasForcePlatform && effectivePlatform != domain.PlatformGemini &&
		!servesCompositeAntigravityGemini(apiKey, effectivePlatform) {
		googleError(c, http.StatusBadRequest, "API key group platform is not gemini")
		return
	}

	// 强制 antigravity 模式：返回 antigravity 支持的模型列表
	if forcePlatform == domain.PlatformAntigravity {
		c.JSON(http.StatusOK, antigravity.FallbackGeminiModelsList())
		return
	}

	if effectivePlatform == domain.PlatformGemini && !hasForcePlatform && len(apiKey.GroupBindings) <= 1 &&
		(apiKey.Group == nil || apiKey.Group.Platform == domain.PlatformGemini) &&
		(apiKey.Group == nil || !apiKey.Group.CustomModelsListEnabled() || apiKey.Group.ModelAllowlistEnabled()) {
		ctx, ids, err := h.geminiCompatService.PrepareGeminiModelsMetadata(c.Request.Context(), apiKey.GroupID)
		c.Request = c.Request.WithContext(ctx)
		if err == nil && len(ids) > 0 {
			if apiKey.Group != nil && apiKey.Group.ModelAllowlistEnabled() {
				ids = apiKey.Group.ModelAllowlist.FilterForListing(ids)
			}
			models := make([]gemini.Model, 0, len(ids))
			for _, id := range ids {
				models = append(models, gemini.FallbackModel(id))
			}
			c.JSON(http.StatusOK, gemini.ModelsListResponse{Models: models})
			return
		}
	}

	if models, ok := customGeminiModelsList(apiKey.Group); ok {
		c.JSON(http.StatusOK, models)
		return
	}

	priorityAdmissionEnabled := metadataPriorityAdmissionEnabled(c, h.concurrencyHelper)
	if priorityAdmissionEnabled {
		authSubject, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok {
			googleError(c, http.StatusInternalServerError, "User context not found")
			return
		}
		userRelease, err := acquireMetadataUserSlot(c, h.concurrencyHelper, authSubject)
		if err != nil {
			status, _, message := concurrencyErrorResponse(err, "user")
			googleError(c, status, message)
			return
		}
		if userRelease != nil {
			defer userRelease()
		}
	}

	account, accountRelease, err := h.selectGeminiMetadataAccount(c, apiKey.GroupID, priorityAdmissionEnabled)
	if err != nil && account != nil {
		status, _, message := concurrencyErrorResponse(err, "account")
		googleError(c, status, message)
		return
	}
	if err != nil {
		if errors.Is(err, appscheduler.ErrPriorityAdmissionUnavailable) {
			googleError(c, http.StatusServiceUnavailable, "Service temporarily unavailable, please retry later")
			return
		}
		// 没有 gemini 账户，检查是否有 antigravity 账户可用
		hasAntigravity, _ := h.geminiCompatService.HasAntigravityAccounts(c.Request.Context(), apiKey.GroupID)
		if hasAntigravity {
			// antigravity 账户使用静态模型列表
			c.JSON(http.StatusOK, gemini.FallbackModelsList())
			return
		}
		markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
		googleError(c, http.StatusServiceUnavailable, "No available Gemini accounts: "+err.Error())
		return
	}
	if accountRelease != nil {
		defer accountRelease()
	}

	res, err := h.geminiCompatService.ForwardListModelsWithQuery(c.Request.Context(), account, listQuery)
	if err != nil {
		googleError(c, http.StatusBadGateway, err.Error())
		return
	}
	if shouldFallbackGeminiModels(res) {
		c.JSON(http.StatusOK, gemini.FallbackModelsList())
		return
	}
	writeUpstreamResponse(c, res)
}

func customGeminiModelsList(group *domain.Group) (gemini.ModelsListResponse, bool) {
	if group == nil {
		return gemini.ModelsListResponse{}, false
	}
	modelIDs := group.ModelsListConfig.Models
	if group.ModelAllowlistEnabled() {
		modelIDs = group.ModelAllowlist.FilterForListing(defaultModelIDsForPlatform(domain.PlatformGemini))
	} else if !group.CustomModelsListEnabled() {
		return gemini.ModelsListResponse{}, false
	}
	models := make([]gemini.Model, 0, len(modelIDs))
	for _, modelID := range modelIDs {
		models = append(models, gemini.FallbackModel(modelID))
	}
	return gemini.ModelsListResponse{Models: models}, true
}

// GeminiV1BetaGetModel proxies:
// GET /v1beta/models/{model}
func (h *GatewayHandler) GeminiV1BetaGetModel(c *gin.Context) {
	apiKey, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		googleError(c, http.StatusUnauthorized, "Invalid API key")
		return
	}
	// 检查平台：优先使用强制平台（/antigravity 路由），否则要求 gemini 分组（composite 分组允许路由到 antigravity）
	forcePlatform, hasForcePlatform := middleware.GetForcePlatformFromContext(c)
	effectivePlatform := effectiveAPIKeyPlatform(c, apiKey)
	if !hasForcePlatform && effectivePlatform != domain.PlatformGemini &&
		!servesCompositeAntigravityGemini(apiKey, effectivePlatform) {
		googleError(c, http.StatusBadRequest, "API key group platform is not gemini")
		return
	}

	modelName := strings.TrimSpace(c.Param("model"))
	if modelName == "" {
		googleError(c, http.StatusBadRequest, "Missing model in URL")
		return
	}
	if !appgemini.IsSafeGeminiModelPathSegment(modelName) {
		googleError(c, http.StatusBadRequest, "Invalid model in URL")
		return
	}
	if resolvedModel, ok := approuting.ResolvedUpstreamModelFromContext(c.Request.Context()); ok && strings.TrimSpace(resolvedModel) != "" {
		modelName = strings.TrimSpace(resolvedModel)
	}
	if !hasForcePlatform && servesCompositeAntigravityGemini(apiKey, effectivePlatform) && !isAntigravityGeminiModel(modelName) {
		googleError(c, http.StatusBadRequest, "API key group platform is not gemini")
		return
	}

	// 强制 antigravity 模式或 composite 路由到 antigravity：返回 antigravity 模型信息
	if forcePlatform == domain.PlatformAntigravity || effectivePlatform == domain.PlatformAntigravity {
		c.JSON(http.StatusOK, antigravity.FallbackGeminiModel(modelName))
		return
	}

	if effectivePlatform == domain.PlatformGemini && !hasForcePlatform && len(apiKey.GroupBindings) <= 1 &&
		(apiKey.Group == nil || apiKey.Group.Platform == domain.PlatformGemini) {
		ctx, ids, err := h.geminiCompatService.PrepareGeminiModelsMetadata(c.Request.Context(), apiKey.GroupID)
		c.Request = c.Request.WithContext(ctx)
		if err == nil && len(ids) > 0 {
			if appgemini.DeclaredGeminiModelsCover(ids, modelName) {
				c.JSON(http.StatusOK, gemini.FallbackModel(modelName))
			} else {
				googleError(c, http.StatusNotFound, "models/"+modelName+" is not found")
			}
			return
		}
	}

	priorityAdmissionEnabled := metadataPriorityAdmissionEnabled(c, h.concurrencyHelper)
	if priorityAdmissionEnabled {
		authSubject, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok {
			googleError(c, http.StatusInternalServerError, "User context not found")
			return
		}
		userRelease, err := acquireMetadataUserSlot(c, h.concurrencyHelper, authSubject)
		if err != nil {
			status, _, message := concurrencyErrorResponse(err, "user")
			googleError(c, status, message)
			return
		}
		if userRelease != nil {
			defer userRelease()
		}
	}

	account, accountRelease, err := h.selectGeminiMetadataAccount(c, apiKey.GroupID, priorityAdmissionEnabled)
	if err != nil && account != nil {
		status, _, message := concurrencyErrorResponse(err, "account")
		googleError(c, status, message)
		return
	}
	if err != nil {
		if errors.Is(err, appscheduler.ErrPriorityAdmissionUnavailable) {
			googleError(c, http.StatusServiceUnavailable, "Service temporarily unavailable, please retry later")
			return
		}
		// 没有 gemini 账户，检查是否有 antigravity 账户可用
		hasAntigravity, _ := h.geminiCompatService.HasAntigravityAccounts(c.Request.Context(), apiKey.GroupID)
		if hasAntigravity {
			// antigravity 账户使用静态模型信息
			c.JSON(http.StatusOK, gemini.FallbackModel(modelName))
			return
		}
		markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
		googleError(c, http.StatusServiceUnavailable, "No available Gemini accounts: "+err.Error())
		return
	}
	if accountRelease != nil {
		defer accountRelease()
	}

	res, err := h.geminiCompatService.ForwardAIStudioGET(c.Request.Context(), account, "/v1beta/models/"+modelName)
	if err != nil {
		googleError(c, http.StatusBadGateway, err.Error())
		return
	}
	if shouldFallbackGeminiModel(modelName, res) {
		c.JSON(http.StatusOK, gemini.FallbackModel(modelName))
		return
	}
	writeUpstreamResponse(c, res)
}

// GeminiV1BetaModels proxies Gemini native REST endpoints like:
// POST /v1beta/models/{model}:generateContent
// POST /v1beta/models/{model}:streamGenerateContent?alt=sse
func (h *GatewayHandler) GeminiV1BetaModels(c *gin.Context) {
	apiKey, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		googleError(c, http.StatusUnauthorized, "Invalid API key")
		return
	}
	authSubject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		googleError(c, http.StatusInternalServerError, "User context not found")
		return
	}
	reqLog := requestLogger(
		c,
		"handler.gemini_v1beta.models",
		zap.Int64("user_id", authSubject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID),
	)

	// 检查平台：优先使用强制平台（/antigravity 路由，中间件已设置 request.Context），否则要求 gemini 分组（composite 分组允许路由到 antigravity）
	effectivePlatform := effectiveAPIKeyPlatform(c, apiKey)
	if !middleware.HasForcePlatform(c) {
		if effectivePlatform != domain.PlatformGemini &&
			!servesCompositeAntigravityGemini(apiKey, effectivePlatform) {
			googleError(c, http.StatusBadRequest, "API key group platform is not gemini")
			return
		}
	}

	interaction := c.FullPath() == EndpointGeminiInteractions || c.Request.URL.Path == EndpointGeminiInteractions
	var modelName, action string
	var body []byte
	var err error
	if interaction {
		if effectivePlatform != domain.PlatformGemini || middleware.HasForcePlatform(c) {
			googleError(c, 400, "Interactions API is only supported for Gemini")
			return
		}
		body, err = pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		if err == nil {
			modelName, err = parseGeminiInteraction(body)
			if err != nil {
				googleError(c, http.StatusBadRequest, err.Error())
				return
			}
		}
		action = "interactions"
	} else {
		modelName, action, err = parseGeminiModelAction(strings.TrimPrefix(c.Param("modelAction"), "/"))
		if err != nil {
			googleError(c, http.StatusNotFound, err.Error())
			return
		}
		if !appgemini.IsSafeGeminiModelPathSegment(modelName) {
			googleError(c, http.StatusBadRequest, "Invalid model in URL")
			return
		}
		body, err = pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
	}
	urlModel := modelName
	if resolvedModel, ok := approuting.ResolvedUpstreamModelFromContext(c.Request.Context()); ok && strings.TrimSpace(resolvedModel) != "" {
		modelName = strings.TrimSpace(resolvedModel)
	}
	if !middleware.HasForcePlatform(c) && servesCompositeAntigravityGemini(apiKey, effectivePlatform) && !isAntigravityGeminiModel(modelName) {
		googleError(c, http.StatusBadRequest, "API key group platform is not gemini")
		return
	}

	stream := action == "streamGenerateContent" || (interaction && gjson.GetBytes(body, "stream").Bool())
	reqLog = reqLog.With(zap.String("model", modelName), zap.String("action", action), zap.Bool("stream", stream))

	if err != nil {
		if maxErr, ok := extractMaxBytesError(err); ok {
			googleError(c, http.StatusRequestEntityTooLarge, buildBodyTooLargeMessage(maxErr.Limit))
			return
		}
		if handleRequestBodyReadError(c, err) {
			return
		}
		status, message := requestBodyReadFailure(requestLogger(c, "handler.request_body"), c.Request, err)
		googleError(c, status, message)
		return
	}
	if len(body) == 0 {
		googleError(c, http.StatusBadRequest, "Request body is empty")
		return
	}
	h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(body)))

	setOpsRequestContext(c, modelName, stream)
	setOpsEndpointContext(c, "", int16(domain.RequestTypeFromLegacy(stream, false)))
	pricingCtx, pricingAt := appscheduler.WithGatewayTokenRequestPricing(c.Request.Context())
	c.Request = c.Request.WithContext(pricingCtx)

	if decision := h.checkSecurityAudit(c, reqLog, apiKey, authSubject, domain.ContentModerationProtocolGemini, modelName, body); decision != nil && !decision.AllowNextStage {
		googleSecurityAuditError(c, decision)
		return
	}

	// 解析渠道级模型映射
	channelMapping, _ := h.gatewayService.ResolveChannelMappingAndRestrict(c.Request.Context(), apiKey.GroupID, modelName)
	reqModel := modelName // 保存映射前的原始模型名
	if action != "countTokens" && geminiImageGenerationRejected(c, apiKey, body, urlModel, reqModel, channelMapping.MappedModel) {
		googleError(c, http.StatusBadRequest, gatewayprotocol.ImageGenerationPermissionMessage())
		return
	}
	if channelMapping.Mapped {
		modelName = channelMapping.MappedModel
	}

	// Get subscription (may be nil)
	subscription, _ := middleware.GetSubscriptionFromContext(c)

	// For Gemini native API, do not send Claude-style ping frames.
	geminiConcurrency := NewConcurrencyHelper(h.concurrencyHelper.concurrencyService, SSEPingFormatNone, 0)

	// 1) user concurrency slot
	streamStarted := false
	if h.errorPassthroughService != nil {
		errorpolicy.BindErrorPassthroughService(c, h.errorPassthroughService)
	}
	userReleaseFunc, err := geminiConcurrency.AcquireUserSlotWithWait(c, authSubject.UserID, authSubject.Concurrency, stream, &streamStarted)
	if err != nil {
		if shouldLogConcurrencyAcquireError(err) {
			reqLog.Warn("gemini.user_slot_acquire_failed", zap.Error(err))
		}
		status, _, message := concurrencyErrorResponse(err, "user")
		googleError(c, status, message)
		return
	}
	// 确保请求取消时也会释放槽位，避免长连接被动中断造成泄漏
	userReleaseFunc = wrapReleaseOnDone(c.Request.Context(), userReleaseFunc)
	if userReleaseFunc != nil {
		defer userReleaseFunc()
	}

	// 2) billing eligibility check (after wait)
	if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), apiKey.User, apiKey, apiKey.Group, subscription, gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)); err != nil {
		reqLog.Info("gemini.billing_eligibility_check_failed", zap.Error(err))
		status, _, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		googleError(c, status, message)
		return
	}

	inflightRelease, inflightErr := reserveInflightBalance(c.Request.Context(), h.billingCacheService, h.gatewayService, apiKey, subscription, tokenInflightEstimate(modelName, body))
	if inflightErr != nil {
		reqLog.Info("gemini.inflight_balance_reservation_rejected", zap.Error(inflightErr))
		status, _, message, retryAfter := billingErrorDetails(inflightErr)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		googleError(c, status, message)
		return
	}
	defer inflightRelease()

	// 3) select account (sticky session based on request body)
	// 优先使用 Gemini CLI 的会话标识（privileged-user-id + tmp 目录哈希）
	var cacheBinding *appgemini.GeminiCachedContentBinding
	if !interaction {
		cacheBinding, ok = h.resolveGeminiCachedContentBinding(c, apiKey, body)
	}
	if !ok {
		return
	}
	if cacheBinding != nil {
		if h.gatewayService.IsAccountModelRestrictedByChannel(c.Request.Context(), apiKey.GroupID, cacheBinding.Account, modelName) {
			cls := classifyChannelRestriction(c, modelName)
			googleError(c, cls.Status, cls.Message)
			return
		}
		body = cacheBinding.Body
	}

	var sessionKey, sessionHash string
	if interaction {
		sessionKey = buildGeminiInteractionSessionKey(apiKey.ID, reqModel, body)
	} else {
		sessionHash = extractGeminiCLISessionHash(c, body)
		if sessionHash == "" {
			sessionHash = appgemini.GenerateGeminiContentSessionHash(apiKey.ID, reqModel, body)
		}
		sessionKey = sessionHash
		if sessionHash != "" {
			sessionKey = "gemini:" + sessionHash
		}
	}
	if cacheBinding != nil {
		// A cache-bound request must reach the cache holder; session stickiness does not apply.
		sessionKey = ""
	}

	// 查询粘性会话绑定的账号 ID（用于检测账号切换）
	var sessionBoundAccountID int64
	if sessionKey != "" {
		sessionBoundAccountID, _ = h.gatewayService.GetCachedSessionAccountID(c.Request.Context(), apiKey.GroupID, sessionKey)
		if sessionBoundAccountID > 0 {
			prefetchedGroupID := int64(0)
			if apiKey.GroupID != nil {
				prefetchedGroupID = *apiKey.GroupID
			}
			ctx := domain.WithPrefetchedStickySession(c.Request.Context(), sessionBoundAccountID, prefetchedGroupID, h.metadataBridgeEnabled())
			c.Request = c.Request.WithContext(ctx)
		}
	}

	// === Gemini 内容摘要会话 Fallback 逻辑 ===
	// 当原有会话标识无效时（sessionBoundAccountID == 0），尝试基于内容摘要链匹配
	var geminiDigestChain string
	var geminiPrefixHash string
	var geminiSessionUUID string
	var matchedDigestChain string
	useDigestFallback := !interaction && sessionBoundAccountID == 0 && cacheBinding == nil

	if useDigestFallback {
		// 解析 Gemini 请求体
		var geminiReq antigravity.GeminiRequest
		if err := json.Unmarshal(body, &geminiReq); err == nil && len(geminiReq.Contents) > 0 {
			// 生成摘要链
			geminiDigestChain = appgemini.BuildGeminiDigestChain(&geminiReq)
			if geminiDigestChain != "" {
				// 生成前缀 hash
				userAgent := c.GetHeader("User-Agent")
				clientIP := ip.GetClientIP(c)
				platform := ""
				if apiKey.Group != nil {
					platform = apiKey.Group.Platform
				}
				geminiPrefixHash = appgemini.GenerateGeminiPrefixHash(
					authSubject.UserID,
					apiKey.ID,
					clientIP,
					userAgent,
					platform,
					modelName,
				)

				// 查找会话
				foundUUID, foundAccountID, foundMatchedChain, found := h.gatewayService.FindGeminiSession(
					c.Request.Context(),
					derefGroupID(apiKey.GroupID),
					geminiPrefixHash,
					geminiDigestChain,
				)
				if found {
					matchedDigestChain = foundMatchedChain
					sessionBoundAccountID = foundAccountID
					geminiSessionUUID = foundUUID
					reqLog.Info("gemini.digest_fallback_matched",
						zap.String("session_uuid_prefix", safeShortPrefix(foundUUID, 8)),
						zap.Int64("account_id", foundAccountID),
						zap.String("digest_chain", truncateDigestChain(geminiDigestChain)),
					)

					// 关键：如果原 sessionKey 为空，使用 prefixHash + uuid 作为 sessionKey
					// 这样 SelectAccountWithLoadAwareness 的粘性会话逻辑会优先使用匹配到的账号
					if sessionKey == "" {
						sessionKey = appgemini.GenerateGeminiDigestSessionKey(geminiPrefixHash, foundUUID)
					}
					c.Request = c.Request.WithContext(domain.WithPrefetchedStickySession(c.Request.Context(), foundAccountID, derefGroupID(apiKey.GroupID), h.metadataBridgeEnabled()))
				} else {
					// 生成新的会话 UUID
					geminiSessionUUID = uuid.New().String()
					// 为新会话也生成 sessionKey（用于后续请求的粘性会话）
					if sessionKey == "" {
						sessionKey = appgemini.GenerateGeminiDigestSessionKey(geminiPrefixHash, geminiSessionUUID)
					}
				}
			}
		}
	}

	// 判断是否真的绑定了粘性会话：有 sessionKey 且已经绑定到某个账号
	hasBoundSession := sessionKey != "" && sessionBoundAccountID > 0
	cleanedForUnknownBinding := false
	var cleanedGeminiBody []byte
	cleanSignature := false

	fs := NewFailoverState(h.maxAccountSwitchesGemini, hasBoundSession)
	fs.SetBoundAccountID(sessionBoundAccountID)
	sticky := h.gatewayService.NewForwardStickySession(sessionKey)
	defer sticky.Rollback(c.Request.Context())

	// 单账号分组提前设置 SingleAccountRetry 标记，让 Service 层首次 503 就不设模型限流标记。
	// 避免单账号分组收到 503 (MODEL_CAPACITY_EXHAUSTED) 时设 29s 限流，导致后续请求连续快速失败。
	if !interaction {
		c.Request = c.Request.WithContext(h.gatewayService.WithSingleAntigravityAccountGroupProbe(c.Request.Context(), apiKey.GroupID))
	}
	var skippedIncompatible *atomic.Bool
	if interaction {
		ctx, skipped := gatewaycore.WithGeminiInteractionSelection(c.Request.Context())
		skippedIncompatible = skipped
		c.Request = c.Request.WithContext(ctx)
	}

	for {
		c.Request = c.Request.WithContext(h.gatewayService.WithImageScheduling(c.Request.Context(), modelName))
		if cacheBinding != nil {
			if _, failed := fs.FailedAccountIDs[cacheBinding.Account.ID]; failed {
				// Never switch accounts: the explicit cache exists only on its holder.
				if fs.LastFailoverErr == nil {
					googleError(c, http.StatusServiceUnavailable, appgemini.ErrGeminiCachedContentUnavailable.Error())
				} else {
					h.handleGeminiFailoverExhausted(c, fs.LastFailoverErr)
				}
				return
			}
		}
		var selection *appscheduler.AccountSelectionResult
		if cacheBinding != nil {
			selection = h.geminiBoundCacheSelection(c.Request.Context(), cacheBinding.Account)
		} else {
			selection, err = h.gatewayService.SelectAccountWithLoadAwareness(sticky.SelectionContext(c.Request.Context()), apiKey.GroupID, sessionKey, modelName, fs.FailedAccountIDs, "", int64(0)) // Gemini 不使用会话限制
		}
		if err != nil {
			if failoverClientGone(c) {
				reqLog.Info("gemini.account_select_aborted_client_disconnected", zap.Error(err))
				return
			}
			if errors.Is(err, appscheduler.ErrPriorityAdmissionUnavailable) {
				googleError(c, http.StatusServiceUnavailable, "Service temporarily unavailable, please retry later")
				return
			}
			if !errors.Is(err, domain.ErrChannelModelRestricted) && interaction && skippedIncompatible.Load() && fs.LastFailoverErr == nil && errors.Is(err, domain.ErrNoAvailableAccounts) {
				googleError(c, http.StatusBadRequest, "No compatible Gemini accounts available for Interactions API")
				return
			}
			if len(fs.FailedAccountIDs) == 0 {
				diagPlatform := domain.PlatformGemini
				if p := effectiveAPIKeyPlatform(c, apiKey); p == domain.PlatformAntigravity {
					diagPlatform = domain.PlatformAntigravity
				}
				cls := classifySelectionError(c, c.Request.Context(), h.gatewayService, apiKey, modelName, modelName, diagPlatform, err)
				if !cls.ModelNotFound && cls.Status != http.StatusTooManyRequests {
					markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
					cls.Message = "No available Gemini accounts: " + err.Error()
				}
				cls = customizeCompositeNoAccountResponse(c, apiKey, err, cls)
				googleError(c, cls.Status, cls.Message)
				return
			}
			action := fs.HandleSelectionExhausted(c.Request.Context())
			switch action {
			case FailoverContinue:
				ctx := domain.WithSingleAccountRetry(c.Request.Context(), true, h.metadataBridgeEnabled())
				c.Request = c.Request.WithContext(ctx)
				continue
			case FailoverCanceled:
				failoverClientGone(c)
				return
			default: // FailoverExhausted
				h.handleGeminiFailoverExhausted(c, fs.LastFailoverErr)
				return
			}
		}
		account := selection.Account
		if interaction && !appgemini.IsGeminiInteractionsSupportedAccount(account) {
			if selection.Acquired && selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
			sticky.Failed(c.Request.Context(), account, modelName)
			if _, seen := fs.FailedAccountIDs[account.ID]; seen {
				googleError(c, 503, "No compatible Gemini accounts available for Interactions API")
				return
			}
			fs.ExcludeAccount(account.ID)
			skippedIncompatible.Store(true)
			continue
		}
		setOpsSelectedAccount(c, account.ID, account.Platform)

		// 检测账号切换：如果粘性会话绑定的账号与当前选择的账号不同，清除 thoughtSignature
		// 注意：Gemini 原生 API 的 thoughtSignature 与具体上游账号强相关；跨账号透传会导致 400。
		if !interaction && sessionBoundAccountID > 0 && sessionBoundAccountID != account.ID {
			reqLog.Info("gemini.sticky_session_account_switched",
				zap.Int64("from_account_id", sessionBoundAccountID),
				zap.Int64("to_account_id", account.ID),
				zap.Bool("clean_thought_signature", antigravityupstream.GeminiNativeAllowsDummy(account, modelName, body)),
			)
			cleanSignature = true
			sessionBoundAccountID = account.ID
		} else if !interaction && sessionKey != "" && sessionBoundAccountID == 0 && !cleanedForUnknownBinding && bytes.Contains(body, []byte(`"thoughtSignature"`)) {
			// 无缓存绑定但请求里已有 thoughtSignature：常见于缓存丢失/TTL 过期后，客户端继续携带旧签名。
			// 为避免第一次转发就 400，这里做一次确定性清理，让新账号重新生成签名链路。
			reqLog.Info("gemini.sticky_session_binding_missing",
				zap.Bool("clean_thought_signature", antigravityupstream.GeminiNativeAllowsDummy(account, modelName, body)),
			)
			cleanSignature = true
			cleanedForUnknownBinding = true
			sessionBoundAccountID = account.ID
		} else if sessionBoundAccountID == 0 {
			// 记录本次请求中首次选择到的账号，便于同一请求内 failover 时检测切换。
			sessionBoundAccountID = account.ID
		}

		// 4) account concurrency slot
		accountReleaseFunc := selection.ReleaseFunc
		if !selection.Acquired {
			if selection.WaitPlan == nil {
				markOpsRoutingCapacityLimited(c)
				googleError(c, http.StatusServiceUnavailable, "No available Gemini accounts")
				return
			}
			if h.concurrencyHelper.concurrencyService.PriorityAdmissionEnabledForRequest(c.Request.Context()) {
				accountReleaseFunc, err = geminiConcurrency.AcquireAccountSlotWithPriorityWaitTimeout(
					c,
					account.ID,
					selection.WaitPlan.MaxConcurrency,
					selection.WaitPlan.MaxWaiting,
					selection.WaitPlan.Timeout,
					int64(len(body)),
					stream,
					&streamStarted,
				)
				if err != nil {
					if shouldLogConcurrencyAcquireError(err) {
						reqLog.Warn("gemini.account_slot_priority_acquire_failed", zap.Int64("account_id", account.ID), zap.Error(err))
					}
					status, _, message := concurrencyErrorResponse(err, "account")
					googleError(c, status, message)
					return
				}
			} else {
				accountWaitCounted := false
				canWait, err := geminiConcurrency.IncrementAccountWaitCount(c.Request.Context(), account.ID, selection.WaitPlan.MaxWaiting)
				if err != nil {
					reqLog.Warn("gemini.account_wait_counter_increment_failed", zap.Int64("account_id", account.ID), zap.Error(err))
				} else if !canWait {
					reqLog.Info("gemini.account_wait_queue_full",
						zap.Int64("account_id", account.ID),
						zap.Int("max_waiting", selection.WaitPlan.MaxWaiting),
					)
					googleError(c, http.StatusTooManyRequests, "Too many pending requests, please retry later")
					return
				}
				if err == nil && canWait {
					accountWaitCounted = true
				}
				defer func() {
					if accountWaitCounted {
						geminiConcurrency.DecrementAccountWaitCount(c.Request.Context(), account.ID)
					}
				}()

				accountReleaseFunc, err = geminiConcurrency.AcquireAccountSlotWithWaitTimeout(
					c,
					account.ID,
					selection.WaitPlan.MaxConcurrency,
					selection.WaitPlan.Timeout,
					stream,
					&streamStarted,
				)
				if err != nil {
					reqLog.Warn("gemini.account_slot_acquire_failed", zap.Int64("account_id", account.ID), zap.Error(err))
					googleConcurrencyError(c, err, "account")
					return
				}
				if accountWaitCounted {
					geminiConcurrency.DecrementAccountWaitCount(c.Request.Context(), account.ID)
					accountWaitCounted = false
				}
			}
			if err := h.gatewayService.EnsureAccountSchedulableAfterWait(c.Request.Context(), apiKey.GroupID, sessionKey, account.ID); err != nil {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
				if errors.Is(err, gatewaycore.ErrAccountSchedulingChanged) {
					reqLog.Info("gemini.account_reschedule_after_wait", zap.Int64("account_id", account.ID))
					fs.ExcludeAccount(account.ID)
					continue
				}
				reqLog.Warn("gemini.account_recheck_after_wait_failed", zap.Int64("account_id", account.ID), zap.Error(err))
				googleError(c, http.StatusServiceUnavailable, "Account scheduling state is unavailable")
				return
			}
		}
		admissionCtx := appscheduler.ContextWithSelectionProfitGate(c.Request.Context(), selection)
		latest, vetoed, reason := h.gatewayService.GatewayProfitControlVetoLatest(admissionCtx, account)
		if vetoed {
			if accountReleaseFunc != nil {
				accountReleaseFunc()
			}
			reqLog.Debug("gemini.account_slot_profit_vetoed", zap.Int64("account_id", account.ID), zap.String("reason", reason))
			if fs.RecordProfitVeto(account.ID) == FailoverExhausted {
				reqLog.Warn("gemini.profit_veto_attempts_exhausted", zap.Int("profit_veto_count", fs.ProfitVetoCount()))
				markOpsRoutingCapacityLimited(c)
				googleError(c, http.StatusServiceUnavailable, profitVetoExhaustedMessage)
				return
			}
			continue
		}
		if interaction && !appgemini.IsGeminiInteractionsSupportedAccount(latest) {
			if accountReleaseFunc != nil {
				accountReleaseFunc()
			}
			skippedIncompatible.Store(true)
			fs.ExcludeAccount(account.ID)
			continue
		}
		account = latest
		selection.Account = latest
		// 账号槽位/等待计数需要在超时或断开时安全回收
		accountReleaseFunc = wrapReleaseOnDone(c.Request.Context(), accountReleaseFunc)

		if cacheBinding == nil {
			sticky.Admit(c.Request.Context(), selection)
		}
		// 5) forward (根据平台分流)
		var result *domain.ForwardResult
		requestCtx := c.Request.Context()
		if fs.SwitchCount > 0 {
			requestCtx = domain.WithAccountSwitchCount(requestCtx, fs.SwitchCount, h.metadataBridgeEnabled())
		}
		sessionGroupID := derefGroupID(apiKey.GroupID)
		attemptBody := body
		if cleanSignature && antigravityupstream.GeminiNativeAllowsDummy(account, modelName, body) {
			if cleanedGeminiBody == nil {
				cleanedGeminiBody = gatewayprotocol.CleanGeminiNativeThoughtSignatures(body)
			}
			attemptBody = cleanedGeminiBody
		}
		var nextInteractionID string
		if interaction {
			result, nextInteractionID, err = h.geminiCompatService.ForwardInteractions(requestCtx, c, account, modelName, stream, body)
		} else if account.Platform == domain.PlatformAntigravity && account.Type != domain.AccountTypeAPIKey {
			result, err = h.antigravityGatewayService.ForwardGemini(
				requestCtx,
				c,
				account,
				modelName,
				action,
				stream,
				attemptBody,
				hasBoundSession,
				antigravityupstream.WithForwardGeminiSession(sessionGroupID, sessionKey),
			)
		} else {
			result, err = h.geminiCompatService.ForwardNative(requestCtx, c, account, modelName, action, stream, attemptBody)
		}
		if accountReleaseFunc != nil {
			accountReleaseFunc()
		}
		if err != nil {
			var failoverErr *domain.UpstreamFailoverError
			if errors.As(err, &failoverErr) {
				if cacheBinding == nil {
					sticky.Failed(c.Request.Context(), account, modelName)
				}
				failoverAction := fs.HandleFailoverError(c.Request.Context(), h.gatewayService, account.ID, account.Platform, account.GetPoolModeRetryCount(), failoverErr)
				switch failoverAction {
				case FailoverContinue:
					continue
				case FailoverExhausted:
					h.handleGeminiFailoverExhausted(c, fs.LastFailoverErr)
					return
				case FailoverCanceled:
					failoverClientGone(c)
					return
				}
			}
			// ForwardNative already wrote the response unless the client disconnected.
			failoverClientGone(c)
			reqLog.Error("gemini.forward_failed", zap.Int64("account_id", account.ID), zap.Error(err))
			return
		}

		// 捕获请求信息（用于异步记录，避免在 goroutine 中访问 gin.Context）
		userAgent := c.GetHeader("User-Agent")
		clientIP := ip.GetClientIP(c)

		_, inBandFailure := ops.GetOpsStreamError(c)
		if cacheBinding == nil && (!interaction || (!inBandFailure && !result.ClientDisconnect)) {
			sticky.Commit(c.Request.Context(), account.ID)
			if nextInteractionID != "" {
				bindCtx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 5*time.Second)
				_ = h.gatewayService.BindStickySessionUnlessRebound(bindCtx, apiKey.GroupID, geminiInteractionStickyKey(apiKey.ID, nextInteractionID), account.ID, nil)
				cancel()
			}
		}
		// 保存 Gemini 内容摘要会话（用于 Fallback 匹配）
		if useDigestFallback && geminiDigestChain != "" && geminiPrefixHash != "" {
			if err := h.gatewayService.SaveGeminiSession(
				c.Request.Context(),
				derefGroupID(apiKey.GroupID),
				geminiPrefixHash,
				geminiDigestChain,
				geminiSessionUUID,
				account.ID,
				matchedDigestChain,
			); err != nil {
				reqLog.Warn("gemini.digest_session_save_failed", zap.Int64("account_id", account.ID), zap.Error(err))
			}
		}

		// 使用量记录通过有界 worker 池提交，避免请求热路径创建无界 goroutine。
		requestPayloadHash := appbilling.HashUsageRequestPayload(attemptBody)
		inboundEndpoint := GetInboundEndpoint(c)
		upstreamEndpoint := GetUpstreamEndpoint(c, account.Platform)
		// ForceCacheBilling 提前拍成标量，避免 worker 闭包保活 failover 状态里的响应体。
		forceCacheBilling := fs.ForceCacheBillingFor(account.ID)
		quotaPlatform := gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)
		sessionID := gatewaycore.ExtractClientSessionID(c)
		channelUsageFields := clientRequestedUsageFields(c, channelMapping, reqModel, result.UpstreamModel)
		threshold := 200000
		if interaction {
			threshold = 0
		}
		h.submitUsageRecordTask(c.Request.Context(), func(ctx context.Context) {
			if err := h.gatewayService.RecordUsageWithLongContext(ctx, &gatewaycore.RecordUsageLongContextInput{
				Result:                result,
				QuotaPlatform:         quotaPlatform,
				APIKey:                apiKey,
				User:                  apiKey.User,
				Account:               account,
				Subscription:          subscription,
				PricingAt:             pricingAt,
				InboundEndpoint:       inboundEndpoint,
				UpstreamEndpoint:      upstreamEndpoint,
				UserAgent:             userAgent,
				IPAddress:             clientIP,
				RequestPayloadHash:    requestPayloadHash,
				LongContextThreshold:  threshold, // Gemini 200K 阈值
				LongContextMultiplier: 2.0,       // 超出部分双倍计费
				ForceCacheBilling:     forceCacheBilling,
				APIKeyService:         h.apiKeyService,
				SessionID:             sessionID,
				ChannelUsageFields:    channelUsageFields,
			}); err != nil {
				logger.L().With(
					zap.String("component", "handler.gemini_v1beta.models"),
					zap.Int64("user_id", authSubject.UserID),
					zap.Int64("api_key_id", apiKey.ID),
					zap.Any("group_id", apiKey.GroupID),
					zap.String("model", modelName),
					zap.Int64("account_id", account.ID),
				).Error("gemini.record_usage_failed", zap.Error(err))
			}
		})
		reqLog.Debug("gemini.request_completed",
			zap.Int64("account_id", account.ID),
			zap.Int("switch_count", fs.SwitchCount),
		)
		return
	}
}

func parseGeminiModelAction(rest string) (model string, action string, err error) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", "", &pathParseError{"missing path"}
	}

	// Standard: {model}:{action}
	if i := strings.Index(rest, ":"); i > 0 && i < len(rest)-1 {
		return rest[:i], rest[i+1:], nil
	}

	// Fallback: {model}/{action}
	if i := strings.Index(rest, "/"); i > 0 && i < len(rest)-1 {
		return rest[:i], rest[i+1:], nil
	}

	return "", "", &pathParseError{"invalid model action path"}
}

func (h *GatewayHandler) handleGeminiFailoverExhausted(c *gin.Context, failoverErr *domain.UpstreamFailoverError) {
	if failoverErr == nil {
		googleError(c, http.StatusBadGateway, "Upstream request failed")
		return
	}

	statusCode := failoverErr.StatusCode
	responseBody := failoverErr.ResponseBody
	upstreamMsg := upstreamerror.ExtractUpstreamErrorMessage(responseBody)
	ops.SetOpsUpstreamError(c, statusCode, upstreamMsg, "")

	// 先检查透传规则
	if h.errorPassthroughService != nil && len(responseBody) > 0 {
		if rule := h.errorPassthroughService.MatchRule(domain.PlatformGemini, statusCode, responseBody); rule != nil {
			// 确定响应状态码
			respCode := statusCode
			if !rule.PassthroughCode && rule.ResponseCode != nil {
				respCode = *rule.ResponseCode
			}

			// 确定响应消息
			msg := upstreamerror.ExtractUpstreamErrorMessage(responseBody)
			if !rule.PassthroughBody && rule.CustomMessage != nil {
				msg = *rule.CustomMessage
			}

			if rule.SkipMonitoring {
				c.Set(ops.OpsSkipPassthroughKey, true)
			}

			googleError(c, respCode, msg)
			return
		}
	}

	// 使用默认的错误映射
	status, message := mapGeminiUpstreamError(statusCode)
	googleError(c, status, message)
}

func mapGeminiUpstreamError(statusCode int) (int, string) {
	switch statusCode {
	case 401:
		return http.StatusBadGateway, "Upstream authentication failed, please contact administrator"
	case 403:
		return http.StatusBadGateway, "Upstream access forbidden, please contact administrator"
	case 429:
		return http.StatusTooManyRequests, "Upstream rate limit exceeded, please retry later"
	case 529:
		return http.StatusServiceUnavailable, "Upstream service overloaded, please retry later"
	case 500, 502, 503, 504:
		return http.StatusBadGateway, "Upstream service temporarily unavailable"
	default:
		return http.StatusBadGateway, "Upstream request failed"
	}
}

type pathParseError struct{ msg string }

func (e *pathParseError) Error() string { return e.msg }

// googleConcurrencyError renders a slot acquisition failure in Google error
// format using the shared concurrency mapping (client disconnect -> 499).
func googleConcurrencyError(c *gin.Context, err error, slotType string) {
	status, _, message := concurrencyErrorResponse(err, slotType)
	googleError(c, status, message)
}

func googleError(c *gin.Context, status int, message string) {
	markOpsLocalBusinessLimited429(c, status)
	c.JSON(status, gin.H{
		"error": gin.H{
			"code":    status,
			"message": message,
			"status":  googleapi.HTTPStatusToGoogleStatus(status),
		},
	})
}

func writeUpstreamResponse(c *gin.Context, res *appgemini.UpstreamHTTPResult) {
	if res == nil {
		googleError(c, http.StatusBadGateway, "Empty upstream response")
		return
	}
	for k, vv := range res.Headers {
		// Avoid overriding content-length and hop-by-hop headers.
		if strings.EqualFold(k, "Content-Length") || strings.EqualFold(k, "Transfer-Encoding") || strings.EqualFold(k, "Connection") {
			continue
		}
		for _, v := range vv {
			c.Writer.Header().Add(k, v)
		}
	}
	contentType := res.Headers.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	c.Data(res.StatusCode, contentType, res.Body)
}

func shouldFallbackGeminiModels(res *appgemini.UpstreamHTTPResult) bool {
	if res == nil {
		return true
	}
	if res.StatusCode != http.StatusUnauthorized && res.StatusCode != http.StatusForbidden {
		return false
	}
	if strings.Contains(strings.ToLower(res.Headers.Get("Www-Authenticate")), "insufficient_scope") {
		return true
	}
	if strings.Contains(strings.ToLower(string(res.Body)), "insufficient authentication scopes") {
		return true
	}
	if strings.Contains(strings.ToLower(string(res.Body)), "access_token_scope_insufficient") {
		return true
	}
	return false
}

func shouldFallbackGeminiModel(modelName string, res *appgemini.UpstreamHTTPResult) bool {
	if shouldFallbackGeminiModels(res) {
		return true
	}
	if res == nil || res.StatusCode != http.StatusNotFound {
		return false
	}
	return gemini.HasFallbackModel(modelName)
}

// extractGeminiCLISessionHash 从 Gemini CLI 请求中提取会话标识。
// 组合 x-gemini-api-privileged-user-id header 和请求体中的 tmp 目录哈希。
//
// 会话标识生成策略：
//  1. 从请求体中提取 tmp 目录哈希（64位十六进制）
//  2. 从 header 中提取 privileged-user-id（UUID）
//  3. 组合两者生成 SHA256 哈希作为最终的会话标识
//
// 如果找不到 tmp 目录哈希，返回空字符串（不使用粘性会话）。
//
// extractGeminiCLISessionHash extracts session identifier from Gemini CLI requests.
// Combines x-gemini-api-privileged-user-id header with tmp directory hash from request body.
func extractGeminiCLISessionHash(c *gin.Context, body []byte) string {
	// 1. 从请求体中提取 tmp 目录哈希
	match := geminiCLITmpDirRegex.FindSubmatch(body)
	if len(match) < 2 {
		return "" // 没有找到 tmp 目录，不使用粘性会话
	}
	tmpDirHash := string(match[1])

	// 2. 提取 privileged-user-id
	privilegedUserID := strings.TrimSpace(c.GetHeader("x-gemini-api-privileged-user-id"))

	// 3. 组合生成最终的 session hash
	if privilegedUserID != "" {
		// 组合两个标识符：privileged-user-id + tmp 目录哈希
		combined := privilegedUserID + ":" + tmpDirHash
		hash := sha256.Sum256([]byte(combined))
		return hex.EncodeToString(hash[:])
	}

	// 如果没有 privileged-user-id，直接使用 tmp 目录哈希
	return tmpDirHash
}

// truncateDigestChain 截断摘要链用于日志显示
func truncateDigestChain(chain string) string {
	if len(chain) <= 50 {
		return chain
	}
	return chain[:50] + "..."
}

// safeShortPrefix 返回字符串前 n 个字符；长度不足时返回原字符串。
// 用于日志展示，避免切片越界。
func safeShortPrefix(value string, n int) string {
	if n <= 0 || len(value) <= n {
		return value
	}
	return value[:n]
}

// derefGroupID 安全解引用 *int64，nil 返回 0
func derefGroupID(groupID *int64) int64 {
	if groupID == nil {
		return 0
	}
	return *groupID
}

func servesCompositeAntigravityGemini(apiKey *domain.APIKey, effectivePlatform string) bool {
	return apiKey.Group != nil && apiKey.Group.Platform == domain.PlatformComposite && effectivePlatform == domain.PlatformAntigravity
}

func isAntigravityGeminiModel(model string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(model, "models/")))
	if trimmed == "" || strings.HasPrefix(trimmed, "claude-") {
		return false
	}
	detected, ok := approuting.DetectModelPlatform(trimmed)
	return ok && detected == domain.PlatformGemini
}
