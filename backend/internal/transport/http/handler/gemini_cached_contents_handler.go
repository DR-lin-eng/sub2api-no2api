package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/geminicache"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	pkghttputil "github.com/DR-lin-eng/sub2api-no2api/internal/shared/httputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// geminiCachedContentAuth returns the API key of an enabled Gemini cache request.
func (h *GatewayHandler) geminiCachedContentAuth(c *gin.Context) (*domain.APIKey, middleware.AuthSubject, bool) {
	if !h.geminiCachedContentService.Enabled() {
		googleError(c, http.StatusNotFound, "Not found")
		return nil, middleware.AuthSubject{}, false
	}
	apiKey, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		googleError(c, http.StatusUnauthorized, "Invalid API key")
		return nil, middleware.AuthSubject{}, false
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		googleError(c, http.StatusInternalServerError, "User context not found")
		return nil, middleware.AuthSubject{}, false
	}
	if !middleware.HasForcePlatform(c) && effectiveAPIKeyPlatform(c, apiKey) != domain.PlatformGemini {
		googleError(c, http.StatusBadRequest, "API key group platform is not gemini")
		return nil, middleware.AuthSubject{}, false
	}
	return apiKey, subject, true
}

func writeGeminiCachedContentError(c *gin.Context, err error) {
	var reqErr *geminiupstream.GeminiCachedContentRequestError
	var upErr *geminiupstream.GeminiCachedContentUpstreamError
	switch {
	case errors.As(err, &reqErr):
		googleError(c, http.StatusBadRequest, reqErr.Message)
	case errors.As(err, &upErr):
		msg := strings.TrimSpace(upstreamerror.ExtractUpstreamErrorMessage(upErr.Body))
		if msg == "" {
			msg = http.StatusText(upErr.StatusCode)
		}
		googleError(c, upErr.StatusCode, msg)
	case errors.Is(err, geminiupstream.ErrGeminiCachedContentNotFound):
		c.Data(http.StatusForbidden, "application/json", []byte(geminicache.NotFoundResponse))
	case errors.Is(err, geminiupstream.ErrGeminiCachedContentUnavailable), errors.Is(err, geminiupstream.ErrGeminiCachedContentNoAccount):
		googleError(c, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, geminiupstream.ErrGeminiCachedContentBusy):
		googleError(c, http.StatusConflict, err.Error())
	case errors.Is(err, geminiupstream.ErrGeminiCachedContentLimit):
		googleError(c, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, context.Canceled):
		failoverClientGone(c)
	default:
		googleError(c, http.StatusInternalServerError, "Failed to process cached content")
	}
}

// GeminiCachedContentsCreate handles POST /v1beta/cachedContents.
func (h *GatewayHandler) GeminiCachedContentsCreate(c *gin.Context) {
	apiKey, subject, ok := h.geminiCachedContentAuth(c)
	if !ok {
		return
	}
	body, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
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
	req, err := h.geminiCachedContentService.ParseCreate(body)
	if err != nil {
		writeGeminiCachedContentError(c, err)
		return
	}
	reqLog := requestLogger(c, "handler.gemini_cached_contents.create",
		zap.Int64("user_id", subject.UserID), zap.Int64("api_key_id", apiKey.ID), zap.String("model", req.Model))
	setOpsRequestContext(c, req.Model, false)
	pricingCtx, pricingAt := appscheduler.WithGatewayTokenRequestPricing(c.Request.Context())
	c.Request = c.Request.WithContext(pricingCtx)
	if decision := h.checkSecurityAudit(c, reqLog, apiKey, subject, domain.ContentModerationProtocolGemini, req.Model, body); decision != nil && !decision.AllowNextStage {
		googleSecurityAuditError(c, decision)
		return
	}
	channelMapping, _ := h.gatewayService.ResolveChannelMappingAndRestrict(c.Request.Context(), apiKey.GroupID, req.Model)
	routedModel := req.Model
	if channelMapping.Mapped {
		routedModel = channelMapping.MappedModel
	}
	subscription, _ := middleware.GetSubscriptionFromContext(c)
	geminiConcurrency := NewConcurrencyHelper(h.concurrencyHelper.concurrencyService, SSEPingFormatNone, 0)
	streamStarted := false
	userReleaseFunc, err := geminiConcurrency.AcquireUserSlotWithWait(c, subject.UserID, subject.Concurrency, false, &streamStarted)
	if err != nil {
		status, _, message := concurrencyErrorResponse(err, "user")
		googleError(c, status, message)
		return
	}
	userReleaseFunc = wrapReleaseOnDone(c.Request.Context(), userReleaseFunc)
	if userReleaseFunc != nil {
		defer userReleaseFunc()
	}
	quotaPlatform := gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)
	if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), apiKey.User, apiKey, apiKey.Group, subscription, quotaPlatform); err != nil {
		status, _, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		googleError(c, status, message)
		return
	}
	start := time.Now()
	record, account, err := h.geminiCachedContentService.Create(c.Request.Context(), geminiupstream.GeminiCachedContentCreateInput{
		APIKey: apiKey, Request: req, RoutedModel: routedModel,
	})
	if err != nil {
		if errors.Is(err, domain.ErrChannelModelRestricted) {
			cls := classifyChannelRestriction(c, req.Model)
			googleError(c, cls.Status, cls.Message)
			return
		}
		reqLog.Info("gemini.cached_content_create_failed", zap.Error(err))
		writeGeminiCachedContentError(c, err)
		return
	}
	setOpsSelectedAccount(c, account.ID, account.Platform)
	result := geminiupstream.GeminiCachedContentCreateResult(record, time.Since(start), h.geminiCachedContentService.CreateStorageTokenHours(record))
	result.UpstreamPriceMultiplier = h.geminiCachedContentService.CreateUpstreamPriceMultiplier(account, record)
	h.submitGeminiCachedContentUsage(c, apiKey, subscription, account, record, result, quotaPlatform, pricingAt, body,
		clientRequestedUsageFields(c, channelMapping, req.Model, record.UpstreamModel))
	c.JSON(http.StatusOK, geminiupstream.GeminiCachedContentView(record))
}

