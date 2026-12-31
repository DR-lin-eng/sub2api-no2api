package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func (h *GatewayHandler) forwardMessagesWithGroupFallback(c *gin.Context, req *messagesRequest, session messagesSession, subscription *domain.UserSubscription) {
	group := messagesBillingGroup{key: req.key, subscription: subscription}
	if req.key.Group != nil {
		group.fallbackGroupID = req.key.Group.FallbackGroupIDOnInvalidRequest
	}
	// 单账号分组提前设置 SingleAccountRetry 标记，让 Service 层首次 503 就不设模型限流标记。
	// 避免单账号分组收到 503 (MODEL_CAPACITY_EXHAUSTED) 时设 29s 限流，导致后续请求连续快速失败。
	c.Request = c.Request.WithContext(h.gatewayService.WithSingleAntigravityAccountGroupProbe(c.Request.Context(), group.key.GroupID))

	// 可选：本请求新建的会话注册在换号/最终失败时按租约释放（默认关闭，保持空闲超时语义）。
	var sessionLeases *gatewaycore.SessionSlotLeases
	if h.gatewayService.SessionLimitReleaseOnFailureEnabled() {
		sessionLeases = gatewaycore.NewSessionSlotLeases()
		c.Request = c.Request.WithContext(gatewaycore.WithSessionSlotLeases(c.Request.Context(), sessionLeases))
		defer h.gatewayService.ReleaseAllSessionSlotLeases(sessionLeases)
	}

	for {
		fallbackKey := h.forwardMessagesInGroup(c, req, session, group, sessionLeases)
		if fallbackKey == nil {
			return
		}
		group = messagesBillingGroup{key: fallbackKey, fallbackGroupID: group.fallbackGroupID, fallbackUsed: true}
	}
}

