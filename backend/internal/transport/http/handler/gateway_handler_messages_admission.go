package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type messagesAccountAdmission uint8

const (
	messagesAccountReady messagesAccountAdmission = iota
	messagesAccountReselect
	messagesAccountRejected
)

func (h *GatewayHandler) interceptMessages(c *gin.Context, req *messagesRequest, selection *appscheduler.AccountSelectionResult) bool {
	account := selection.Account
	if account.IsInterceptWarmupEnabled() {
		interceptType := detectInterceptType(req.body, req.model, req.parsed.MaxTokens, req.claudeCodeClient)
		if interceptType != InterceptTypeNone {
			if selection.Acquired && selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
			if req.stream {
				sendMockInterceptStream(c, req.model, interceptType)
			} else {
				sendMockInterceptResponse(c, req.model, interceptType)
			}
			return true
		}
	}

	return false
}

func (h *GatewayHandler) acquireMessagesAccount(c *gin.Context, req *messagesRequest, session messagesSession, groupID *int64, selection *appscheduler.AccountSelectionResult, fs *FailoverState, sessionLeases *gatewaycore.SessionSlotLeases) (func(), messagesAccountAdmission) {
	account := selection.Account
	var err error
	accountReleaseFunc := selection.ReleaseFunc
	if !selection.Acquired {
		if selection.WaitPlan == nil {
			markOpsRoutingCapacityLimited(c)
			req.log.Warn("gateway.select_account_no_slot_no_wait_plan",
				zap.Int64("account_id", account.ID),
				zap.String("model", req.model),
				zap.String("platform", session.platform),
			)
			h.handleStreamingAwareError(c, http.StatusServiceUnavailable, "api_error", "No available accounts", req.streamStarted)
			return nil, messagesAccountRejected
		}
		if h.concurrencyHelper.concurrencyService.PriorityAdmissionEnabledForRequest(c.Request.Context()) {
			accountReleaseFunc, err = h.concurrencyHelper.AcquireAccountSlotWithPriorityWaitTimeout(
				c,
				account.ID,
				selection.WaitPlan.MaxConcurrency,
				selection.WaitPlan.MaxWaiting,
				selection.WaitPlan.Timeout,
				int64(len(req.body)),
				req.stream,
				&req.streamStarted,
			)
			if err != nil {
				if shouldLogConcurrencyAcquireError(err) {
					req.log.Warn("gateway.account_slot_priority_acquire_failed", zap.Int64("account_id", account.ID), zap.Error(err))
				}
				h.handleConcurrencyError(c, err, "account", req.streamStarted)
				return nil, messagesAccountRejected
			}
		} else {
			accountWaitCounted := false
			canWait, err := h.concurrencyHelper.IncrementAccountWaitCount(c.Request.Context(), account.ID, selection.WaitPlan.MaxWaiting)
			if err != nil {
				req.log.Warn("gateway.account_wait_counter_increment_failed", zap.Int64("account_id", account.ID), zap.Error(err))
			} else if !canWait {
				req.log.Info("gateway.account_wait_queue_full",
					zap.Int64("account_id", account.ID),
					zap.Int("max_waiting", selection.WaitPlan.MaxWaiting),
				)
				h.handleStreamingAwareErrorWithCode(c, http.StatusTooManyRequests, "rate_limit_error", gatewayQueueFullCode, "Too many pending requests, please retry later", req.streamStarted)
				return nil, messagesAccountRejected
			}
			if err == nil && canWait {
				accountWaitCounted = true
			}
			releaseWait := func() {
				if accountWaitCounted {
					h.concurrencyHelper.DecrementAccountWaitCount(c.Request.Context(), account.ID)
					accountWaitCounted = false
				}
			}

			accountReleaseFunc, err = h.concurrencyHelper.AcquireAccountSlotWithWaitTimeout(
				c,
				account.ID,
				selection.WaitPlan.MaxConcurrency,
				selection.WaitPlan.Timeout,
				req.stream,
				&req.streamStarted,
			)
			if err != nil {
				req.log.Warn("gateway.account_slot_acquire_failed", zap.Int64("account_id", account.ID), zap.Error(err))
				releaseWait()
				h.handleConcurrencyError(c, err, "account", req.streamStarted)
				return nil, messagesAccountRejected
			}
			// Slot acquired: no longer waiting in queue.
			releaseWait()
		}
		if err := h.gatewayService.EnsureAccountSchedulableAfterWait(c.Request.Context(), groupID, session.key, account.ID); err != nil {
			if accountReleaseFunc != nil {
				accountReleaseFunc()
			}
			if errors.Is(err, gatewaycore.ErrAccountSchedulingChanged) {
				req.log.Info("gateway.account_reschedule_after_wait", zap.Int64("account_id", account.ID))
				fs.ExcludeAccount(account.ID)
				h.gatewayService.ReleaseSessionSlotLease(sessionLeases, account.ID)
				return nil, messagesAccountReselect
			}
			req.log.Warn("gateway.account_recheck_after_wait_failed", zap.Int64("account_id", account.ID), zap.Error(err))
			h.handleStreamingAwareError(c, http.StatusServiceUnavailable, "api_error", "Account scheduling state is unavailable", req.streamStarted)
			return nil, messagesAccountRejected
		}
	}
	admissionCtx := appscheduler.ContextWithSelectionProfitGate(c.Request.Context(), selection)
	latest, vetoed, reason := h.gatewayService.GatewayProfitControlVetoLatest(admissionCtx, account)
	if vetoed {
		if accountReleaseFunc != nil {
			accountReleaseFunc()
		}
		req.log.Debug("gateway.account_slot_profit_vetoed", zap.Int64("account_id", account.ID), zap.String("reason", reason))
		if fs.RecordProfitVeto(account.ID) == FailoverExhausted {
			req.log.Warn("gateway.profit_veto_attempts_exhausted", zap.Int("profit_veto_count", fs.ProfitVetoCount()))
			markOpsRoutingCapacityLimited(c)
			h.handleStreamingAwareError(c, http.StatusServiceUnavailable, "api_error", profitVetoExhaustedMessage, req.streamStarted)
			return nil, messagesAccountRejected
		}
		h.gatewayService.ReleaseSessionSlotLease(sessionLeases, account.ID)
		return nil, messagesAccountReselect
	}
	account = latest
	selection.Account = latest
	if selection.ProfitGateActive() || !selection.Acquired {
		if err := h.gatewayService.BindStickySessionAfterProfitAdmission(admissionCtx, groupID, session.key, account.ID); err != nil {
			req.log.Warn("gateway.bind_sticky_session_after_profit_admission_failed", zap.Int64("account_id", account.ID), zap.Error(err))
		}
	}

	return wrapReleaseOnDone(c.Request.Context(), accountReleaseFunc), messagesAccountReady
}

