package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	pkghttputil "github.com/DR-lin-eng/sub2api-no2api/internal/shared/httputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// MultimodalImages handles image generation/editing through multimodal groups.
func (h *OpenAIGatewayHandler) MultimodalImages(c *gin.Context) {
	endpoint := mediaprotocol.ImageGenerate
	if strings.Contains(c.Request.URL.Path, "/images/edits") {
		endpoint = mediaprotocol.ImageEdit
	}
	h.handleMultimodalMedia(c, endpoint, "")
}

// MultimodalVideoGeneration handles video generation through multimodal groups.
func (h *OpenAIGatewayHandler) MultimodalVideoGeneration(c *gin.Context) {
	h.handleMultimodalMedia(c, mediaprotocol.VideoGenerate, "")
}

// MultimodalVideos prefers a native Videos account before bridging to Ark.
func (h *OpenAIGatewayHandler) MultimodalVideos(c *gin.Context) {
	c.Set(gatewaycore.MultimodalVideosClientKey, true)
	h.handleMultimodalMedia(c, mediaprotocol.VideoGenerate, "")
}

// ThirdPartyVideoGeneration keeps a custom model's explicit provider binding
// on the generic /videos/generations route.
func (h *OpenAIGatewayHandler) ThirdPartyVideoGeneration(c *gin.Context) {
	c.Set(thirdPartyVideoGenerationKey, true)
	h.handleMultimodalMedia(c, mediaprotocol.VideoGenerate, "")
}

// MultimodalVideoEdit handles asynchronous video edits through multimodal groups.
func (h *OpenAIGatewayHandler) MultimodalVideoEdit(c *gin.Context) {
	h.handleMultimodalMedia(c, mediaprotocol.VideoEdit, "")
}

// MultimodalVideoExtension handles asynchronous video extensions through multimodal groups.
func (h *OpenAIGatewayHandler) MultimodalVideoExtension(c *gin.Context) {
	h.handleMultimodalMedia(c, mediaprotocol.VideoExtend, "")
}

// MultimodalVideoStatus handles multimodal video status retrieval.
func (h *OpenAIGatewayHandler) MultimodalVideoStatus(c *gin.Context) {
	h.handleMultimodalMedia(c, mediaprotocol.VideoStatus, c.Param("request_id"))
}

// MultimodalVideoContent proxies downloadable video content through the task's upstream account.
func (h *OpenAIGatewayHandler) MultimodalVideoContent(c *gin.Context) {
	h.handleMultimodalMedia(c, mediaprotocol.VideoContent, c.Param("request_id"))
}

// MultimodalArkVideoTaskCreate serves the native Ark create-task protocol on
// the same scheduling, hold and settlement path as /v1/videos/generations.
func (h *OpenAIGatewayHandler) MultimodalArkVideoTaskCreate(c *gin.Context) {
	gatewaycore.MarkMultimodalArkNativeTask(c)
	h.handleMultimodalMedia(c, mediaprotocol.VideoGenerate, "")
}

// MultimodalArkVideoTaskStatus reads an owned task and settles it on success
// before revealing the native result URL.
func (h *OpenAIGatewayHandler) MultimodalArkVideoTaskStatus(c *gin.Context) {
	gatewaycore.MarkMultimodalArkNativeTask(c)
	h.handleMultimodalMedia(c, mediaprotocol.VideoStatus, c.Param("request_id"))
}

// MultimodalArkVideoTaskCancel cancels a queued owned task, or deletes a
// finished one only after its hold has been settled or released.
func (h *OpenAIGatewayHandler) MultimodalArkVideoTaskCancel(c *gin.Context) {
	gatewaycore.MarkMultimodalArkNativeTask(c)
	h.handleMultimodalMedia(c, mediaprotocol.VideoCancel, c.Param("request_id"))
}

