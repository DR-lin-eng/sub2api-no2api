package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/httputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func (h *OpenAIGatewayHandler) GrokVoice(c *gin.Context) {
	started := false
	defer h.recoverResponsesPanic(c, &started)
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil || key.GroupID == nil || key.Group == nil || key.Group.Platform != domain.PlatformGrok {
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
		h.errorResponse(c, 404, "not_found_error", "Voice API is only available for Grok groups")
		return
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID != key.UserID {
		h.errorResponse(c, 401, "authentication_error", "Invalid API key")
		return
	}
	log := requestLogger(c, "handler.grok_voice")
	if !h.ensureResponsesDependencies(c, log) {
		return
	}
	const model = gateway.GrokVoiceSelectionModel
	if key.Group.ModelAllowlistEnabled() && !key.Group.ModelAllowlist.Allows(model) {
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalModelConfiguration)
		h.errorResponse(c, 404, "model_not_found", "Voice is not enabled in this group")
		return
	}
	endpoint, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(c.FullPath(), "/v1"), "/"), "/")
	body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		if handleRequestBodyReadError(c, err) {
			return
		}
		status, message := requestBodyReadFailure(log, c.Request, err)
		h.errorResponse(c, status, "invalid_request_error", message)
		return
	}
	h.concurrencyHelper.SetPriorityAdmissionPendingBytes(c, int64(len(body)))
	v, err := gateway.ParseGrokVoiceRequest(endpoint, c.Param("voice_id"), strings.HasSuffix(c.FullPath(), "/audio"), body)
	if err != nil {
		h.errorResponse(c, 400, "invalid_request_error", err.Error())
		return
	}
	setOpenAIClientTransportHTTP(c)
	setOpsRequestContext(c, v.Endpoint, false)
	ctx, at := h.gatewayService.WithOpenAIRequestPricingContext(c.Request.Context(), key.GroupID)
	c.Request = c.Request.WithContext(ctx)
	if v.Text != "" {
		audit, _ := json.Marshal(map[string]string{"model": model, "input": v.Text})
		if dec := h.checkSecurityAudit(c, log, key, subject, domain.ContentModerationProtocolOpenAIResponses, model, audit); dec != nil && !dec.AllowNextStage {
			h.openAISecurityAuditError(c, dec)
			return
		}
	}
	sub, _ := middleware.GetSubscriptionFromContext(c)
	releaseUser, ok := h.acquireResponsesUserSlot(c, subject.UserID, subject.Concurrency, false, &started, log)
	if !ok {
		return
	}
	if releaseUser != nil {
		defer releaseUser()
	}
	platform := gateway.QuotaPlatform(ctx, key)
	billingFailure := func(err error) {
		status, code, message, retry := billingErrorDetails(err)
		if retry > 0 {
			c.Header("Retry-After", strconv.Itoa(retry))
		}
		h.errorResponse(c, status, code, message)
	}
	if err := h.billingCacheService.CheckBillingEligibility(ctx, key.User, key, key.Group, sub, platform); err != nil {
		billingFailure(err)
		return
	}
	if v.Units > 0 {
		release, err := reserveInflightBalance(ctx, h.billingCacheService, h.gatewayService, key, sub, func() billing.InflightEstimateRequest {
			return billing.InflightEstimateRequest{Model: v.Endpoint, Kind: billing.InflightEstimateGrokVoice, VoiceUnits: v.Units}
		})
		if err != nil {
			billingFailure(err)
			return
		}
		defer release()
	}
	excluded := map[int64]struct{}{}
	var last *domain.UpstreamFailoverError
	for attempt := 0; attempt < 4 && ctx.Err() == nil; attempt++ {
		sel, err := h.gatewayService.SelectGrokVoiceAccount(ctx, key, v, excluded)
		if err != nil || sel == nil || sel.Account == nil {
			if last != nil {
				break
			}
			if errors.Is(err, gateway.ErrGrokVoiceNotFound) {
				h.errorResponse(c, 404, "not_found_error", "Voice not found")
				return
			}
			cls := classifySelectionError(c, ctx, h.gatewayService, key, model, model, domain.PlatformGrok, err)
			h.errorResponse(c, cls.Status, cls.ErrType, cls.Message)
			return
		}
		setOpsSelectedAccount(c, sel.Account.ID, domain.PlatformGrok)
		release, outcome := h.acquireResponsesAccountSlot(c, key.GroupID, "", sel, false, &started, log)
		if outcome == accountSlotAcquireFailed {
			return
		}
		if outcome != accountSlotAcquireReady {
			if v.ID != "" {
				break
			}
			excluded[sel.Account.ID] = struct{}{}
			continue
		}
		account := sel.Account
		result, err := func() (*domain.OpenAIForwardResult, error) {
			if release != nil {
				defer release()
			}
			if endpoint == "custom-voices" && v.ID == "" && c.Request.Method == http.MethodGet {
				limit, err := strconv.Atoi(c.DefaultQuery("limit", "100"))
				if err != nil || limit < 1 || limit > 1000 {
					h.errorResponse(c, 400, "invalid_request_error", "Invalid limit")
					return nil, nil
				}
				voices, err := h.gatewayService.ListGrokVoices(ctx, key, c.Query("pagination_token"), limit+1)
				if err != nil {
					return nil, err
				}
				var next any
				if len(voices) > limit {
					voices = voices[:limit]
					var cursor struct {
						ID string `json:"voice_id"`
					}
					if err := json.Unmarshal(voices[limit-1], &cursor); err != nil {
						return nil, err
					}
					next = cursor.ID
				}
				c.JSON(200, gin.H{"voices": voices, "pagination_token": next})
				return nil, nil
			}
			return h.gatewayService.ForwardGrokVoice(ctx, c, key, account, v, body)
		}()
		if err == nil {
			if result == nil {
				return
			}
			input := &gateway.OpenAIRecordUsageInput{Result: result, APIKey: key, User: key.User, Account: account, Subscription: sub, InboundEndpoint: GetInboundEndpoint(c), UpstreamEndpoint: result.UpstreamEndpoint, UserAgent: c.GetHeader("User-Agent"), IPAddress: ip.GetClientIP(c), RequestPayloadHash: billing.HashUsageRequestPayload(body), APIKeyService: h.apiKeyService, QuotaPlatform: platform, PricingAt: at}
			h.submitMandatoryUsageRecordTask(ctx, func(ctx context.Context) {
				if err := h.gatewayService.RecordUsage(ctx, input); err != nil {
					log.Error("grok_voice.record_usage_failed", zap.Error(err))
				}
			})
			return
		}
		if c.Writer.Written() || ops.IsResponseCommitted(c) {
			return
		}
		if !errors.As(err, &last) {
			h.errorResponse(c, 502, "upstream_error", "Voice request failed")
			return
		}
		// Owner-bound resources and non-idempotent creates cannot be replayed.
		if endpoint == "custom-voices" || v.ID != "" || !last.ShouldRetryNextAccount() {
			break
		}
		excluded[account.ID] = struct{}{}
	}
	if ctx.Err() != nil {
		return
	}
	if last != nil {
		h.handleFailoverExhausted(c, last, false)
		return
	}
	h.errorResponse(c, 503, "api_error", "No available Grok accounts")
}