func (h *GatewayHandler) retryMessagesSelection(c *gin.Context, req *messagesRequest, session messagesSession, group messagesBillingGroup, fs *FailoverState, err error) bool {
	if errors.Is(err, appscheduler.ErrPriorityAdmissionUnavailable) {
		h.handleStreamingAwareError(c, http.StatusServiceUnavailable, "api_error", "Service temporarily unavailable, please retry later", req.streamStarted)
		return false
	}
	if len(fs.FailedAccountIDs) == 0 {
		cls := classifyNoAccountErrorFromGin(c, h.gatewayService, group.key, req.model, req.model, session.platform)
		if !cls.ModelNotFound {
			markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
		}
		fields := []zap.Field{
			zap.String("model", req.model),
			zap.Int64p("group_id", group.key.GroupID),
			zap.String("platform", session.platform),
		}
		if session.platform != domain.PlatformGemini {
			fields = append(fields, zap.Bool("fallback_used", group.fallbackUsed))
		}
		req.log.Warn("gateway.select_account_no_available", append(fields, zap.Bool("model_not_found", cls.ModelNotFound), zap.Error(err))...)
		message := cls.Message
		if !cls.ModelNotFound {
			message = "No available accounts: " + err.Error()
		}
		h.handleStreamingAwareError(c, cls.Status, cls.ErrType, message, req.streamStarted)
		return false
	}
	action := fs.HandleSelectionExhausted(c.Request.Context())
	switch action {
	case FailoverContinue:
		ctx := domain.WithSingleAccountRetry(c.Request.Context(), true, h.metadataBridgeEnabled())
		c.Request = c.Request.WithContext(ctx)
		return true
	case FailoverCanceled:
		failoverClientGone(c)
		return false
	default: // FailoverExhausted
		if fs.LastFailoverErr != nil {
			h.handleFailoverExhausted(c, fs.LastFailoverErr, session.platform, req.streamStarted)
		} else {
			h.handleFailoverExhaustedSimple(c, 502, req.streamStarted)
		}
		return false
	}
}