func (h *OpenAIGatewayHandler) handleMultimodalMedia(c *gin.Context, endpoint mediaprotocol.Operation, requestID string) {
	streamStarted := false
	defer h.recoverResponsesPanic(c, &streamStarted)

	writeError := func(status int, typ, message string) {
		h.handleStreamingAwareError(c, status, typ, message, streamStarted)
	}
	requestStart := time.Now()
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		writeError(http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		writeError(http.StatusInternalServerError, "api_error", "User context not found")
		return
	}

	reqLog := requestLogger(
		c,
		"handler.openai_gateway.multimodal_media",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID),
		zap.String("endpoint", string(endpoint)),
	)
	if !h.ensureResponsesDependencies(c, reqLog) {
		return
	}

	video := videoClientForRequest(c)
	var body []byte
	var err error
	if endpoint.RequiresRequestBody() {
		body, ok = pkghttputil.BufferedRequestBody(c.Request)
		if !ok {
			body, err = pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		}
		if err != nil {
			if maxErr, ok := extractMaxBytesError(err); ok {
				writeError(http.StatusRequestEntityTooLarge, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
				return
			}
			if handleRequestBodyReadError(c, err) {
				return
			}
			status, message := requestBodyReadFailure(requestLogger(c, "handler.request_body"), c.Request, err)
			writeError(status, "invalid_request_error", message)
			return
		}
		if len(body) == 0 {
			writeError(http.StatusBadRequest, "invalid_request_error", "Request body is empty")
			return
		}
		if video.videos || video.thirdPartyOnly {
			body, video.firstFrame, err = mediaprotocol.NormalizeVideosClientInput(body)
			if err != nil {
				writeError(http.StatusBadRequest, "invalid_request_error", err.Error())
				return
			}
		}
		if video.ark {
			if body, err = gatewaycore.NormalizeArkNativeVideoTaskRequest(body); err != nil {
				writeError(http.StatusBadRequest, "invalid_request_error", err.Error())
				return
			}
		}
		h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(body)))
	}

	contentType := c.GetHeader("Content-Type")
	requestInfo := grokupstream.ParseGrokMediaRequest(contentType, body)
	requestModel := requestInfo.Model
	routingModel := requestModel
	if endpoint.IsGenerationRequest() && strings.TrimSpace(requestModel) == "" {
		writeError(http.StatusBadRequest, "invalid_request_error", "model is required")
		return
	}
	if endpoint.IsVideoGenerationRequest() && !h.videoInputAccepted(c, apiKey, requestModel, domain.PlatformMultimodal, body, &video) {
		return
	}
	if endpoint.IsVideoTaskRequest() && strings.TrimSpace(requestID) == "" {
		writeError(http.StatusBadRequest, "invalid_request_error", "request_id is required")
		return
	}

	reqLog = reqLog.With(zap.String("model", requestModel))
	wantsStream := endpoint.IsGenerationRequest() && requestInfo.Stream
	setOpsRequestContext(c, requestModel, wantsStream)
	setOpsEndpointContext(c, "", int16(domain.RequestTypeFromLegacy(wantsStream, false)))

	moderationInfo := requestInfo
	if endpoint.IsGenerationRequest() {
		mediaType := "video"
		if endpoint.IsImageRequest() {
			mediaType = "image"
		}
		if !gatewayprotocol.GroupAllowsMediaStudioGeneration(apiKey, mediaType) {
			writeError(http.StatusForbidden, "permission_error", gatewayprotocol.ImageGenerationPermissionMessage())
			return
		}
		if endpoint == mediaprotocol.VideoGenerate && video.ark {
			moderationInfo.InputImageURLs = arkTaskImageURLs(body)
		} else if endpoint == mediaprotocol.VideoGenerate && !video.videos && !video.thirdPartyOnly {
			moderationInfo = multimodalVideoModerationInfo(body, requestInfo)
		}
		if moderationBody := moderationInfo.ModerationBody(); len(moderationBody) > 0 {
			decision := h.checkSecurityAudit(c, reqLog, apiKey, subject, domain.ContentModerationProtocolOpenAIImages, requestModel, moderationBody)
			if decision != nil && !decision.AllowNextStage {
				h.openAISecurityAuditError(c, decision)
				return
			}
		}
		// One writer owns the heartbeat through admission, account switches and
		// the upstream read. Slot waiters do not start a second ping loop.
		if wantsStream {
			stop := gatewaycore.StartOpenAIImagesSSEKeepalive(c, h.openAIImagesStreamKeepaliveInterval())
			defer stop()
			streamStarted = gatewaycore.OpenAIImagesSSEKeepalivePresent(c)
		} else {
			defer gatewaycore.StartOpenAIImagesJSONKeepalive(c, h.openAIImagesJSONKeepaliveInterval())()
		}
		imageReleaseFunc, acquired := h.acquireImageGenerationSlot(c, streamStarted)
		if !acquired {
			return
		}
		if imageReleaseFunc != nil {
			defer imageReleaseFunc()
		}
	}

	if h.errorPassthroughService != nil {
		errorpolicy.BindErrorPassthroughService(c, h.errorPassthroughService)
	}

	subscription, _ := middleware2.GetSubscriptionFromContext(c)
	ops.SetOpsLatencyMs(c, ops.OpsAuthLatencyMsKey, time.Since(requestStart).Milliseconds())

	userReleaseFunc, acquired := h.acquireResponsesUserSlot(c, subject.UserID, subject.Concurrency, false, &streamStarted, reqLog)
	if !acquired {
		return
	}
	if userReleaseFunc != nil {
		defer userReleaseFunc()
	}

	// Lookup/delivery verifies task ownership and the existing hold below. A
	// reservation can consume the last available dollar without invalidating the
	// accepted task; only new generation needs another billing admission check.
	if endpoint.IsGenerationRequest() {
		if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), apiKey.User, apiKey, apiKey.Group, subscription, gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)); err != nil {
			reqLog.Info("multimodal_media.billing_eligibility_check_failed", zap.Error(err))
			status, code, message, retryAfter := billingErrorDetails(err)
			if retryAfter > 0 {
				c.Header("Retry-After", strconv.Itoa(retryAfter))
			}
			writeError(status, code, message)
			return
		}
	}

	sessionSeed := body
	if len(sessionSeed) == 0 && strings.TrimSpace(requestID) != "" {
		sessionSeed = []byte(requestID)
	}
	sessionHash := h.gatewayService.GenerateExplicitSessionHash(c, sessionSeed)
	boundLookupAccountID := int64(0)
	if endpoint.IsVideoTaskRequest() {
		sessionHash = gatewaycore.MultimodalMediaVideoRequestSessionHash(requestID, subject.UserID, apiKey.ID)
		var ownerChecked bool
		boundLookupAccountID, ownerChecked = middleware2.GetMultimodalVideoTaskAccount(c, apiKey, requestID)
		if !ownerChecked {
			boundLookupAccountID, err = h.gatewayService.ResolveMultimodalMediaVideoRequestAccount(
				c.Request.Context(), apiKey.GroupID, requestID, subject.UserID, apiKey.ID,
			)
		}
		if err != nil || boundLookupAccountID <= 0 {
			// 归属缓存可能因 Redis 故障或 TTL 过期丢失；已冻结或已结算的任务
			// 必须仍能用冻结记录里的账号恢复轮询与取片，直接 404 等于白拿视频。
			recovered, recoverErr := h.gatewayService.ResolveMultimodalVideoBalanceAccountID(
				c.Request.Context(), requestID, apiKey,
			)
			if recoverErr != nil {
				// 冻结记录查询失败时任务是否存在未知：返回可重试错误，
				// 不能把它当成「任务不存在」。
				reqLog.Error("multimodal_media.video_lookup_owner_recover_failed",
					zap.String("request_id", requestID),
					zap.Error(recoverErr),
				)
				writeError(http.StatusBadGateway, "billing_service_error",
					"Failed to verify the billing state of this video request, please retry later")
				return
			}
			if recovered <= 0 {
				reqLog.Info("multimodal_media.video_lookup_owner_binding_missing", zap.Error(err))
				writeError(http.StatusNotFound, "not_found_error", "Video request not found")
				return
			}
			boundLookupAccountID = recovered
			reqLog.Warn("multimodal_media.video_lookup_owner_recovered_from_hold",
				zap.String("request_id", requestID),
				zap.Int64("account_id", recovered),
				zap.Error(err),
			)
			if bindErr := h.gatewayService.BindMultimodalMediaVideoRequestAccount(
				c.Request.Context(), apiKey.GroupID, requestID, subject.UserID, apiKey.ID, recovered,
			); bindErr != nil {
				reqLog.Warn("multimodal_media.video_lookup_owner_rebind_failed", zap.Error(bindErr))
			}
		}
	}
	if endpoint == mediaprotocol.VideoStatus {
		// Only a verified task owner can start a padded status response.
		defer gatewaycore.StartOpenAIImagesJSONKeepalive(c, h.openAIImagesJSONKeepaliveInterval())()
	}
	requestCtx := c.Request.Context()
	var failedAccountIDs map[int64]struct{}
	var sameAccountRetryCount map[int64]int
	var lastFailoverErr *domain.UpstreamFailoverError
	var lastCapabilityErr error
	var oauth429FailoverState gatewaycore.OpenAIOAuth429FailoverState
	switchCount := 0
	maxAccountSwitches := h.maxAccountSwitches
	if maxAccountSwitches <= 0 {
		maxAccountSwitches = 3
	}
	routingStart := time.Now()
	requiredCapability, fallbackCapability := video.capabilities(endpoint)
	var accountReleaseFunc func()
	releaseAccount := func() {
		if accountReleaseFunc != nil {
			accountReleaseFunc()
			accountReleaseFunc = nil
		}
	}
	defer releaseAccount()

	// 视频生成走两段式计费：提交上游前冻结预估金额，成功拿到任务 id 后交由
	// 轮询阶段结算；任何未成功提交上游的退出路径都在这里全额释放。
	var videoHold *domain.BalanceHoldRecord
	videoHoldBound := false
	// 两段式开启后，创建阶段一律不写用量、不直扣：失败由轮询阶段全额释放，
	// 成功在轮询结算时落唯一一条流水。订阅制与简单模式仍走原直扣路径。
	videoHoldEnabled := endpoint.IsVideoGenerationRequest() && h.gatewayService.MultimodalVideoBalanceHoldEnabled(apiKey)
	defer func() {
		if videoHold == nil || videoHoldBound {
			return
		}
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if releaseErr := h.gatewayService.ReleaseMultimodalVideoBalance(releaseCtx, videoHold); releaseErr != nil {
			reqLog.Warn("multimodal_media.release_video_balance_hold_failed", zap.Error(releaseErr))
		}
	}()

	// A public video alias can map to different releases in the same group.
	// Resolve dimensions and the price only after selecting the account.
	var heldRequest gatewaycore.VideoBalanceHoldRequest
	var videoQuote *appbilling.CostBreakdown
	if endpoint.IsVideoGenerationRequest() {
		requestInfo.ResolutionTierLocked = h.gatewayService.MultimodalVideoRequestTierBilling(requestCtx, apiKey, requestModel)
	}

	// 图片用量由异步任务记录，缺价只会写日志而不会让请求失败；这里在提交上游前
	// 校验图片单价可解析，逐模型定价分组未配置该模型图片价时直接拒绝。
	if endpoint.IsImageRequest() {
		var pricingGroupID int64
		if apiKey.GroupID != nil {
			pricingGroupID = *apiKey.GroupID
		}
		if pricingErr := h.gatewayService.ValidateMultimodalImagePricing(requestCtx, gatewaycore.MultimodalImagePricingRequest{
			APIKey:  apiKey,
			UserID:  subject.UserID,
			GroupID: pricingGroupID,
			Model:   requestModel,
			Size:    requestInfo.Size,
			Count:   requestInfo.N,
		}); pricingErr != nil {
			reqLog.Warn("multimodal_media.image_pricing_unavailable",
				zap.String("model", requestModel),
				zap.String("size", requestInfo.Size),
				zap.Error(pricingErr),
			)
			status, code, message, retryAfter := billingErrorDetails(pricingErr)
			if retryAfter > 0 {
				c.Header("Retry-After", strconv.Itoa(retryAfter))
			}
			writeError(status, code, message)
			return
		}
	}

	for {
		releaseAccount()
		if failoverClientGone(c) {
			return
		}
		var selection *appscheduler.AccountSelectionResult
		var scheduleDecision domain.OpenAIAccountScheduleDecision
		if boundLookupAccountID > 0 {
			selection, scheduleDecision, err = h.gatewayService.SelectMultimodalMediaVideoRequestAccount(
				requestCtx, apiKey.GroupID, sessionHash, boundLookupAccountID, routingModel,
			)
		} else {
			selection, scheduleDecision, err = h.gatewayService.SelectAccountWithSchedulerForCapability(
				requestCtx,
				apiKey.GroupID,
				"",
				sessionHash,
				routingModel,
				failedAccountIDs,
				openaiws.OpenAIUpstreamTransportHTTPSSE,
				requiredCapability,
				false,
				false,
				false,
				domain.PlatformMultimodal,
			)
		}
		// Own a scheduler-acquired slot before forwarding; every exit path
		// below releases it through the same once-only function.
		if selection != nil && selection.Acquired && selection.ReleaseFunc != nil {
			accountReleaseFunc = selection.ReleaseFunc
		}
		// Only the first empty scheduling pass may change protocols. A wait
		// plan, admission failure or upstream attempt must stay in its pool.
		if fallbackCapability != "" && selection == nil &&
			(err == nil || errors.Is(err, domain.ErrNoAvailableAccounts)) && requestCtx.Err() == nil {
			source, configured, resolveErr := h.ResolveCustomModelVideoAPIType(requestCtx, requestModel)
			if resolveErr != nil {
				writeError(http.StatusInternalServerError, "api_error", "Failed to resolve video model configuration")
				return
			}
			if !configured || video.allowsFallback(source) {
				requiredCapability, fallbackCapability = fallbackCapability, ""
				continue
			}
		}
		fallbackCapability = ""
		if err != nil {
			if failoverClientGone(c) {
				reqLog.Info("multimodal_media.account_select_aborted_client_disconnected", zap.Error(err))
				return
			}
			if boundLookupAccountID > 0 && errors.Is(err, domain.ErrNoAvailableAccounts) {
				writeError(http.StatusNotFound, "not_found_error", "Video request not found")
				return
			}
			reqLog.Warn("multimodal_media.account_select_failed",
				zap.Error(err),
				zap.Int("excluded_account_count", len(failedAccountIDs)),
			)
			if errors.Is(err, appscheduler.ErrPriorityAdmissionUnavailable) {
				writeError(http.StatusServiceUnavailable, "api_error", "Service temporarily unavailable, please retry later")
				return
			}
			if lastCapabilityErr != nil && lastFailoverErr == nil && errors.Is(err, domain.ErrNoAvailableAccounts) {
				writeError(http.StatusBadRequest, "invalid_request_error", lastCapabilityErr.Error())
				return
			}
			if endpoint.IsGenerationRequest() && errors.Is(err, domain.ErrNoAvailableAccounts) && len(failedAccountIDs) == 0 {
				markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
				writeError(http.StatusServiceUnavailable, "multimodal_media_no_eligible_account", "No eligible multimodal media accounts")
				return
			}
			if len(failedAccountIDs) == 0 {
				cls := classifyNoAccountErrorFromGin(c, h.gatewayService, apiKey, requestModel, routingModel, domain.PlatformMultimodal)
				if !cls.ModelNotFound {
					markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
				}
				writeError(cls.Status, cls.ErrType, cls.Message)
				return
			}
			if lastFailoverErr != nil {
				h.handleFailoverExhausted(c, lastFailoverErr, streamStarted)
			} else {
				writeError(http.StatusBadGateway, "api_error", "Upstream request failed")
			}
			return
		}
		if selection == nil || selection.Account == nil {
			if lastCapabilityErr != nil && lastFailoverErr == nil {
				writeError(http.StatusBadRequest, "invalid_request_error", lastCapabilityErr.Error())
				return
			}
			if endpoint.IsGenerationRequest() {
				markOpsRoutingCapacityLimited(c)
				writeError(http.StatusServiceUnavailable, "multimodal_media_no_eligible_account", "No eligible multimodal media accounts")
				return
			}
			cls := classifyNoAccountErrorFromGin(c, h.gatewayService, apiKey, requestModel, routingModel, domain.PlatformMultimodal)
			if !cls.ModelNotFound {
				markOpsRoutingCapacityLimited(c)
			}
			writeError(cls.Status, cls.ErrType, cls.Message)
			return
		}
		if failoverClientGone(c) {
			return
		}
		if boundLookupAccountID > 0 && selection.Account.ID != boundLookupAccountID {
			reqLog.Warn("multimodal_media.video_lookup_bound_account_unavailable",
				zap.Int64("bound_account_id", boundLookupAccountID),
				zap.Int64("selected_account_id", selection.Account.ID),
			)
			writeError(http.StatusNotFound, "not_found_error", "Video request not found")
			return
		}

		reqLog.Debug("multimodal_media.account_schedule_decision",
			zap.String("layer", scheduleDecision.Layer),
			zap.Bool("sticky_session_hit", scheduleDecision.StickySessionHit),
			zap.Int("candidate_count", scheduleDecision.CandidateCount),
			zap.Int("top_k", scheduleDecision.TopK),
			zap.Int64("latency_ms", scheduleDecision.LatencyMs),
			zap.Float64("load_skew", scheduleDecision.LoadSkew),
		)

		account := selection.Account
		if failoverClientGone(c) {
			return
		}
		sessionHash = ensureOpenAIPoolModeSessionHash(sessionHash, account)
		setOpsSelectedAccount(c, account.ID, account.Platform)

		admissionSessionHash := sessionHash
		if boundLookupAccountID > 0 {
			// Video ownership already has its own TTL; do not replace it with a
			// generic text-session binding during admission.
			admissionSessionHash = ""
		}
		var acquireOutcome accountSlotAcquireOutcome
		accountReleaseFunc, acquireOutcome = h.acquireResponsesAccountSlot(c, apiKey.GroupID, admissionSessionHash, selection, false, &streamStarted, reqLog)
		if acquireOutcome == accountSlotAcquireReschedule {
			addFailedAccountID(&failedAccountIDs, account.ID)
			continue
		}
		if acquireOutcome != accountSlotAcquireReady {
			return
		}

		// A wait may have refreshed the account. Use that same snapshot for
		// protocol checks, model mapping, reservation and forwarding.
		account = selection.Account
		c.Request = c.Request.WithContext(accounttransport.WithAccountEgressContext(c.Request.Context(), account, h.cfg))
		ops.SetOpsLatencyMs(c, ops.OpsRoutingLatencyMsKey, time.Since(routingStart).Milliseconds())
		attemptBody := body
		if endpoint.IsVideoGenerationRequest() {
			if !account.SupportsOpenAIEndpointCapability(requiredCapability) {
				writeError(http.StatusServiceUnavailable, "multimodal_media_no_eligible_account", "No eligible multimodal media accounts")
				return
			}
			attemptInfo := requestInfo
			if endpoint == mediaprotocol.VideoGenerate && (account.IsThirdPartyVideoProvider() || video.videos) {
				attemptBody, err = h.prepareVideoSubmission(c, account, video, moderationInfo, body)
				if err != nil {
					writeError(http.StatusBadRequest, "invalid_request_error", err.Error())
					return
				}
				attemptInfo = grokupstream.ParseGrokMediaRequest("application/json", attemptBody)
				attemptInfo.ResolutionTierLocked = requestInfo.ResolutionTierLocked
				if account.IsThirdPartyVideoProvider() && requestInfo.ResolutionTierLocked && requestInfo.ResolutionRaw == "" && requestInfo.Size == "" &&
					mediaprotocol.ParseThirdPartyVideoRules(account.GetMappedModel(requestModel)).Resolution == "" {
					attemptInfo.ResolutionRaw = ""
				}
			}
			req, pricingErr := gatewaycore.NewVideoBalanceHoldRequest(apiKey, account, attemptInfo, attemptBody)
			if errors.Is(pricingErr, mediaprotocol.ErrUnsupported) {
				if switchCount < maxAccountSwitches {
					lastCapabilityErr = pricingErr
					addFailedAccountID(&failedAccountIDs, account.ID)
					switchCount++
					continue
				}
				writeError(http.StatusBadRequest, "invalid_request_error", pricingErr.Error())
				return
			}
			if pricingErr == nil && len(video.limits) > 0 {
				ratio := attemptInfo.AspectRatio
				if ratio == "" && video.ark {
					ratio = gjson.GetBytes(attemptBody, "ratio").Str
				}
				if err := catalog.ValidateVideoDimensions(video.limits, req.DurationSeconds, req.Resolution, ratio); err != nil {
					writeError(http.StatusBadRequest, "invalid_request_error", infraerrors.Message(err))
					return
				}
			}
			if pricingErr == nil && videoHold != nil && !heldRequest.SamePriceInputs(req) {
				// Only unaccepted attempts can reach another selection. Never
				// transfer a cheaper quote to an incompatible mapped release.
				pricingErr = h.gatewayService.ReleaseMultimodalVideoBalance(requestCtx, videoHold)
				if pricingErr == nil {
					videoHold = nil
				}
			}
			if pricingErr == nil && videoHold == nil {
				if videoHoldEnabled {
					videoHold, pricingErr = h.gatewayService.ReserveMultimodalVideoBalance(requestCtx, req)
					heldRequest = req
				} else {
					videoQuote, pricingErr = h.gatewayService.QuoteMultimodalVideoPricing(requestCtx, req)
				}
			}
			if pricingErr != nil {
				reqLog.Warn("multimodal_media.video_pricing_unavailable",
					zap.Int64("account_id", account.ID), zap.String("model", requestModel), zap.Error(pricingErr))
				status, code, message, retryAfter := billingErrorDetails(pricingErr)
				if retryAfter > 0 {
					c.Header("Retry-After", strconv.Itoa(retryAfter))
				}
				writeError(status, code, message)
				return
			}
		}
		forwardStart := time.Now()
		writerSizeBeforeForward := gatewaycore.OpenAIImagesJSONKeepaliveAdjustedWrittenSize(c)
		result, err := func() (*domain.OpenAIForwardResult, error) {
			defer releaseAccount()
			return h.gatewayService.ForwardMultimodalMediaWithResolutionTierBilling(requestCtx, c, account, endpoint, requestID, attemptBody, contentType, videoHold, requestInfo.ResolutionTierLocked)
		}()

		forwardDurationMs := time.Since(forwardStart).Milliseconds()
		upstreamLatencyMs, _ := getContextInt64(c, ops.OpsUpstreamLatencyMsKey)
		responseLatencyMs := forwardDurationMs
		if upstreamLatencyMs > 0 && forwardDurationMs > upstreamLatencyMs {
			responseLatencyMs = forwardDurationMs - upstreamLatencyMs
		}
		ops.SetOpsLatencyMs(c, ops.OpsResponseLatencyMsKey, responseLatencyMs)

		if err != nil {
			if errors.Is(err, mediaprotocol.ErrUnsupported) {
				// The driver rejected this request locally. Another eligible
				// account may support it, and no upstream work has started.
				if endpoint.IsGenerationRequest() && switchCount < maxAccountSwitches {
					lastCapabilityErr = err
					addFailedAccountID(&failedAccountIDs, account.ID)
					switchCount++
					continue
				}
				writeError(http.StatusBadRequest, "invalid_request_error", err.Error())
				return
			}
			if endpoint.IsImageRequest() && result != nil && result.ImageCount > 0 && ops.IsResponseCommitted(c) {
				// A later stream read can fail after images were delivered. Keep
				// their usage and never retry accepted work on another account.
				recordMultimodalMediaUsage(c, h, reqLog, apiKey, subject, subscription, account, result, requestModel, body, requestID, videoQuote)
				h.gatewayService.ReportOpenAIAccountScheduleResult(account.ID, multimodalMediaScheduleModel(account, routingModel, result), false, nil)
				return
			}
			var failoverErr *domain.UpstreamFailoverError
			if errors.As(err, &failoverErr) {
				if failoverClientGone(c) {
					reqLog.Info("multimodal_media.failover_aborted_client_disconnected",
						zap.Int64("account_id", account.ID),
						zap.Int("upstream_status", failoverErr.StatusCode),
					)
					return
				}
				if failoverErr.ShouldReportAccountScheduleFailure() {
					h.gatewayService.ReportOpenAIAccountScheduleResult(account.ID, multimodalMediaScheduleModel(account, routingModel, nil), false, nil)
				}
				if gatewaycore.OpenAIImagesJSONKeepaliveAdjustedWrittenSize(c) != writerSizeBeforeForward {
					h.handleFailoverExhausted(c, failoverErr, true)
					return
				}
				if !failoverErr.ShouldRetryNextAccount() {
					h.handleFailoverExhausted(c, failoverErr, streamStarted)
					return
				}
				if endpoint.IsVideoTaskRequest() {
					h.handleFailoverExhausted(c, failoverErr, streamStarted)
					return
				}
				if failoverErr.RetryableOnSameAccount {
					retryLimit := account.GetPoolModeRetryCount()
					if retryCount, retry := tryIncrementSameAccountRetry(&sameAccountRetryCount, account.ID, retryLimit); retry {
						retryDelay := sameAccountRetryDelayFor(failoverErr, retryCount)
						reqLog.Warn("multimodal_media.pool_mode_same_account_retry",
							zap.Int64("account_id", account.ID),
							zap.Int("upstream_status", failoverErr.StatusCode),
							zap.Int("retry_limit", retryLimit),
							zap.Int("retry_count", retryCount),
							zap.Duration("retry_delay", retryDelay),
						)
						if !sleepWithContext(requestCtx, retryDelay) {
							return
						}
						continue
					}
				}
				h.gatewayService.RecordOpenAIAccountSwitch()
				addFailedAccountID(&failedAccountIDs, account.ID)
				lastFailoverErr = failoverErr
				if switchCount >= maxAccountSwitches {
					h.handleFailoverExhausted(c, failoverErr, streamStarted)
					return
				}
				switchCount++
				if !failoverErr.IsOpenAIOAuthGatewayRateLimit() && h.gatewayService.ShouldStopOpenAIOAuth429Failover(account, failoverErr, switchCount, &oauth429FailoverState) {
					h.handleFailoverExhausted(c, failoverErr, streamStarted)
					return
				}
				reqLog.Warn("multimodal_media.upstream_failover_switching",
					zap.Int64("account_id", account.ID),
					zap.Int("upstream_status", failoverErr.StatusCode),
					zap.Int("switch_count", switchCount),
					zap.Int("max_switches", maxAccountSwitches),
				)
				continue
			}
			h.gatewayService.ReportOpenAIAccountScheduleResult(account.ID, multimodalMediaScheduleModel(account, routingModel, nil), false, nil)
			if !ops.IsResponseCommitted(c) && gatewaycore.OpenAIImagesJSONKeepaliveAdjustedWrittenSize(c) == writerSizeBeforeForward {
				// 上游已成功但实际输出档位缺价：按计费错误返回，让客户端看到明确原因，
				// 而不是被包装成上游故障。
				if errors.Is(err, appbilling.ErrImagePriceNotConfigured) {
					status, code, message, retryAfter := billingErrorDetails(err)
					if retryAfter > 0 {
						c.Header("Retry-After", strconv.Itoa(retryAfter))
					}
					writeError(status, code, message)
				} else {
					writeError(http.StatusBadGateway, "upstream_error", "Upstream request failed")
				}
			}
			reqLog.Warn("multimodal_media.forward_failed",
				zap.Int64("account_id", account.ID),
				zap.Error(err),
			)
			return
		}

		// 上游已接受请求：冻结记录已绑定任务 id，后续由轮询结算，这里不再释放。
		videoHoldBound = true
		h.gatewayService.ReportOpenAIAccountScheduleResult(account.ID, multimodalMediaScheduleModel(account, routingModel, result), true, nil)
		// 两段式计费路径已在服务内、写响应前完成归属绑定（失败会直接返回错误）。
		// 只有没有冻结记录的路径（订阅制、简单模式）才在这里补写，失败仅记录日志。
		if videoHold == nil && endpoint.IsGenerationRequest() && strings.TrimSpace(result.ResponseID) != "" &&
			mediaprotocol.IsRelay(account.GetCredential("media_protocol")) &&
			(apiKey.Group == nil || apiKey.Group.Platform != domain.PlatformComposite) {
			if err := h.gatewayService.BindMultimodalMediaVideoRequestAccount(
				requestCtx, apiKey.GroupID, result.ResponseID, subject.UserID, apiKey.ID, account.ID,
			); err != nil {
				reqLog.Warn("multimodal_media.bind_video_request_account_failed",
					zap.Int64("account_id", account.ID),
					zap.String("request_id", result.ResponseID),
					zap.Error(err),
				)
			}
		}
		// 视频生成走两段式计费：创建阶段只冻结、不写用量，结算在轮询完成时按
		// 实际秒数落唯一一条 usage_log，避免同一请求被计费两次、失败仍然扣费。
		if shouldRecordMultimodalMediaUsage(endpoint, requestModel) && !videoHoldEnabled {
			recordMultimodalMediaUsage(c, h, reqLog, apiKey, subject, subscription, account, result, requestModel, body, requestID, videoQuote)
		}
		reqLog.Debug("multimodal_media.request_completed",
			zap.Int64("account_id", account.ID),
			zap.Int("switch_count", switchCount),
		)
		return
	}
}

