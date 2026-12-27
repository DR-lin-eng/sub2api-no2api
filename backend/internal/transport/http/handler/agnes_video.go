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
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	pkghttputil "github.com/DR-lin-eng/sub2api-no2api/internal/shared/httputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// AgnesVideoGeneration handles Agnes video generation.
func (h *OpenAIGatewayHandler) AgnesVideoGeneration(c *gin.Context) {
	h.handleAgnesVideo(c, gatewaycore.AgnesVideoEndpointGenerations, "")
}

// AgnesVideoStatus handles Agnes video status retrieval.
func (h *OpenAIGatewayHandler) AgnesVideoStatus(c *gin.Context) {
	h.handleAgnesVideo(c, gatewaycore.AgnesVideoEndpointStatus, c.Param("request_id"))
}

// AgnesVideoContent proxies downloadable video content.
func (h *OpenAIGatewayHandler) AgnesVideoContent(c *gin.Context) {
	h.handleAgnesVideo(c, gatewaycore.AgnesVideoEndpointContent, c.Param("request_id"))
}

func (h *OpenAIGatewayHandler) ResolveCustomModelVideoAPIType(ctx context.Context, model string) (string, bool, error) {
	if h == nil || h.gatewayService == nil {
		return "", false, nil
	}
	return h.gatewayService.ResolveCustomModelVideoAPIType(ctx, model)
}

// ValidateCustomModelVideoRequest 按模型级媒体限制校验视频生成请求体。
func (h *OpenAIGatewayHandler) ValidateCustomModelVideoRequest(ctx context.Context, model string, body []byte) error {
	if h == nil || h.gatewayService == nil {
		return nil
	}
	return h.gatewayService.ValidateCustomModelVideoRequest(ctx, model, body)
}

func (h *OpenAIGatewayHandler) HasAgnesVideoTaskBinding(c *gin.Context, taskID string) bool {
	if h == nil || h.gatewayService == nil || c == nil {
		return false
	}
	apiKey, apiKeyOK := middleware2.GetAPIKeyFromContext(c)
	subject, subjectOK := middleware2.GetAuthSubjectFromContext(c)
	if !apiKeyOK || !subjectOK {
		return false
	}
	accountID, err := h.gatewayService.ResolveAgnesVideoTaskAccount(
		c.Request.Context(), apiKey.GroupID, taskID, subject.UserID, apiKey.ID,
	)
	return err == nil && accountID > 0
}

