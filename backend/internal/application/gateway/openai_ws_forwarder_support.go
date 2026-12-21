package gateway

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// An event id, response.created, and failed or partial responses are useful
// diagnostics, but only the successful terminal response can be a parent.
// response.done is the existing compatibility spelling.
func openAIWSCompletedParentID(eventType string, response gjson.Result) string {
	if eventType != "response.completed" && eventType != "response.done" {
		return ""
	}
	if status := response.Get("status"); status.Exists() && status.String() != "completed" &&
		(eventType != "response.done" || status.String() != "done") {
		return ""
	}
	if response.Get("error").Type != gjson.Null {
		return ""
	}
	id := response.Get("id")
	if id.Type != gjson.String {
		return ""
	}
	return strings.Clone(strings.TrimSpace(id.Str))
}

func (s *OpenAIGatewayService) isOpenAIWSGeneratePrewarmEnabled() bool {
	return s != nil && s.cfg != nil && s.cfg.Gateway.OpenAIWS.PrewarmGenerateEnabled
}

func (s *OpenAIGatewayService) shouldPerformOpenAIWSGeneratePrewarm(account *domain.Account) bool {
	return s.isOpenAIWSGeneratePrewarmEnabled() || account.IsCodexPrewarmContinuationEnabled()
}

type openAIWSPrewarmFirstOutputGuard struct {
	c               *gin.Context
	startedAt       time.Time
	timeout         time.Duration
	originalModel   string
	reasoningEffort string
}