// forwardMessagesInGroup returns a new key only when fallback-group admission succeeds.
func (h *GatewayHandler) forwardMessagesInGroup(c *gin.Context, req *messagesRequest, session messagesSession, group messagesBillingGroup, sessionLeases *gatewaycore.SessionSlotLeases) *domain.APIKey {
	poolDenials := newCompositePoolPlatformDenials()
	schedulingCtx := c.Request.Context()
	schedulingGroupID := group.key.GroupID
	fs := NewFailoverState(h.maxAccountSwitches, session.bound)
	fs.SetBoundAccountID(session.boundAccountID)
	sticky := h.gatewayService.NewForwardStickySession(session.key)
	defer sticky.Rollback(c.Request.Context())
	for {
		attemptParsedReq, err := req.parsed.CloneForBody(req.body)
		if err != nil {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body")
			return nil
		}

		// 选择支持该模型的账号
		req.log.Info("sticky.selecting_account",
			zap.String("session_key", session.key),
			zap.Int64("sticky_bound_account_id", session.boundAccountID),
			zap.Bool("has_bound_session", session.bound),
			zap.Int("failed_account_count", len(fs.FailedAccountIDs)),
		)
		selection, err := h.gatewayService.SelectAccountWithLoadAwareness(sticky.SelectionContext(poolDenials.context(schedulingCtx)), schedulingGroupID, session.key, req.model, fs.FailedAccountIDs, req.parsed.MetadataUserID, req.subject.UserID)
		if err != nil {
			if poolDenials.terminal(c.Request.Context(), err, fs.LastFailoverErr) {
				respondCompositePoolAttemptPolicyFailure(c, poolDenials.last, func(c *gin.Context, status int, code, message string) {
					h.handleStreamingAwareError(c, status, code, message, req.streamStarted)
				})
				return nil
			}

			if poolDenials.last.ChannelRestricted && fs.LastFailoverErr == nil {
				cls := classifySelectionError(c, poolDenials.context(schedulingCtx), h.gatewayService, group.key, req.model, req.model, session.platform, err)
				cls = customizeCompositeNoAccountResponse(c, group.key, err, cls)
				h.handleStreamingAwareError(c, cls.Status, cls.ErrType, cls.Message, req.streamStarted)
				return nil
			}
			if h.retryMessagesSelection(c, req, session, group, fs, err) {
				continue
			}
			return nil
		}
		account := selection.Account
		selectionCtx, schedulingKey, fallbackSelected := compositeSelectionScope(schedulingCtx, group.key, selection)
		if fallbackSelected {
			schedulingCtx, schedulingGroupID = selectionCtx, schedulingKey.GroupID
		}
		if schedulingKey.Group != nil && schedulingKey.Group.Platform == domain.PlatformComposite && account.Platform == domain.PlatformOpenAI && !schedulingKey.Group.AllowMessagesDispatch {
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
			if approuting.GenericCompositePoolActive(selectionCtx) {
				poolDenials.reject(account, compositePoolAttemptPolicyFailure{MessagesDispatchForbidden: true})
				fs.ExcludeAccount(account.ID)
				continue
			}
			h.handleStreamingAwareError(c, http.StatusForbidden, "permission_error", "This group does not allow /v1/messages dispatch", req.streamStarted)
			return nil
		}
		setOpsSelectedAccount(c, account.ID, account.Platform)

		// [DEBUG-STICKY] 打印账号选择结果
		req.log.Info("sticky.account_selected",
			zap.Int64("selected_account_id", account.ID),
			zap.String("account_name", account.Name),
			zap.Bool("slot_acquired", selection.Acquired),
			zap.Bool("has_wait_plan", selection.WaitPlan != nil),
			zap.Int64("sticky_bound_account_id", session.boundAccountID),
			zap.Bool("sticky_honored", session.boundAccountID > 0 && session.boundAccountID == account.ID),
		)

		if h.interceptMessages(c, req, selection) {
			return nil
		}
		accountRelease, admission := h.acquireMessagesAccount(c, req, session, schedulingKey.GroupID, selection, fs, sessionLeases)
		switch admission {
		case messagesAccountReselect:
			continue
		case messagesAccountRejected:
			return nil
		}
		account = selection.Account
		attemptReq := *req
		attemptReq.poolAttempt = approuting.GenericCompositePoolActive(selectionCtx) || fallbackSelected
		attemptReq.forwardCtx = selectionCtx
		if fallbackSelected {
			attemptReq.billingMapping = &req.mapping
		}
		attemptReq.delegatedForward, attemptReq.delegatedOpenAIResult = false, nil
		if approuting.GenericCompositePoolActive(selectionCtx) {
			policy := evaluateCompositePoolAttemptPolicyForBillingGroup(selectionCtx, h.billingCacheService, h.openAIGatewayService, group.key, schedulingKey, group.subscription, account, req.model, false)
			if account.Platform == domain.PlatformOpenAI && !schedulingKey.Group.AllowMessagesDispatch {
				policy.Failure.MessagesDispatchForbidden = true
			}
			if policy.Failure.denied() {
				if accountRelease != nil {
					accountRelease()
				}
				poolDenials.reject(account, policy.Failure)
				if !policy.Failure.deniesPlatform() {
					fs.ExcludeAccount(account.ID)
				}
				continue
			}
			attemptReq.forwardCtx, attemptReq.mapping = policy.AttemptCtx, policy.Mapping
		}
		if fallbackSelected && !approuting.GenericCompositePoolActive(selectionCtx) {
			model := req.model
			if rewritten, ok := approuting.ResolvedUpstreamModelFromContext(selectionCtx); ok {
				model = rewritten
			}
			attemptReq.mapping, _ = h.gatewayService.ResolveChannelMappingAndRestrict(selectionCtx, schedulingKey.GroupID, model)
			if !attemptReq.mapping.Mapped && model != req.model {
				attemptReq.mapping.Mapped, attemptReq.mapping.MappedModel = true, model
			}
		}
		policyBody, changed, policyErr := applyCompositePoolReasoningPolicy(c, selectionCtx, schedulingKey, account, attemptParsedReq.Body.Bytes())
		if fallbackSelected {
			policyBody, changed, policyErr = applySelectedAccountReasoningPolicy(c, schedulingKey, account, attemptParsedReq.Body.Bytes())
		}
		if policyErr != nil {
			if accountRelease != nil {
				accountRelease()
			}
			ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalPolicyDenied)
			h.handleStreamingAwareError(c, http.StatusForbidden, "permission_error", policyErr.Error(), req.streamStarted)
			return nil
		}
		if changed {
			if err := attemptParsedReq.ReplaceBody(policyBody); err != nil {
				if accountRelease != nil {
					accountRelease()
				}
				h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to apply reasoning effort policy")
				return nil
			}
		}
		attemptReq.forwardCtx = bindAttemptEffort(attemptReq.forwardCtx, c, schedulingKey, account, req.body, true)
		sticky.Admit(c.Request.Context(), selection)
		result, writerSizeBeforeForward, err, sent := h.sendMessagesAttempt(c, &attemptReq, session, account, attemptParsedReq, fs, accountRelease)
		req.streamStarted = attemptReq.streamStarted
		clearAttemptSafety(c, err)
		if attemptReq.delegatedForward {
			h.recordDelegatedCyberPolicyIfMarked(attemptReq.forwardCtx, c, group.key, account, group.subscription, req.model, req.body, err != nil && attemptReq.delegatedOpenAIResult == nil, attemptReq.mapping)
		} else {
			result = h.recordGatewaySafety(c, group.key, account, group.subscription, req.model, req.body, attemptReq.mapping, result, err, req.stream)
		}
		req.drain.noteForward(account, result, err)
		if !sent {
			return nil
		}
		if err != nil {
			// Beta policy block: return 400 immediately, no failover
			var betaBlockedErr *gatewaycore.BetaBlockedError
			if errors.As(err, &betaBlockedErr) {
				ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalPolicyDenied)
				h.handleStreamingAwareError(c, http.StatusBadRequest, "invalid_request_error", betaBlockedErr.Message, req.streamStarted)
				return nil
			}

			var promptTooLongErr *antigravityupstream.PromptTooLongError
			if errors.As(err, &promptTooLongErr) {
				return h.resolveMessagesFallbackGroup(c, req, group, account, promptTooLongErr)
			}
			var failoverErr *domain.UpstreamFailoverError
			if errors.As(err, &failoverErr) {
				sticky.Failed(c.Request.Context(), account, req.model)
				if h.retryMessagesAccount(c, req, fs, account, account.Platform, writerSizeBeforeForward, failoverErr, sessionLeases) {
					continue
				}
				return nil
			}
			h.logMessagesForwardError(c, &attemptReq, account, writerSizeBeforeForward, err)
			if result != nil {
				sessionLeases.Forget()
				h.submitMessagesUsage(c, &attemptReq, group, account, attemptParsedReq, fs.ForceCacheBillingFor(account.ID), result)
			}
			return nil
		}

		h.incrementMessagesRPM(c, req.log, account)
		sticky.Commit(c.Request.Context(), account.ID)
		sessionLeases.Forget()
		h.submitMessagesUsage(c, &attemptReq, group, account, attemptParsedReq, fs.ForceCacheBillingFor(account.ID), result)
		return nil
	}
}