// GeminiCachedContentsList handles GET /v1beta/cachedContents.
func (h *GatewayHandler) GeminiCachedContentsList(c *gin.Context) {
	apiKey, _, ok := h.geminiCachedContentAuth(c)
	if !ok {
		return
	}
	pageSize := 0
	if raw := strings.TrimSpace(c.Query("pageSize")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			googleError(c, http.StatusBadRequest, "invalid pageSize")
			return
		}
		pageSize = n
	}
	records, next, err := h.geminiCachedContentService.List(c.Request.Context(), apiKey, pageSize, c.Query("pageToken"))
	if err != nil {
		writeGeminiCachedContentError(c, err)
		return
	}
	views := make([]map[string]any, 0, len(records))
	for _, record := range records {
		views = append(views, geminiupstream.GeminiCachedContentView(record))
	}
	resp := gin.H{}
	if len(views) > 0 {
		resp["cachedContents"] = views
	}
	if next != "" {
		resp["nextPageToken"] = next
	}
	c.JSON(http.StatusOK, resp)
}

// GeminiCachedContentsGet handles GET /v1beta/cachedContents/:cacheID.
func (h *GatewayHandler) GeminiCachedContentsGet(c *gin.Context) {
	apiKey, _, ok := h.geminiCachedContentAuth(c)
	if !ok {
		return
	}
	record, err := h.geminiCachedContentService.Get(c.Request.Context(), apiKey, c.Param("cacheID"))
	if err != nil {
		writeGeminiCachedContentError(c, err)
		return
	}
	c.JSON(http.StatusOK, geminiupstream.GeminiCachedContentView(record))
}

// GeminiCachedContentsPatch handles PATCH /v1beta/cachedContents/:cacheID.
func (h *GatewayHandler) GeminiCachedContentsPatch(c *gin.Context) {
	apiKey, _, ok := h.geminiCachedContentAuth(c)
	if !ok {
		return
	}
	body, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		googleError(c, http.StatusBadRequest, "Failed to read request body")
		return
	}
	updateMask := c.Query("updateMask")
	if updateMask == "" {
		updateMask = c.Query("update_mask")
	}
	storageBilling := h.geminiCachedContentService.StorageBillingEnabled()
	subscription, _ := middleware.GetSubscriptionFromContext(c)
	quotaPlatform := gatewaycore.QuotaPlatform(c.Request.Context(), apiKey)
	pricingAt := time.Time{}
	if storageBilling {
		// A TTL extension prepays storage, so it needs the same billing gate as creation.
		if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), apiKey.User, apiKey, apiKey.Group, subscription, quotaPlatform); err != nil {
			status, _, message, retryAfter := billingErrorDetails(err)
			if retryAfter > 0 {
				c.Header("Retry-After", strconv.Itoa(retryAfter))
			}
			googleError(c, status, message)
			return
		}
		var pricingCtx context.Context
		pricingCtx, pricingAt = appscheduler.WithGatewayTokenRequestPricing(c.Request.Context())
		c.Request = c.Request.WithContext(pricingCtx)
	}
	start := time.Now()
	record, account, extension, err := h.geminiCachedContentService.Patch(c.Request.Context(), apiKey, c.Param("cacheID"), body, updateMask)
	if err != nil {
		writeGeminiCachedContentError(c, err)
		return
	}
	if tokenHours := h.geminiCachedContentService.ExtendStorageTokenHours(record, extension); tokenHours > 0 && account != nil {
		result := geminiupstream.GeminiCachedContentExtendResult(record, time.Since(start), tokenHours)
		h.submitGeminiCachedContentUsage(c, apiKey, subscription, account, record, result, quotaPlatform, pricingAt, body,
			appbilling.ChannelUsageFields{OriginalModel: record.Model, ChannelMappedModel: record.Model})
	}
	c.JSON(http.StatusOK, geminiupstream.GeminiCachedContentView(record))
}