// performOpenAIWSGeneratePrewarm 在 WSv2 下执行可选的 generate=false 预热。
// 全局预热默认关闭；账号级 Codex 续发开关可独立启用空业务预热。
// 失败时按可恢复错误回退到 HTTP。
func (s *OpenAIGatewayService) performOpenAIWSGeneratePrewarm(
	ctx context.Context,
	lease *openaiws.OpenAIWSConnLease,
	decision domain.OpenAIWSProtocolDecision,
	payload map[string]any,
	previousResponseID string,
	reqBody map[string]any,
	account *domain.Account,
	stateStore ports.OpenAIWSStateStore,
	groupID int64,
	firstOutputGuard *openAIWSPrewarmFirstOutputGuard,
) error {
	if s == nil {
		return nil
	}
	if lease == nil || account == nil {
		openaiws.LogOpenAIWSModeInfo("prewarm_skip reason=invalid_state has_lease=%v has_account=%v", lease != nil, account != nil)
		return nil
	}
	connID := strings.TrimSpace(lease.ConnID())
	codexContinuationEnabled := account.IsCodexPrewarmContinuationEnabled()
	if !s.shouldPerformOpenAIWSGeneratePrewarm(account) {
		return nil
	}
	if codexContinuationEnabled && openaiws.OpenAIWSCodexPrewarmContinuationAbandoned(ctx) {
		openaiws.LogOpenAIWSModeInfo("prewarm_skip account_id=%d conn_id=%s reason=continuation_closed_before_output", account.ID, connID)
		return nil
	}
	if decision.Transport != domain.OpenAIUpstreamTransportResponsesWebsocketV2 {
		openaiws.LogOpenAIWSModeInfo(
			"prewarm_skip account_id=%d conn_id=%s reason=transport_not_v2 transport=%s",
			account.ID,
			connID,
			openaiws.NormalizeOpenAIWSLogValue(string(decision.Transport)),
		)
		return nil
	}
	if strings.TrimSpace(previousResponseID) != "" {
		openaiws.LogOpenAIWSModeInfo(
			"prewarm_skip account_id=%d conn_id=%s reason=has_previous_response_id previous_response_id=%s",
			account.ID,
			connID,
			openaiws.TruncateOpenAIWSLogValue(previousResponseID, openaiws.OpenAIWSIDValueMaxLen),
		)
		return nil
	}
	if lease.IsPrewarmed() && !codexContinuationEnabled {
		openaiws.LogOpenAIWSModeInfo("prewarm_skip account_id=%d conn_id=%s reason=already_prewarmed", account.ID, connID)
		return nil
	}
	toolContinuation := NeedsToolContinuation(reqBody)
	if codexContinuationEnabled {
		// Tool definitions and tool_choice are stable prewarm properties. Only
		// existing tool-call/output context makes this an in-progress chain that
		// must not be replaced with a fresh empty prewarm.
		toolContinuation = openaiws.HasCodexPrewarmBusinessContinuation(reqBody)
	}
	if toolContinuation {
		openaiws.LogOpenAIWSModeInfo("prewarm_skip account_id=%d conn_id=%s reason=tool_continuation", account.ID, connID)
		return nil
	}
	rewriteRoles := false
	if codexContinuationEnabled && firstOutputGuard != nil {
		rewriteRoles = !s.codexSimulationSettingsSnapshot(ctx, firstOutputGuard.c).CodexPrewarmRoleRewriteDisabled
	}
	prewarmStart := time.Now()
	prewarmModel := strings.TrimSpace(openaiws.OpenAIWSPayloadString(payload, "model"))
	if mapped := strings.TrimSpace(account.GetMappedModel(prewarmModel)); mapped != "" {
		prewarmModel = mapped
	}
	openaiws.LogOpenAIWSModeInfo("prewarm_start account_id=%d conn_id=%s", account.ID, connID)

	prewarmPayload := make(map[string]any, len(payload)+1)
	for k, v := range payload {
		prewarmPayload[k] = v
	}
	if codexContinuationEnabled {
		// Keep the stable request properties (model, instructions, tools, etc.)
		// while omitting all business input from the warmup request.
		prewarmPayload["input"] = []any{}
	}
	// The probe does not generate output. Budget only the business turn.
	delete(prewarmPayload, "max_output_tokens")
	prewarmPayload["generate"] = false
	prewarmPayloadJSON := openaiws.PayloadAsJSONBytes(prewarmPayload)

	if err := lease.WriteJSONWithContextTimeout(ctx, prewarmPayload, s.openAIWSWriteTimeout()); err != nil {
		lease.MarkBroken()
		openaiws.LogOpenAIWSModeInfo(
			"prewarm_write_fail account_id=%d conn_id=%s cause=%s",
			account.ID,
			connID,
			openaiws.TruncateOpenAIWSLogValue(err.Error(), openaiws.OpenAIWSLogValueMaxLen),
		)
		return openaiws.WrapOpenAIWSFallback("prewarm_write", err)
	}
	openaiws.LogOpenAIWSModeInfo("prewarm_write_sent account_id=%d conn_id=%s payload_bytes=%d", account.ID, connID, len(prewarmPayloadJSON))

	prewarmResponseID := ""
	prewarmEventCount := 0
	prewarmTerminalCount := 0
	for {
		readCtx := ctx
		var cancelRead context.CancelFunc
		var firstOutputDeadline time.Time
		if firstOutputGuard != nil && firstOutputGuard.timeout > 0 {
			firstOutputDeadline = firstOutputGuard.startedAt.Add(firstOutputGuard.timeout)
			remaining := time.Until(firstOutputDeadline)
			if remaining <= 0 {
				lease.MarkBroken()
				return s.newOpenAIFirstOutputTimeoutError(
					ctx, firstOutputGuard.c, account, firstOutputGuard.startedAt,
					firstOutputGuard.originalModel, firstOutputGuard.reasoningEffort,
					firstOutputGuard.timeout, "websocket_prewarm", lease.HandshakeHeaders(),
				)
			}
			readCtx, cancelRead = context.WithTimeout(ctx, remaining)
		}
		message, readErr := lease.ReadMessageWithContextTimeout(readCtx, s.openAIWSReadTimeout())
		if cancelRead != nil {
			cancelRead()
		}
		if readErr != nil && !firstOutputDeadline.IsZero() && ctx.Err() == nil && !time.Now().Before(firstOutputDeadline) {
			lease.MarkBroken()
			return s.newOpenAIFirstOutputTimeoutError(
				ctx, firstOutputGuard.c, account, firstOutputGuard.startedAt,
				firstOutputGuard.originalModel, firstOutputGuard.reasoningEffort,
				firstOutputGuard.timeout, "websocket_prewarm", lease.HandshakeHeaders(),
			)
		}
		if readErr != nil {
			lease.MarkBroken()
			closeStatus, closeReason := openaiws.SummarizeOpenAIWSReadCloseError(readErr)
			openaiws.LogOpenAIWSModeInfo(
				"prewarm_read_fail account_id=%d conn_id=%s close_status=%s close_reason=%s cause=%s events=%d",
				account.ID,
				connID,
				closeStatus,
				closeReason,
				openaiws.TruncateOpenAIWSLogValue(readErr.Error(), openaiws.OpenAIWSLogValueMaxLen),
				prewarmEventCount,
			)
			return openaiws.WrapOpenAIWSFallback("prewarm_"+openaiws.ClassifyOpenAIWSReadFallbackReason(readErr), readErr)
		}

		eventType, eventResponseID, response := openaiws.ParseOpenAIWSEventEnvelope(message)
		if eventType == "" {
			if !openAIResponsesCapacityFailure(message) {
				continue
			}
			eventType = "error"
		}
		prewarmEventCount++
		if !account.IsOpenAIOAuth() && prewarmResponseID == "" && eventResponseID != "" {
			prewarmResponseID = eventResponseID
		}
		if prewarmEventCount <= openaiws.OpenAIWSPrewarmEventLogHead || eventType == "error" || openaiws.IsOpenAIWSTerminalEvent(eventType) {
			openaiws.LogOpenAIWSModeInfo(
				"prewarm_event account_id=%d conn_id=%s idx=%d type=%s bytes=%d",
				account.ID,
				connID,
				prewarmEventCount,
				openaiws.TruncateOpenAIWSLogValue(eventType, openaiws.OpenAIWSLogValueMaxLen),
				len(message),
			)
		}

		if eventType == "error" || eventType == "response.failed" {
			if denied := openAIEventWorkspaceIPFailure(account, message, nil); denied != nil {
				lease.MarkBroken()
				return denied
			}
		}
		if eventType == "error" {
			errCodeRaw, errTypeRaw, errMsgRaw := openaiws.ParseOpenAIWSErrorEventFields(message)
			errMsg := strings.TrimSpace(errMsgRaw)
			if errMsg == "" {
				errMsg = "OpenAI websocket prewarm error"
			}
			fallbackReason, canFallback := openaiws.ClassifyOpenAIWSErrorEventFromRaw(errCodeRaw, errTypeRaw, errMsgRaw)
			if fallbackReason != "upgrade_required" && fallbackReason != "ws_unsupported" &&
				fallbackReason != "ws_connection_limit_reached" && fallbackReason != "previous_response_not_found" &&
				fallbackReason != "invalid_encrypted_content" {
				if failoverErr := s.handleOpenAIWSPreOutputFailure(
					ctx,
					account,
					prewarmModel,
					openaiws.OpenAIWSErrorHTTPStatusFromRaw(errCodeRaw, errTypeRaw),
					lease.HandshakeHeaders(),
					message,
					errMsg,
				); failoverErr != nil {
					lease.MarkBroken()
					return failoverErr
				}
			}
			s.persistOpenAIWSRateLimitSignal(ctx, account, lease.HandshakeHeaders(), message, errCodeRaw, errTypeRaw, errMsgRaw, prewarmModel)
			errCode, errType, errMessage := openaiws.SummarizeOpenAIWSErrorEventFieldsFromRaw(errCodeRaw, errTypeRaw, errMsgRaw)
			openaiws.LogOpenAIWSModeInfo(
				"prewarm_error_event account_id=%d conn_id=%s idx=%d fallback_reason=%s can_fallback=%v err_code=%s err_type=%s err_message=%s",
				account.ID,
				connID,
				prewarmEventCount,
				openaiws.TruncateOpenAIWSLogValue(fallbackReason, openaiws.OpenAIWSLogValueMaxLen),
				canFallback,
				errCode,
				errType,
				errMessage,
			)
			lease.MarkBroken()
			if canFallback {
				return openaiws.WrapOpenAIWSFallback("prewarm_"+fallbackReason, errors.New(errMsg))
			}
			return openaiws.WrapOpenAIWSFallback("prewarm_error_event", errors.New(errMsg))
		}

		if openaiws.IsOpenAIWSTerminalEvent(eventType) {
			if openaiws.NormalizeOpenAIWSTerminalEvent(eventType) == "response.failed" {
				errCodeRaw, errTypeRaw, _ := openaiws.ParseOpenAIWSErrorEventFields(message)
				statusCode := openaiws.OpenAIWSPayloadStatusCode(message)
				if statusCode == 0 {
					statusCode = openaiws.OpenAIWSErrorHTTPStatusFromRaw(errCodeRaw, errTypeRaw)
				}
				if failoverErr := s.handleOpenAIWSPreOutputFailure(
					ctx,
					account,
					prewarmModel,
					statusCode,
					lease.HandshakeHeaders(),
					message,
					upstreamerror.InternalExtractUpstreamErrorMessage(message),
				); failoverErr != nil {
					lease.MarkBroken()
					return failoverErr
				}
			}
			if account.IsOpenAIOAuth() {
				prewarmResponseID = openAIWSCompletedParentID(eventType, response)
				if prewarmResponseID == "" || !gjson.ValidBytes(message) {
					lease.MarkBroken()
					return openaiws.WrapOpenAIWSFallback("prewarm_invalid_completion", errors.New("OpenAI websocket prewarm did not return a completed response id"))
				}
			}
			prewarmTerminalCount++
			break
		}
	}

	if codexContinuationEnabled {
		rewrittenUserMessages := openaiws.ApplyCodexPrewarmContinuationPayload(payload, prewarmResponseID, rewriteRoles)
		openaiws.LogOpenAIWSModeInfo(
			"prewarm_business_prepared account_id=%d conn_id=%s previous_response_id=%s user_roles_rewritten=%d instructions_preserved=%v",
			account.ID,
			connID,
			openaiws.TruncateOpenAIWSLogValue(prewarmResponseID, openaiws.OpenAIWSIDValueMaxLen),
			rewrittenUserMessages,
			gatewayprotocol.HasNonEmptyString(payload["instructions"]),
		)
	}

	lease.MarkPrewarmed()
	// OAuth warmups are private to this lease. Only the business response
	// should publish a reusable account/connection binding.
	if !account.IsOpenAIOAuth() && prewarmResponseID != "" && stateStore != nil {
		ttl := s.openAIWSResponseStickyTTL()
		openaiws.LogOpenAIWSBindResponseAccountWarn(groupID, account.ID, prewarmResponseID, stateStore.BindResponseAccount(ctx, groupID, prewarmResponseID, account.ID, ttl))
		stateStore.BindResponseConn(prewarmResponseID, lease.ConnID(), ttl)
	}
	openaiws.LogOpenAIWSModeInfo(
		"prewarm_done account_id=%d conn_id=%s response_id=%s events=%d terminal_events=%d duration_ms=%d",
		account.ID,
		connID,
		openaiws.TruncateOpenAIWSLogValue(prewarmResponseID, openaiws.OpenAIWSIDValueMaxLen),
		prewarmEventCount,
		prewarmTerminalCount,
		time.Since(prewarmStart).Milliseconds(),
	)
	return nil
}