func (h *GatewayHandler) resolveMessagesFallbackGroup(c *gin.Context, req *messagesRequest, group messagesBillingGroup, account *domain.Account, promptTooLongErr *antigravityupstream.PromptTooLongError) *domain.APIKey {
	req.log.Warn("gateway.prompt_too_long_from_antigravity",
		zap.Any("current_group_id", group.key.GroupID),
		zap.Any("fallback_group_id", group.fallbackGroupID),
		zap.Bool("fallback_used", group.fallbackUsed),
	)
	if !group.fallbackUsed && group.fallbackGroupID != nil && *group.fallbackGroupID > 0 {
		fallbackGroup, err := h.gatewayService.ResolveGroupByID(c.Request.Context(), *group.fallbackGroupID)
		if err != nil {
			req.log.Warn("gateway.resolve_fallback_group_failed", zap.Int64("fallback_group_id", *group.fallbackGroupID), zap.Error(err))
			_ = h.antigravityGatewayService.WriteMappedClaudeError(c, account, promptTooLongErr.StatusCode, promptTooLongErr.RequestID, promptTooLongErr.Body)
			return nil
		}
		if fallbackGroup.Platform != domain.PlatformAnthropic ||
			fallbackGroup.SubscriptionType == domain.SubscriptionTypeSubscription ||
			fallbackGroup.FallbackGroupIDOnInvalidRequest != nil {
			req.log.Warn("gateway.fallback_group_invalid",
				zap.Int64("fallback_group_id", fallbackGroup.ID),
				zap.String("fallback_platform", fallbackGroup.Platform),
				zap.String("fallback_subscription_type", fallbackGroup.SubscriptionType),
			)
			_ = h.antigravityGatewayService.WriteMappedClaudeError(c, account, promptTooLongErr.StatusCode, promptTooLongErr.RequestID, promptTooLongErr.Body)
			return nil
		}
		fallbackAPIKey := cloneAPIKeyWithGroup(req.key, fallbackGroup)
		if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), fallbackAPIKey.User, fallbackAPIKey, fallbackGroup, nil, gatewaycore.PlatformFromAPIKey(fallbackAPIKey)); err != nil {
			status, code, message, retryAfter := billingErrorDetails(err)
			if retryAfter > 0 {
				c.Header("Retry-After", strconv.Itoa(retryAfter))
			}
			h.handleStreamingAwareError(c, status, code, message, req.streamStarted)
			return nil
		}
		// 兜底重试按"直接请求兜底分组"处理：清除强制平台，允许按分组平台调度
		ctx := context.WithValue(approuting.WithoutCompositeRouteContext(c.Request.Context()), ctxkey.ForcePlatform, "")
		c.Request = c.Request.WithContext(ctx)

		return fallbackAPIKey
	}
	_ = h.antigravityGatewayService.WriteMappedClaudeError(c, account, promptTooLongErr.StatusCode, promptTooLongErr.RequestID, promptTooLongErr.Body)
	return nil
}