func multimodalMediaRequiredCapability(endpoint mediaprotocol.Operation) domain.OpenAIEndpointCapability {
	if endpoint.IsImageRequest() {
		return domain.OpenAIEndpointCapabilityMultimodalImages
	}
	if endpoint.IsGenerationRequest() {
		return domain.OpenAIEndpointCapabilityMultimodalMediaGeneration
	}
	return ""
}

func multimodalMediaScheduleModel(account *domain.Account, routingModel string, result *domain.OpenAIForwardResult) string {
	if result != nil && strings.TrimSpace(result.UpstreamModel) != "" {
		return result.UpstreamModel
	}
	if account == nil {
		return strings.TrimSpace(routingModel)
	}
	return account.GetMappedModel(routingModel)
}

func shouldRecordMultimodalMediaUsage(endpoint mediaprotocol.Operation, requestModel string) bool {
	return endpoint.IsGenerationRequest() && strings.TrimSpace(requestModel) != ""
}

func recordMultimodalMediaUsage(
	c *gin.Context,
	h *OpenAIGatewayHandler,
	reqLog *zap.Logger,
	apiKey *domain.APIKey,
	subject middleware2.AuthSubject,
	subscription *domain.UserSubscription,
	account *domain.Account,
	result *domain.OpenAIForwardResult,
	requestModel string,
	body []byte,
	requestID string,
	videoQuote *appbilling.CostBreakdown,
) {
	userAgent := c.GetHeader("User-Agent")
	clientIP := ip.GetClientIP(c)
	sessionID := gatewaycore.ExtractClientSessionID(c)
	payloadForHash := body
	if len(payloadForHash) == 0 && strings.TrimSpace(requestID) != "" {
		payloadForHash = []byte(requestID)
	}
	inboundEndpoint := GetInboundEndpoint(c)
	upstreamEndpoint := GetUpstreamEndpoint(c, account.Platform)
	quotaPlatform := gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)
	channelUsageFields := appbilling.ChannelUsageFields{
		OriginalModel:      clientRequestedModel(c, requestModel),
		ChannelMappedModel: requestModel,
	}
	// Media charges must survive a saturated worker pool, even for token-only usage.
	h.submitMandatoryUsageRecordTask(c.Request.Context(), func(ctx context.Context) {
		if err := h.gatewayService.RecordUsage(ctx, &gatewaycore.OpenAIRecordUsageInput{
			Result:             result,
			VideoQuote:         videoQuote,
			APIKey:             apiKey,
			User:               apiKey.User,
			Account:            account,
			Subscription:       subscription,
			InboundEndpoint:    inboundEndpoint,
			UpstreamEndpoint:   upstreamEndpoint,
			UserAgent:          userAgent,
			IPAddress:          clientIP,
			RequestPayloadHash: appbilling.HashUsageRequestPayload(payloadForHash),
			APIKeyService:      h.apiKeyService,
			QuotaPlatform:      quotaPlatform,
			SessionID:          sessionID,
			ChannelUsageFields: channelUsageFields,
		}); err != nil {
			logger.L().With(
				zap.String("component", "handler.openai_gateway.multimodal_media"),
				zap.Int64("user_id", subject.UserID),
				zap.Int64("api_key_id", apiKey.ID),
				zap.Any("group_id", apiKey.GroupID),
				zap.String("model", requestModel),
				zap.Int64("account_id", account.ID),
			).Error("multimodal_media.record_usage_failed", zap.Error(err))
			reqLog.Debug("multimodal_media.record_usage_failed", zap.Error(err))
		}
	})
}