// handleOpenAIWSPreOutputFailure converts a retryable WS error before semantic
// output into the common account-failover contract.
func (s *OpenAIGatewayService) handleOpenAIWSPreOutputFailure(
	ctx context.Context,
	account *domain.Account,
	canonicalModel string,
	statusCode int,
	headers http.Header,
	payload []byte,
	message string,
) *domain.UpstreamFailoverError {
	// Prewarm and its business request reach this path before the general
	// WS overload classifier. Keep the request's backoff and retry budget.
	if gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload) {
		failure := openaiws.NewOpenAIWSOverloadFailoverError(headers, payload, message)
		if s.handleOpenAIAccountUpstreamError(ctx, account, failure.StatusCode, headers, payload, canonicalModel) {
			failure.RetryableOnSameAccount = false
		}
		return failure
	}
	if !openaiws.ShouldFailoverOpenAIWSPreOutputFailure(statusCode, payload) {
		return nil
	}
	s.handleOpenAIAccountUpstreamError(ctx, account, statusCode, headers, payload, canonicalModel)
	return openaiws.NewOpenAIWSPreOutputFailoverError(statusCode, headers, payload, message)
}

func (s *OpenAIGatewayService) handleOpenAIWSTerminalTransientFailure(ctx context.Context, account *domain.Account, canonicalModel string, headers http.Header, payload []byte) string {
	eventType, _, _ := openaiws.ParseOpenAIWSEventEnvelope(payload)
	terminalEvent := openaiws.NormalizeOpenAIWSTerminalEvent(eventType)
	if terminalEvent != "response.failed" {
		return terminalEvent
	}
	status := openaiws.OpenAIWSPayloadTransientStatus(payload)
	if status != 0 {
		s.handleOpenAIAccountUpstreamError(ctx, account, status, headers, payload, canonicalModel)
	}
	return terminalEvent
}