func (h *GatewayHandler) forwardGeminiMessages(c *gin.Context, req *messagesRequest, session messagesSession, subscription *domain.UserSubscription) {
	fs := NewFailoverState(h.maxAccountSwitchesGemini, session.bound)
	fs.SetBoundAccountID(session.boundAccountID)
	c.Request = c.Request.WithContext(h.gatewayService.WithSingleAntigravityAccountGroupProbe(c.Request.Context(), req.key.GroupID))
	group := messagesBillingGroup{key: req.key, subscription: subscription}
	sticky := h.gatewayService.NewForwardStickySession(session.key)
	defer sticky.Rollback(c.Request.Context())
	for {
		selection, err := h.gatewayService.SelectAccountWithLoadAwareness(sticky.SelectionContext(c.Request.Context()), req.key.GroupID, session.key, req.model, fs.FailedAccountIDs, "", int64(0)) // Gemini 不使用会话限制
		if err != nil {

			if h.retryMessagesSelection(c, req, session, group, fs, err) {
				continue
			}
			return
		}
		setOpsSelectedAccount(c, selection.Account.ID, selection.Account.Platform)
		if h.interceptMessages(c, req, selection) {
			return
		}
		accountReleaseFunc, admission := h.acquireMessagesAccount(c, req, session, req.key.GroupID, selection, fs, nil)
		switch admission {
		case messagesAccountReselect:
			continue
		case messagesAccountRejected:
			return
		}
		account := selection.Account
		sticky.Admit(c.Request.Context(), selection)
		// 转发请求 - 根据账号平台分流
		var result *domain.ForwardResult
		requestCtx := c.Request.Context()
		if fs.SwitchCount > 0 {
			requestCtx = domain.WithAccountSwitchCount(requestCtx, fs.SwitchCount, h.metadataBridgeEnabled())
		}
		// 记录 Forward 前已写入字节数，Forward 后若增加则说明 SSE 内容已发，禁止 failover
		if req.mapping.Mapped {
			requestCtx = appscheduler.WithGatewaySchedulingModel(requestCtx, req.model)
		}
		writerSizeBeforeForward := gatewaycore.OpenAICompactKeepaliveAdjustedWrittenSize(c)
		if account.Platform == domain.PlatformAntigravity {
			result, err = h.antigravityGatewayService.ForwardGemini(
				requestCtx,
				c,
				account,
				req.model,
				"generateContent",
				req.stream,
				req.body,
				session.bound,
				antigravityupstream.WithForwardGeminiSession(derefGroupID(req.key.GroupID), session.key),
			)
		} else {
			result, err = h.geminiCompatService.Forward(requestCtx, c, account, req.body)
		}
		if accountReleaseFunc != nil {
			accountReleaseFunc()
		}
		if err != nil {

			var failoverErr *domain.UpstreamFailoverError
			if errors.As(err, &failoverErr) {
				sticky.Failed(c.Request.Context(), account, req.model)
				if h.retryMessagesAccount(c, req, fs, account, domain.PlatformGemini, writerSizeBeforeForward, failoverErr, nil) {
					continue
				}
				return
			}
			h.logMessagesForwardError(c, req, account, writerSizeBeforeForward, err)
			return
		}

		sticky.Commit(c.Request.Context(), account.ID)
		h.incrementMessagesRPM(c, req.log, account)
		h.submitMessagesUsage(c, req, group, account, req.parsed, fs.ForceCacheBillingFor(account.ID), result)
		return
	}
}