func (h *GatewayHandler) retryMessagesAccount(c *gin.Context, req *messagesRequest, fs *FailoverState, account *domain.Account, errorPlatform string, writerSizeBeforeForward int, failoverErr *domain.UpstreamFailoverError, sessionLeases *gatewaycore.SessionSlotLeases) bool {
	if h.gatewayService.IsDistillationGroupRequest(c, account) {
		h.handleFailoverExhausted(c, failoverErr, account.Platform, req.streamStarted)
		return false
	}
	// 流式内容已写入客户端，无法撤销，禁止 failover 以防止流拼接腐化
	if c.Writer.Size() != writerSizeBeforeForward {
		h.handleFailoverExhausted(c, failoverErr, errorPlatform, true)
		return false
	}
	action := fs.HandleFailoverError(c.Request.Context(), h.gatewayService, account.ID, account.Platform, account.GetPoolModeRetryCount(), failoverErr)
	switch action {
	case FailoverContinue:
		h.gatewayService.ReleaseSessionSlotLease(sessionLeases, account.ID)
		return true
	case FailoverExhausted:
		h.handleFailoverExhausted(c, fs.LastFailoverErr, errorPlatform, req.streamStarted)
		return false
	case FailoverCanceled:
		failoverClientGone(c)
		return false
	}

	return false
}

func (h *GatewayHandler) logMessagesForwardError(c *gin.Context, req *messagesRequest, account *domain.Account, writerSizeBeforeForward int, err error) {
	upstreamErrorAlreadyCommunicated := compositePoolDelegatedForwardErrorAlreadyCommunicated(c, req.delegatedForward, writerSizeBeforeForward, err)
	wroteFallback := false
	if !upstreamErrorAlreadyCommunicated {
		wroteFallback = h.ensureForwardErrorResponse(c, req.streamStarted)
	}
	forwardFailedFields := []zap.Field{
		zap.Int64("account_id", account.ID),
		zap.String("account_name", account.Name),
		zap.String("account_platform", account.Platform),
		zap.Bool("fallback_error_response_written", wroteFallback),
		zap.Bool("upstream_error_response_already_written", upstreamErrorAlreadyCommunicated),
		zap.Error(err),
	}
	if account.Proxy != nil {
		forwardFailedFields = append(forwardFailedFields,
			zap.Int64("proxy_id", account.Proxy.ID),
			zap.String("proxy_name", account.Proxy.Name),
			zap.String("proxy_host", account.Proxy.Host),
			zap.Int("proxy_port", account.Proxy.Port),
		)
	} else if account.ProxyID != nil {
		forwardFailedFields = append(forwardFailedFields, zap.Int64p("proxy_id", account.ProxyID))
	}
	req.log.Error("gateway.forward_failed", forwardFailedFields...)
}