func (s *OpenAIGatewayService) handleOpenAIWSErrorEventTransientFailure(ctx context.Context, account *domain.Account, canonicalModel string, headers http.Header, payload []byte) {
	eventType, _, _ := openaiws.ParseOpenAIWSEventEnvelope(payload)
	if eventType != "error" {
		return
	}
	status := openaiws.OpenAIWSPayloadTransientStatus(payload)
	if status != 0 {
		s.handleOpenAIAccountUpstreamError(ctx, account, status, headers, payload, canonicalModel)
	}
}

func (s *OpenAIGatewayService) handleOpenAIWSDialTransientFailure(ctx context.Context, account *domain.Account, canonicalModel string, err error) {
	var dialErr *openaiws.OpenAIWSDialError
	if !errors.As(err, &dialErr) || dialErr == nil || !gatewayprotocol.ShouldCooldownOpenAITransientUpstreamError(dialErr.StatusCode, dialErr.ResponseBody) {
		return
	}
	s.handleOpenAIAccountUpstreamError(ctx, account, dialErr.StatusCode, dialErr.ResponseHeaders, dialErr.ResponseBody, canonicalModel)
}

// SelectAccountByPreviousResponseID 按 previous_response_id 命中账号粘连。
// 未命中或账号不可用时返回 (nil, nil)，由调用方继续走常规调度。
func (s *OpenAIGatewayService) SelectAccountByPreviousResponseID(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requireCompact bool,
) (*scheduler.AccountSelectionResult, error) {
	return s.SelectAccountByPreviousResponseIDForCapability(ctx, groupID, previousResponseID, requestedModel, excludedIDs, "", requireCompact)
}