func (h *GatewayHandler) sendMessagesAttempt(c *gin.Context, req *messagesRequest, session messagesSession, account *domain.Account, attemptParsedReq *gatewayprotocol.ParsedRequest, fs *FailoverState, releaseAccount func()) (*domain.ForwardResult, int, error, bool) {
	if releaseAccount != nil {
		defer releaseAccount()
	}
	releaseQueue := h.acquireMessagesUserQueue(c, req, account, attemptParsedReq)
	attemptParsedReq.OnUpstreamAccepted = releaseQueue
	defer func() {
		if releaseQueue != nil {
			releaseQueue()
		}
		attemptParsedReq.OnUpstreamAccepted = nil
	}()

	// 渠道模型映射只作用于本次账号尝试，避免 failover 后污染原始 ParsedRequest。
	if req.mapping.Mapped {
		attemptParsedReq.Model = req.mapping.MappedModel
		if err := attemptParsedReq.ReplaceBody(h.gatewayService.ReplaceModelInBody(attemptParsedReq.Body.Bytes(), req.mapping.MappedModel)); err != nil {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body")
			return nil, 0, nil, false
		}
	}
	// Bedrock CC 兼容：清理 body 专有字段 + 过滤 anthropic-beta header，适用于所有转发路径
	if err := attemptParsedReq.ReplaceBody(h.gatewayService.ApplyBedrockCCCompat(c, attemptParsedReq.Body.Bytes(), attemptParsedReq.Model, account, req.key.GroupID)); err != nil {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body")
		return nil, 0, nil, false
	}
	attemptBody := attemptParsedReq.Body.Bytes()

	// 转发请求 - 根据账号平台分流
	c.Set("parsed_request", attemptParsedReq)
	var result *domain.ForwardResult
	var err error
	requestCtx := req.forwardCtx
	if requestCtx == nil {
		requestCtx = c.Request.Context()
	}
	if fs.SwitchCount > 0 {
		requestCtx = domain.WithAccountSwitchCount(requestCtx, fs.SwitchCount, h.metadataBridgeEnabled())
	}
	if fs.ForceCacheBillingFor(account.ID) {
		requestCtx = gatewaycore.WithForceCacheBilling(requestCtx)
	}
	// 记录 Forward 前已写入字节数，Forward 后若增加则说明 SSE 内容已发，禁止 failover
	writerSizeBeforeForward := gatewaycore.OpenAICompactKeepaliveAdjustedWrittenSize(c)
	if req.poolAttempt && compositePoolAccountDelegatesToOpenAI(account) {
		req.delegatedForward = true
		if h.openAIGatewayService == nil {
			return nil, writerSizeBeforeForward, domain.ErrNoAvailableAccounts, true
		}
		req.delegatedOpenAIResult, err = h.openAIGatewayService.ForwardAsAnthropic(requestCtx, c, account, attemptBody, "", "")
		result = adaptOpenAIForwardResultToForwardResult(req.delegatedOpenAIResult)

	} else if account.Platform == domain.PlatformAntigravity && account.Type != domain.AccountTypeAPIKey {
		result, err = h.antigravityGatewayService.Forward(requestCtx, c, account, attemptBody, session.bound)
	} else {
		result, err = h.gatewayService.Forward(requestCtx, c, account, attemptParsedReq)
	}

	return result, writerSizeBeforeForward, err, true
}

func (h *GatewayHandler) acquireMessagesUserQueue(c *gin.Context, req *messagesRequest, account *domain.Account, attemptParsedReq *gatewayprotocol.ParsedRequest) func() {
	var queueRelease func()
	umqMode := h.getUserMsgQueueMode(account, attemptParsedReq)

	switch umqMode {
	case config.UMQModeSerialize:
		// 串行模式：获取锁 + RPM 延迟 + 释放（当前行为不变）
		baseRPM := account.GetBaseRPM()
		release, qErr := h.userMsgQueueHelper.AcquireWithWait(
			c, account.ID, baseRPM, req.stream, &req.streamStarted,
			h.cfg.Gateway.UserMessageQueue.WaitTimeout(),
			req.log,
		)
		if qErr != nil {
			// fail-open: 记录 warn，不阻止请求
			req.log.Warn("gateway.umq_acquire_failed",
				zap.Int64("account_id", account.ID),
				zap.Error(qErr),
			)
		} else {
			queueRelease = release
		}

	case config.UMQModeThrottle:
		// 软性限速：仅施加 RPM 自适应延迟，不阻塞并发
		baseRPM := account.GetBaseRPM()
		if tErr := h.userMsgQueueHelper.ThrottleWithPing(
			c, account.ID, baseRPM, req.stream, &req.streamStarted,
			h.cfg.Gateway.UserMessageQueue.WaitTimeout(),
			req.log,
		); tErr != nil {
			req.log.Warn("gateway.umq_throttle_failed",
				zap.Int64("account_id", account.ID),
				zap.Error(tErr),
			)
		}

	default:
		if umqMode != "" {
			req.log.Warn("gateway.umq_unknown_mode",
				zap.String("mode", umqMode),
				zap.Int64("account_id", account.ID),
			)
		}
	}

	return wrapReleaseOnDone(req.slotCtx, queueRelease)
}