func (h *OpenAIGatewayHandler) handleAgnesVideo(c *gin.Context, endpoint gatewaycore.AgnesVideoEndpoint, taskID string) {
	streamStarted := false
	defer h.recoverResponsesPanic(c, &streamStarted)

	requestStart := time.Now()
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "User context not found")
		return
	}

	reqLog := requestLogger(
		c,
		"handler.openai_gateway.agnes_video",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID),
		zap.String("endpoint", string(endpoint)),
	)
	if !h.ensureResponsesDependencies(c, reqLog) {
		return
	}

	var body []byte
	var err error
	var contentType string
	if endpoint == gatewaycore.AgnesVideoEndpointGenerations {
		body, ok = pkghttputil.BufferedRequestBody(c.Request)
		if !ok {
			body, err = pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		}
		if err != nil {
			if maxErr, ok := extractMaxBytesError(err); ok {
				h.errorResponse(c, http.StatusRequestEntityTooLarge, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
				return
			}
			if handleRequestBodyReadError(c, err) {
				return
			}
			status, message := requestBodyReadFailure(requestLogger(c, "handler.request_body"), c.Request, err)
			h.errorResponse(c, status, "invalid_request_error", message)
			return
		}
		if len(body) == 0 {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Request body is empty")
			return
		}
		contentType = c.GetHeader("Content-Type")
		h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(body)))
	}

	requestInfo := gatewaycore.ParseAgnesVideoRequest(body)
	requestModel := requestInfo.Model
	if endpoint == gatewaycore.AgnesVideoEndpointGenerations && strings.TrimSpace(requestModel) == "" {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return
	}
	if endpoint == gatewaycore.AgnesVideoEndpointGenerations && !h.videoInputAccepted(c, apiKey, requestModel, domain.PlatformOpenAI, body, nil) {
		return
	}
	if (endpoint == gatewaycore.AgnesVideoEndpointStatus || endpoint == gatewaycore.AgnesVideoEndpointContent) && strings.TrimSpace(taskID) == "" {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "task_id is required")
		return
	}

	reqLog = reqLog.With(zap.String("model", requestModel))
	setOpsRequestContext(c, requestModel, false)
	setOpsEndpointContext(c, "", int16(domain.RequestTypeSync))

	if endpoint == gatewaycore.AgnesVideoEndpointGenerations {
		if !gatewayprotocol.GroupAllowsMediaStudioGeneration(apiKey, "video") {
			h.errorResponse(c, http.StatusForbidden, "permission_error", gatewayprotocol.ImageGenerationPermissionMessage())
			return
		}
		if len(requestInfo.Prompt) > 0 {
			decision := h.checkSecurityAudit(c, reqLog, apiKey, subject, domain.ContentModerationProtocolOpenAIImages, requestModel, []byte(requestInfo.Prompt))
			if decision != nil && !decision.AllowNextStage {
				h.openAISecurityAuditError(c, decision)
				return
			}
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

	if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), apiKey.User, apiKey, apiKey.Group, subscription, gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)); err != nil {
		reqLog.Info("agnes_video.billing_eligibility_check_failed", zap.Error(err))
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		h.errorResponse(c, status, code, message)
		return
	}

	sessionSeed := body
	if len(sessionSeed) == 0 && strings.TrimSpace(taskID) != "" {
		sessionSeed = []byte(taskID)
	}
	sessionHash := h.gatewayService.GenerateExplicitSessionHash(c, sessionSeed)
	boundLookupAccountID := int64(0)
	if endpoint == gatewaycore.AgnesVideoEndpointStatus || endpoint == gatewaycore.AgnesVideoEndpointContent {
		sessionHash = gatewaycore.AgnesVideoTaskSessionHash(taskID, subject.UserID, apiKey.ID)
		boundLookupAccountID, err = h.gatewayService.ResolveAgnesVideoTaskAccount(
			c.Request.Context(), apiKey.GroupID, taskID, subject.UserID, apiKey.ID,
		)
		if err != nil || boundLookupAccountID <= 0 {
			reqLog.Info("agnes_video.task_owner_binding_missing", zap.Error(err))
			h.errorResponse(c, http.StatusNotFound, "not_found_error", "Video request not found")
			return
		}
	}
	requestCtx := c.Request.Context()
	var failedAccountIDs map[int64]struct{}
	var lastFailoverErr *domain.UpstreamFailoverError
	switchCount := 0
	maxAccountSwitches := h.maxAccountSwitches
	if maxAccountSwitches <= 0 {
		maxAccountSwitches = 3
	}
	routingStart := time.Now()
	var requiredCapability domain.OpenAIEndpointCapability

	for {
		if failoverClientGone(c) {
			return
		}
		selection, scheduleDecision, err := h.gatewayService.SelectAccountWithSchedulerForCapability(
			requestCtx,
			apiKey.GroupID,
			"",
			sessionHash,
			requestModel,
			failedAccountIDs,
			openaiws.OpenAIUpstreamTransportHTTPSSE,
			requiredCapability,
			false,
			false,
			false,
			domain.PlatformOpenAI,
		)
		_ = scheduleDecision
		if err != nil {
			if failoverClientGone(c) {
				reqLog.Info("agnes_video.account_select_aborted_client_disconnected", zap.Error(err))
				return
			}
			reqLog.Warn("agnes_video.account_select_failed",
				zap.Error(err),
				// This set contains accounts that were selected earlier and then
				// failed over or became unschedulable while waiting. It is not the
				// scheduler's capability-filter count.
				zap.Int("failed_account_count", len(failedAccountIDs)),
			)
			if errors.Is(err, appscheduler.ErrPriorityAdmissionUnavailable) {
				h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Service temporarily unavailable, please retry later")
				return
			}
			if len(failedAccountIDs) == 0 {
				cls := classifyNoAccountErrorFromGin(c, h.gatewayService, apiKey, requestModel, requestModel, domain.PlatformOpenAI)
				if !cls.ModelNotFound {
					markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
				}
				h.errorResponse(c, cls.Status, cls.ErrType, cls.Message)
				return
			}
			if lastFailoverErr != nil {
				h.handleFailoverExhausted(c, lastFailoverErr, false)
			} else {
				h.errorResponse(c, http.StatusBadGateway, "api_error", "Upstream request failed")
			}
			return
		}
		if selection == nil || selection.Account == nil {
			cls := classifyNoAccountErrorFromGin(c, h.gatewayService, apiKey, requestModel, requestModel, domain.PlatformOpenAI)
			if !cls.ModelNotFound {
				markOpsRoutingCapacityLimited(c)
			}
			h.errorResponse(c, cls.Status, cls.ErrType, cls.Message)
			return
		}
		if boundLookupAccountID > 0 && selection.Account.ID != boundLookupAccountID {
			reqLog.Warn("agnes_video.task_bound_account_unavailable",
				zap.Int64("bound_account_id", boundLookupAccountID),
				zap.Int64("selected_account_id", selection.Account.ID),
			)
			h.errorResponse(c, http.StatusNotFound, "not_found_error", "Video request not found")
			return
		}

		account := selection.Account
		setOpsSelectedAccount(c, account.ID, account.Platform)
		c.Request = c.Request.WithContext(accounttransport.WithAccountEgressContext(c.Request.Context(), account, h.cfg))

		accountReleaseFunc, acquireOutcome := h.acquireResponsesAccountSlot(c, apiKey.GroupID, sessionHash, selection, false, &streamStarted, reqLog)
		if acquireOutcome == accountSlotAcquireReschedule {
			addFailedAccountID(&failedAccountIDs, account.ID)
			continue
		}
		if acquireOutcome != accountSlotAcquireReady {
			return
		}

		ops.SetOpsLatencyMs(c, ops.OpsRoutingLatencyMsKey, time.Since(routingStart).Milliseconds())
		forwardStart := time.Now()
		writerSizeBeforeForward := c.Writer.Size()
		result, err := func() (*domain.OpenAIForwardResult, error) {
			defer func() {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
			}()
			return h.gatewayService.ForwardAgnesVideo(requestCtx, c, account, endpoint, taskID, body, contentType)
		}()

		forwardDurationMs := time.Since(forwardStart).Milliseconds()
		upstreamLatencyMs, _ := getContextInt64(c, ops.OpsUpstreamLatencyMsKey)
		responseLatencyMs := forwardDurationMs
		if upstreamLatencyMs > 0 && forwardDurationMs > upstreamLatencyMs {
			responseLatencyMs = forwardDurationMs - upstreamLatencyMs
		}
		ops.SetOpsLatencyMs(c, ops.OpsResponseLatencyMsKey, responseLatencyMs)

		if err != nil {
			var failoverErr *domain.UpstreamFailoverError
			if errors.As(err, &failoverErr) {
				lastFailoverErr = failoverErr
				if failoverClientGone(c) {
					reqLog.Info("agnes_video.failover_aborted_client_disconnected",
						zap.Int64("account_id", account.ID),
						zap.Int("upstream_status", failoverErr.StatusCode),
					)
					return
				}
				if failoverErr.ShouldReportAccountScheduleFailure() {
					h.gatewayService.ReportOpenAIAccountScheduleResult(account.ID, requestModel, false, nil)
				}
				if c.Writer.Size() != writerSizeBeforeForward {
					reqLog.Warn("agnes_video.failover_aborted_partial_write",
						zap.Int64("account_id", account.ID),
						zap.Int("upstream_status", failoverErr.StatusCode),
					)
					return
				}
				if !failoverErr.ShouldRetryNextAccount() {
					h.handleFailoverExhausted(c, failoverErr, false)
					return
				}
				if endpoint == gatewaycore.AgnesVideoEndpointStatus || endpoint == gatewaycore.AgnesVideoEndpointContent {
					h.handleFailoverExhausted(c, failoverErr, false)
					return
				}
				addFailedAccountID(&failedAccountIDs, account.ID)
				if switchCount >= maxAccountSwitches {
					continue
				}
				switchCount++
				continue
			}
			reqLog.Error("agnes_video.forward_error", zap.Error(err))
			h.errorResponse(c, http.StatusBadGateway, "api_error", "Upstream request failed")
			return
		}

		if result == nil {
			reqLog.Error("agnes_video.nil_result")
			h.errorResponse(c, http.StatusInternalServerError, "api_error", "Internal error")
			return
		}

		h.gatewayService.ReportOpenAIAccountScheduleResult(account.ID, requestModel, true, nil)
		if endpoint == gatewaycore.AgnesVideoEndpointGenerations && strings.TrimSpace(result.ResponseID) != "" {
			if err := h.gatewayService.BindAgnesVideoTaskAccount(
				requestCtx, apiKey.GroupID, result.ResponseID, subject.UserID, apiKey.ID, account.ID,
			); err != nil {
				reqLog.Warn("agnes_video.bind_task_account_failed",
					zap.Int64("account_id", account.ID),
					zap.String("task_id", result.ResponseID),
					zap.Error(err),
				)
			}
		}

		if endpoint == gatewaycore.AgnesVideoEndpointGenerations && strings.TrimSpace(requestModel) != "" {
			recordAgnesVideoUsage(c, h, reqLog, apiKey, subject, subscription, account, result, requestModel, body, taskID)
		}

		// 响应已经在 service 层通过 writeAgnesVideoResponse 写入 gin.Context
		return
	}
}