func (s *OpenAIGatewayService) SelectAccountByPreviousResponseIDForCapability(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredCapability domain.OpenAIEndpointCapability,
	requireCompact bool,
) (*scheduler.AccountSelectionResult, error) {
	if s == nil {
		return nil, nil
	}
	accountID, account, responseID, store := s.resolveAccountByPreviousResponseIDForCapability(ctx, groupID, previousResponseID, requestedModel, excludedIDs, requiredCapability, requireCompact)
	if accountID <= 0 || account == nil || store == nil {
		return nil, nil
	}

	if vetoed, _ := scheduler.OpenAIImageSizeVetoReason(scheduler.WithOpenAIImageSizeStickyAccount(ctx, accountID), account); vetoed {
		return nil, nil
	}

	result, acquireErr := s.TryAcquireAccountSlot(ctx, accountID, account.Concurrency)
	if errors.Is(acquireErr, scheduler.ErrPriorityAdmissionUnavailable) {
		return nil, acquireErr
	}
	if acquireErr == nil && result.Acquired {
		openaiws.LogOpenAIWSBindResponseAccountWarn(
			gatewayprotocol.DerefGroupID(groupID),
			accountID,
			responseID,
			store.BindResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID, accountID, s.openAIWSResponseStickyTTL()),
		)
		return &scheduler.AccountSelectionResult{
			Account:     account,
			Acquired:    true,
			ReleaseFunc: result.ReleaseFunc,
		}, nil
	}

	cfg := s.SchedulingConfig()
	if s.concurrencyService != nil {
		return &scheduler.AccountSelectionResult{
			Account: account,
			WaitPlan: &scheduler.AccountWaitPlan{
				AccountID:      accountID,
				MaxConcurrency: account.Concurrency,
				Timeout:        cfg.StickySessionWaitTimeout,
				MaxWaiting:     cfg.StickySessionMaxWaiting,
			},
		}, nil
	}
	return nil, nil
}