// submitGeminiCachedContentUsage records creation or TTL-extension usage on
// the reliable usage path; the request ID makes retries bill once.
func (h *GatewayHandler) submitGeminiCachedContentUsage(
	c *gin.Context,
	apiKey *domain.APIKey,
	subscription *domain.UserSubscription,
	account *domain.Account,
	record *ports.GeminiCachedContent,
	result *domain.ForwardResult,
	quotaPlatform string,
	pricingAt time.Time,
	body []byte,
	channelUsageFields appbilling.ChannelUsageFields,
) {
	input := &gatewaycore.RecordUsageLongContextInput{
		Result:                result,
		QuotaPlatform:         quotaPlatform,
		APIKey:                apiKey,
		User:                  apiKey.User,
		Account:               account,
		Subscription:          subscription,
		PricingAt:             pricingAt,
		InboundEndpoint:       GetInboundEndpoint(c),
		UpstreamEndpoint:      GetUpstreamEndpoint(c, account.Platform),
		UserAgent:             c.GetHeader("User-Agent"),
		IPAddress:             ip.GetClientIP(c),
		RequestPayloadHash:    appbilling.HashUsageRequestPayload(body),
		LongContextThreshold:  200000,
		LongContextMultiplier: 2.0,
		APIKeyService:         h.apiKeyService,
		ChannelUsageFields:    channelUsageFields,
	}
	h.submitUsageRecordTask(c.Request.Context(), func(ctx context.Context) {
		if err := h.gatewayService.RecordUsageWithLongContext(ctx, input); err != nil {
			logger.L().With(
				zap.String("component", "handler.gemini_cached_contents"),
				zap.Int64("api_key_id", apiKey.ID),
				zap.Int64("account_id", account.ID),
				zap.String("cache", record.PublicID),
			).Error("gemini.cached_content_record_usage_failed", zap.Error(err))
		}
	})
}

// GeminiCachedContentsDelete handles DELETE /v1beta/cachedContents/:cacheID.
func (h *GatewayHandler) GeminiCachedContentsDelete(c *gin.Context) {
	apiKey, _, ok := h.geminiCachedContentAuth(c)
	if !ok {
		return
	}
	if err := h.geminiCachedContentService.Delete(c.Request.Context(), apiKey, c.Param("cacheID")); err != nil {
		writeGeminiCachedContentError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}

// resolveGeminiCachedContentBinding writes the error response when it fails.
func (h *GatewayHandler) resolveGeminiCachedContentBinding(c *gin.Context, apiKey *domain.APIKey, body []byte) (*geminiupstream.GeminiCachedContentBinding, bool) {
	if !h.geminiCachedContentService.Enabled() {
		return nil, true
	}
	binding, err := h.geminiCachedContentService.ResolveBinding(c.Request.Context(), apiKey, body)
	if err != nil {
		writeGeminiCachedContentError(c, err)
		return nil, false
	}
	if binding != nil {
		c.Request = c.Request.WithContext(geminiupstream.WithGeminiCachedContentBound(c.Request.Context()))
	}
	return binding, true
}

// geminiBoundCacheSelection pins scheduling to the cache-holding account.
func (h *GatewayHandler) geminiBoundCacheSelection(ctx context.Context, account *domain.Account) *appscheduler.AccountSelectionResult {
	release, acquired, err := h.concurrencyHelper.TryAcquireAccountSlot(ctx, account.ID, account.Concurrency)
	if err == nil && acquired {
		return &appscheduler.AccountSelectionResult{Account: account, Acquired: true, ReleaseFunc: release}
	}
	timeout, maxWaiting := 30*time.Second, 3
	if h.cfg != nil {
		if h.cfg.Gateway.Scheduling.StickySessionWaitTimeout > 0 {
			timeout = h.cfg.Gateway.Scheduling.StickySessionWaitTimeout
		}
		if h.cfg.Gateway.Scheduling.StickySessionMaxWaiting > 0 {
			maxWaiting = h.cfg.Gateway.Scheduling.StickySessionMaxWaiting
		}
	}
	return &appscheduler.AccountSelectionResult{Account: account, WaitPlan: &appscheduler.AccountWaitPlan{
		AccountID: account.ID, MaxConcurrency: account.Concurrency, Timeout: timeout, MaxWaiting: maxWaiting,
	}}
}