func recordAgnesVideoUsage(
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
	taskID string,
) {
	userAgent := c.GetHeader("User-Agent")
	clientIP := ip.GetClientIP(c)
	sessionID := gatewaycore.ExtractClientSessionID(c)
	payloadForHash := body
	if len(payloadForHash) == 0 && strings.TrimSpace(taskID) != "" {
		payloadForHash = []byte(taskID)
	}
	inboundEndpoint := GetInboundEndpoint(c)
	upstreamEndpoint := GetUpstreamEndpoint(c, account.Platform)
	quotaPlatform := gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)
	channelUsageFields := appbilling.ChannelUsageFields{
		OriginalModel:      clientRequestedModel(c, requestModel),
		ChannelMappedModel: requestModel,
	}

	h.submitOpenAIUsageRecordTask(c.Request.Context(), result, func(ctx context.Context) {
		if err := h.gatewayService.RecordUsage(ctx, &gatewaycore.OpenAIRecordUsageInput{
			Result:             result,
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
				zap.String("component", "handler.openai_gateway.agnes_video"),
				zap.Int64("user_id", subject.UserID),
				zap.Int64("api_key_id", apiKey.ID),
				zap.Any("group_id", apiKey.GroupID),
				zap.String("model", requestModel),
				zap.Int64("account_id", account.ID),
			).Error("agnes_video.record_usage_failed", zap.Error(err))
			reqLog.Debug("agnes_video.record_usage_failed", zap.Error(err))
		}
	})
}