func (s *OpenAIGatewayService) ResolveAccountIDByPreviousResponseIDForScheduler(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredCapability domain.OpenAIEndpointCapability,
	requireCompact bool,
) int64 {
	accountID, _, _, _ := s.resolveAccountByPreviousResponseIDForCapability(ctx, groupID, previousResponseID, requestedModel, excludedIDs, requiredCapability, requireCompact)
	return accountID
}

// OpenAIWSPreviousResponseAffinityTracked reports whether previous_response_id
// continuations are pinned to this account. Only WSv2 transports keep that
// binding; HTTP bridge and HTTP fallbacks rebuild context locally instead.
func (s *OpenAIGatewayService) OpenAIWSPreviousResponseAffinityTracked(account *domain.Account) bool {
	if s == nil || account == nil {
		return false
	}
	return s.getOpenAIWSProtocolResolver().Resolve(account).Transport == domain.OpenAIUpstreamTransportResponsesWebsocketV2
}

func (s *OpenAIGatewayService) resolveAccountByPreviousResponseIDForCapability(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredCapability domain.OpenAIEndpointCapability,
	requireCompact bool,
) (int64, *domain.Account, string, ports.OpenAIWSStateStore) {
	if s == nil {
		return 0, nil, "", nil
	}
	responseID := strings.TrimSpace(previousResponseID)
	if responseID == "" {
		return 0, nil, "", nil
	}
	store := s.getOpenAIWSStateStore()
	if store == nil {
		return 0, nil, "", nil
	}

	accountID, err := store.GetResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID)
	if err != nil || accountID <= 0 {
		return 0, nil, "", nil
	}
	if excludedIDs != nil {
		if _, excluded := excludedIDs[accountID]; excluded {
			return 0, nil, "", nil
		}
	}

	account, err := s.GetSchedulableAccount(ctx, accountID)
	if err != nil || account == nil ||
		(s.cfg.SimpleModeGroupIsolationEnabled() && !account.MatchesSchedulingGroup(groupID)) {
		_ = store.DeleteResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID)
		return 0, nil, "", nil
	}
	if !codexContinuationSchedulingMatches(ctx, account) {
		return 0, nil, "", nil
	}
	// 非 WSv2 场景（如 force_http/全局关闭）不应使用 previous_response_id 粘连，
	// 以保持“回滚到 HTTP”后的历史行为一致性。
	if s.getOpenAIWSProtocolResolver().Resolve(account).Transport != domain.OpenAIUpstreamTransportResponsesWebsocketV2 {
		return 0, nil, "", nil
	}
	if gatewayprotocol.ShouldClearStickySessionWithContext(ctx, account, requestedModel) || !account.IsOpenAI() || !account.IsSchedulableWithContext(ctx) {
		_ = store.DeleteResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID)
		return 0, nil, "", nil
	}
	if !scheduler.ParentHealthyForShadow(account, s.parentAccountLookup(ctx)) {
		_ = store.DeleteResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID)
		return 0, nil, "", nil
	}
	if requestedModel != "" && !scheduler.SupportsOpenAIRequestModel(ctx, account, requestedModel, requireCompact) {
		return 0, nil, "", nil
	}
	if !account.SupportsOpenAIEndpointCapability(requiredCapability) {
		return 0, nil, "", nil
	}
	// Quota auto-pause must also gate the previous_response_id sticky path; otherwise an
	// account over its 5h/7d threshold keeps serving the same response chain even though
	// normal scheduling skips it. Pause is transient, so fall through to normal scheduling
	// without deleting the binding (the window may reset before the next turn).
	if paused, _ := scheduler.ShouldAutoPauseOpenAIAccountByQuota(ctx, account); paused {
		return 0, nil, "", nil
	}
	if s.IsOpenAIAccountRequestRuntimeBlocked(account, requestedModel) {
		_ = store.DeleteResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID)
		return 0, nil, "", nil
	}
	if s.schedulerSnapshot != nil && s.accountRepo != nil {
		latest, latestErr := s.accountRepo.GetByID(ctx, account.ID)
		if latestErr != nil || latest == nil ||
			(s.cfg.SimpleModeGroupIsolationEnabled() && !latest.MatchesSchedulingGroup(groupID)) {
			_ = store.DeleteResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID)
			return 0, nil, "", nil
		}
		if !codexContinuationSchedulingMatches(ctx, latest) {
			return 0, nil, "", nil
		}
		if gatewayprotocol.ShouldClearStickySessionWithContext(ctx, latest, requestedModel) || !latest.IsOpenAI() || !latest.IsSchedulableWithContext(ctx) {
			_ = store.DeleteResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID)
			return 0, nil, "", nil
		}
		if !scheduler.ParentHealthyForShadow(latest, s.parentAccountLookup(ctx)) {
			_ = store.DeleteResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID)
			return 0, nil, "", nil
		}
		if requestedModel != "" && !scheduler.SupportsOpenAIRequestModel(ctx, latest, requestedModel, requireCompact) {
			return 0, nil, "", nil
		}
		if !latest.SupportsOpenAIEndpointCapability(requiredCapability) {
			return 0, nil, "", nil
		}
		if paused, _ := scheduler.ShouldAutoPauseOpenAIAccountByQuota(ctx, latest); paused {
			return 0, nil, "", nil
		}
		if s.IsOpenAIAccountRequestRuntimeBlocked(latest, requestedModel) {
			_ = store.DeleteResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID)
			return 0, nil, "", nil
		}
		account = latest
	}
	if requireCompact && scheduler.OpenAICompactSupportTier(account) == 0 {
		_ = store.DeleteResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID)
		return 0, nil, "", nil
	}
	return accountID, account, responseID, store
}