func (h *GatewayHandler) resolveMessagesSession(c *gin.Context, req *messagesRequest) messagesSession {
	// 设置请求所属分组 ID（用于渠道级功能判断，如 WebSearch 模拟）
	req.parsed.GroupID = req.key.GroupID

	// 计算粘性会话hash
	req.parsed.SessionContext = &gatewayprotocol.SessionContext{
		ClientIP:  ip.GetClientIP(c),
		UserAgent: c.GetHeader("User-Agent"),
		APIKeyID:  req.key.ID,
	}
	sessionHash := h.gatewayService.GenerateSessionHash(req.parsed)

	// [DEBUG-STICKY] 打印会话 hash 生成结果
	req.log.Info("sticky.session_hash_generated",
		zap.String("session_hash", sessionHash),
		zap.String("metadata_user_id_raw", req.parsed.MetadataUserID),
	)

	// 获取平台：优先使用强制平台（/antigravity 路由），其次使用 composite 解析出的目标平台，否则使用分组平台
	platform := ""
	if forcePlatform, ok := middleware2.GetForcePlatformFromContext(c); ok {
		platform = forcePlatform
	} else if resolvedPlatform, ok := approuting.ResolvedTargetPlatformFromContext(c.Request.Context()); ok {
		platform = resolvedPlatform
	} else if req.key.Group != nil {
		platform = req.key.Group.Platform
	}
	sessionKey := sessionHash
	if platform == domain.PlatformGemini && sessionHash != "" {
		sessionKey = "gemini:" + sessionHash
	}

	// 查询粘性会话绑定的账号 ID
	var sessionBoundAccountID int64
	if sessionKey != "" {
		sessionBoundAccountID, _ = h.gatewayService.GetCachedSessionAccountID(c.Request.Context(), req.key.GroupID, sessionKey)
		// [DEBUG-STICKY] 打印粘性会话查询结果
		req.log.Info("sticky.cache_lookup",
			zap.String("session_key", sessionKey),
			zap.Int64("bound_account_id", sessionBoundAccountID),
		)
		if sessionBoundAccountID > 0 {
			prefetchedGroupID := int64(0)
			if req.key.GroupID != nil {
				prefetchedGroupID = *req.key.GroupID
			}
			ctx := domain.WithPrefetchedStickySession(c.Request.Context(), sessionBoundAccountID, prefetchedGroupID, h.metadataBridgeEnabled())
			c.Request = c.Request.WithContext(ctx)
		}
	} else {
		req.log.Info("sticky.no_session_key", zap.String("session_hash", sessionHash))
	}
	// 判断是否真的绑定了粘性会话：有 sessionKey 且已经绑定到某个账号
	hasBoundSession := sessionKey != "" && sessionBoundAccountID > 0

	return messagesSession{platform: platform, key: sessionKey, boundAccountID: sessionBoundAccountID, bound: hasBoundSession}
}

func (h *GatewayHandler) commitMessagesStickySession(c *gin.Context, req *messagesRequest, session messagesSession, groupID *int64, account *domain.Account, attemptedAccountIDs []int64) {
	// 绑定粘性会话（成功转发后原子 CAS 绑定/刷新，不覆盖并发请求的新绑定）
	// - 无现有绑定（首次请求）：若未被并发请求改绑则创建绑定
	// - 选中账号与原粘性账号一致：仅当仍指向该账号时刷新 TTL
	// - 本次请求经历了故障转移（len(attemptedAccountIDs) > 1）：若仍指向空或本轮已失败账号则改绑到当前成功账号
	// - 粘性账号仅因负载/RPM 被临时跳过（首跳即选其他账号）：不覆盖原绑定，
	//   下次请求粘性账号恢复后仍可命中
	shouldWriteBackSticky := session.boundAccountID == 0 || session.boundAccountID == account.ID || len(attemptedAccountIDs) > 1
	if session.key != "" && shouldWriteBackSticky {
		var failedOverAccountIDs []int64
		if len(attemptedAccountIDs) > 1 {
			failedOverAccountIDs = attemptedAccountIDs[:len(attemptedAccountIDs)-1]
		}
		bindCtx, cancelBind := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 5*time.Second)
		bindErr := h.gatewayService.BindStickySessionUnlessRebound(bindCtx, groupID, session.key, account.ID, failedOverAccountIDs)
		cancelBind()
		if err := bindErr; err != nil {
			req.log.Warn("gateway.bind_sticky_session_failed", zap.Int64("account_id", account.ID), zap.Error(err))
		}
	}
}