func (s *OpenAIGatewayService) persistOpenAIWSRateLimitSignal(ctx context.Context, account *domain.Account, headers http.Header, responseBody []byte, codeRaw, errTypeRaw, msgRaw string, canonicalModel ...string) {
	if s == nil || s.rateLimitService == nil || account == nil || account.Platform != domain.PlatformOpenAI {
		return
	}
	if !openaiws.IsOpenAIWSRateLimitError(codeRaw, errTypeRaw, msgRaw) {
		return
	}
	s.handleOpenAIAccountUpstreamError(ctx, account, http.StatusTooManyRequests, headers, responseBody, canonicalModel...)
}

func (s *OpenAIGatewayService) openAIWSFallbackCooldown() time.Duration {
	if s == nil || s.cfg == nil {
		return 30 * time.Second
	}
	seconds := s.cfg.Gateway.OpenAIWS.FallbackCooldownSeconds
	if seconds <= 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

func (s *OpenAIGatewayService) isOpenAIWSFallbackCooling(accountID int64) bool {
	if s == nil || accountID <= 0 {
		return false
	}
	cooldown := s.openAIWSFallbackCooldown()
	if cooldown <= 0 {
		return false
	}
	rawUntil, ok := s.openaiWSFallbackUntil.Load(accountID)
	if !ok || rawUntil == nil {
		return false
	}
	until, ok := rawUntil.(time.Time)
	if !ok || until.IsZero() {
		s.openaiWSFallbackUntil.Delete(accountID)
		return false
	}
	if time.Now().Before(until) {
		return true
	}
	s.openaiWSFallbackUntil.Delete(accountID)
	return false
}

func (s *OpenAIGatewayService) markOpenAIWSFallbackCooling(accountID int64, _ string) {
	if s == nil || accountID <= 0 {
		return
	}
	cooldown := s.openAIWSFallbackCooldown()
	if cooldown <= 0 {
		return
	}
	s.openaiWSFallbackUntil.Store(accountID, time.Now().Add(cooldown))
}

func (s *OpenAIGatewayService) clearOpenAIWSFallbackCooling(accountID int64) {
	if s == nil || accountID <= 0 {
		return
	}
	s.openaiWSFallbackUntil.Delete(accountID)
}
