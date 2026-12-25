package gateway

import (
	"context"
	"errors"
	"strings"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

func (s *OpenAIGatewayService) forwardOpenAIResponsesWS(ctx context.Context, c *gin.Context, account *domain.Account, route *openAIResponsesRoute, protocol openAIResponsesProtocol, p *openAIResponsesForwardPayload, token *string) (*domain.OpenAIForwardResult, error, bool) {
	reqStream, originalModel, startTime, wsDecision := route.stream, route.clientModel, route.startTime, route.wsDecision
	upstreamModel, billingModel, fingerprintIDs := p.upstreamModel, p.billingModel, p.fingerprintIDs
	imageBillingModel, imageSizeTier, imageInputSize := p.imageBillingModel, p.imageSizeTier, p.imageInputSize
	isCodexCLI := protocol.codexCLI
	canonicalTransportBody := p.canonicalTransportBody
	// WS 分支需要结构化 payload 与重连恢复，命中后再触发 full-map decode。
	wsReqBody, err := p.decode(c)
	if err != nil {
		return nil, err, false
	}
	clearOpenCodeInboundBody(c)
	_, hasPreviousResponseID := wsReqBody["previous_response_id"]
	openaiws.LogOpenAIWSModeDebug(
		"forward_start account_id=%d account_type=%s model=%s stream=%v has_previous_response_id=%v",
		account.ID,
		account.Type,
		upstreamModel,
		reqStream,
		hasPreviousResponseID,
	)
	maxAttempts := appsettings.OpenAIWSReconnectRetryLimit + 1
	wsAttempts := 0
	var wsResult *domain.OpenAIForwardResult
	var wsErr error
	wsLastFailureReason := ""
	agentTaskRecoveryTried := false
	wsPrevResponseRecoveryTried := false
	wsInvalidEncryptedContentRecoveryTried := false
	wsInvalidEncryptedTargetedRetried := false
	lineageAttemptBody := p.body
	wsAuthRecoveryTried := false
	recoverPrevResponseNotFound := func(attempt int) bool {
		if codexContinuationRecoveryForbidden(c) {
			return false
		}
		if wsPrevResponseRecoveryTried {
			return false
		}
		previousResponseID := openaiws.OpenAIWSPayloadString(wsReqBody, "previous_response_id")
		if previousResponseID == "" {
			openaiws.LogOpenAIWSModeInfo(
				"reconnect_prev_response_recovery_skip account_id=%d attempt=%d reason=missing_previous_response_id previous_response_id_present=false",
				account.ID,
				attempt,
			)
			return false
		}
		if HasFunctionCallOutput(wsReqBody) {
			openaiws.LogOpenAIWSModeInfo(
				"reconnect_prev_response_recovery_skip account_id=%d attempt=%d reason=has_function_call_output previous_response_id_present=true",
				account.ID,
				attempt,
			)
			return false
		}
		delete(wsReqBody, "previous_response_id")
		wsPrevResponseRecoveryTried = true
		openaiws.LogOpenAIWSModeInfo(
			"reconnect_prev_response_recovery account_id=%d attempt=%d action=drop_previous_response_id retry=1 previous_response_id=%s previous_response_id_kind=%s",
			account.ID,
			attempt,
			openaiws.TruncateOpenAIWSLogValue(previousResponseID, openaiws.OpenAIWSIDValueMaxLen),
			openaiws.NormalizeOpenAIWSLogValue(ClassifyOpenAIPreviousResponseIDKind(previousResponseID)),
		)
		return true
	}
	recoverInvalidEncryptedContent := func(attempt int, errMessage string) bool {
		if codexContinuationRecoveryForbidden(c) {
			return false
		}
		if wsInvalidEncryptedContentRecoveryTried {
			return false
		}
		invalidDigests, targeted := collectOpenAIEncryptedContentDigestsForErrorRaw(lineageAttemptBody, errMessage)
		s.markInvalidEncrypted(invalidEncryptedScope(c, account, p.lineageOriginalBody), invalidDigests, targeted)
		removedReasoningItems, usedTargetedStrip := false, false
		if targeted && !wsInvalidEncryptedTargetedRetried {
			removedReasoningItems = stripOpenAIInvalidEncryptedContentItems(wsReqBody, openAIEncryptedDigestSet(invalidDigests)) > 0
			usedTargetedStrip = removedReasoningItems
		}
		if !removedReasoningItems {
			removedReasoningItems = trimOpenAIEncryptedReasoningItems(wsReqBody)
		}
		if !removedReasoningItems {
			openaiws.LogOpenAIWSModeInfo(
				"reconnect_invalid_encrypted_content_recovery_skip account_id=%d attempt=%d reason=missing_encrypted_reasoning_items",
				account.ID,
				attempt,
			)
			return false
		}
		previousResponseID := openaiws.OpenAIWSPayloadString(wsReqBody, "previous_response_id")
		hasFunctionCallOutput := HasFunctionCallOutput(wsReqBody)
		if previousResponseID != "" && !hasFunctionCallOutput {
			delete(wsReqBody, "previous_response_id")
		}
		if usedTargetedStrip {
			wsInvalidEncryptedTargetedRetried = true
			if next, marshalErr := gatewayprotocol.MarshalOpenAIUpstreamJSON(wsReqBody); marshalErr == nil {
				lineageAttemptBody = next
			}
		} else {
			wsInvalidEncryptedContentRecoveryTried = true
		}
		openaiws.LogOpenAIWSModeInfo(
			"reconnect_invalid_encrypted_content_recovery account_id=%d attempt=%d action=drop_encrypted_reasoning_items retry=1 previous_response_id_present=%v previous_response_id=%s previous_response_id_kind=%s has_function_call_output=%v dropped_previous_response_id=%v",
			account.ID,
			attempt,
			previousResponseID != "",
			openaiws.TruncateOpenAIWSLogValue(previousResponseID, openaiws.OpenAIWSIDValueMaxLen),
			openaiws.NormalizeOpenAIWSLogValue(ClassifyOpenAIPreviousResponseIDKind(previousResponseID)),
			hasFunctionCallOutput,
			previousResponseID != "" && !hasFunctionCallOutput,
		)
		return true
	}
	retryBudget := s.openAIWSRetryTotalBudget()
	retryStartedAt := time.Now()
wsRetryLoop:
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		wsAttempts = attempt
		wsResult, wsErr = s.forwardOpenAIWSV2(
			ctx,
			c,
			account,
			wsReqBody,
			*token,
			wsDecision,
			isCodexCLI,
			reqStream,
			originalModel,
			upstreamModel,
			startTime,
			attempt,
			wsLastFailureReason,
			&agentTaskRecoveryTried,
			fingerprintIDs,
			!wsAuthRecoveryTried,
		)
		if wsErr == nil || (wsResult != nil && wsResult.ClientDisconnect) {
			break
		}
		if IsOpenAIDispatchStopped(wsErr) {
			return nil, wsErr, false
		}
		if denied := openAIWSDialWorkspaceIPFailure(account, wsErr); denied != nil {
			return nil, denied, false
		}
		var wsAuthRecovered *openaiws.OpenAIWSAuthRecoveredError
		if errors.As(wsErr, &wsAuthRecovered) {
			wsAuthRecoveryTried = true
			*token, _, err = s.GetAccessToken(ctx, account)
			if err != nil {
				return nil, err, false
			}
			continue
		}
		if !wsAuthRecoveryTried && s.openAITokenProvider != nil && isOpenAIWSDialAuthRecoveryCandidate(wsErr, account) {
			wsAuthRecoveryTried = true
			if refreshedToken, refreshErr := s.tryRefreshOpenAIRequestToken(ctx, c, account, "ws_handshake"); refreshErr != nil {
				return nil, refreshErr, false
			} else if refreshedToken != "" {
				*token = refreshedToken
				continue
			}
		}
		var wsFailoverErr *domain.UpstreamFailoverError
		if errors.As(wsErr, &wsFailoverErr) && (wsFailoverErr.SafeToFailoverAfterWrite || !wsFailoverErr.ShouldRetryNextAccount() || isOpenAIOAuthPrincipalChangedError(wsErr)) {
			return nil, wsFailoverErr, false
		}
		if c != nil && c.Writer != nil && c.Writer.Written() {
			break
		}
		var continuationTerminal *CodexContinuationTerminalError
		if errors.As(wsErr, &continuationTerminal) {
			return nil, continuationTerminal, false
		}
		var taskRecoveredErr *agentIdentityTaskRecoveredError
		if errors.As(wsErr, &taskRecoveredErr) {
			continue
		}

		reason, retryable := classifyOpenAIWSReconnectReason(wsErr)
		if reason == "invalid_encrypted_content" {
			s.markCodexContinuationExternalOnInvalidEncryptedContent(ctx, c)
		}
		if codexContinuationRecoveryForbidden(c) {
			return nil, newCodexContinuationTerminalError(
				"Codex incremental continuation lost its required upstream connection",
				wsErr,
			), false
		}
		if reason != "" {
			wsLastFailureReason = reason
		}
		if reason == openaiws.OpenAIWSPrewarmContinuationClosedReason {
			// The upstream accepted the prewarm and closed its continuation.
			// Resend the full request without prewarm on the next attempt.
			ctx = openaiws.WithOpenAIWSCodexPrewarmContinuationAbandoned(ctx)
		}
		// previous_response_not_found 说明续链锚点不可用：
		// 对非 function_call_output 场景，允许一次“去掉 previous_response_id 后重放”。
		if reason == "previous_response_not_found" && recoverPrevResponseNotFound(attempt) {
			continue
		}
		if reason == "invalid_encrypted_content" && recoverInvalidEncryptedContent(attempt, wsErr.Error()) {
			continue
		}
		if retryable && attempt < maxAttempts {
			backoff := s.openAIWSRetryBackoff(attempt)
			if retryBudget > 0 && time.Since(retryStartedAt)+backoff > retryBudget {
				s.recordOpenAIWSRetryExhausted()
				openaiws.LogOpenAIWSModeInfo(
					"reconnect_budget_exhausted account_id=%d attempts=%d max_retries=%d reason=%s elapsed_ms=%d budget_ms=%d",
					account.ID,
					attempt,
					appsettings.OpenAIWSReconnectRetryLimit,
					openaiws.NormalizeOpenAIWSLogValue(reason),
					time.Since(retryStartedAt).Milliseconds(),
					retryBudget.Milliseconds(),
				)
				break
			}
			s.recordOpenAIWSRetryAttempt(backoff)
			openaiws.LogOpenAIWSModeInfo(
				"reconnect_retry account_id=%d retry=%d max_retries=%d reason=%s backoff_ms=%d",
				account.ID,
				attempt,
				appsettings.OpenAIWSReconnectRetryLimit,
				openaiws.NormalizeOpenAIWSLogValue(reason),
				backoff.Milliseconds(),
			)
			if backoff > 0 {
				timer := time.NewTimer(backoff)
				select {
				case <-ctx.Done():
					if !timer.Stop() {
						<-timer.C
					}
					wsErr = openaiws.WrapOpenAIWSFallback("retry_backoff_canceled", ctx.Err())
					break wsRetryLoop
				case <-timer.C:
				}
			}
			continue
		}
		if retryable {
			s.recordOpenAIWSRetryExhausted()
			openaiws.LogOpenAIWSModeInfo(
				"reconnect_exhausted account_id=%d attempts=%d max_retries=%d reason=%s",
				account.ID,
				attempt,
				appsettings.OpenAIWSReconnectRetryLimit,
				openaiws.NormalizeOpenAIWSLogValue(reason),
			)
		} else if reason != "" {
			s.recordOpenAIWSNonRetryableFastFallback()
			openaiws.LogOpenAIWSModeInfo(
				"reconnect_stop account_id=%d attempt=%d reason=%s",
				account.ID,
				attempt,
				openaiws.NormalizeOpenAIWSLogValue(reason),
			)
		}
		break
	}
	if wsErr == nil || (wsResult != nil && wsResult.ClientDisconnect) {
		if wsErr != nil {
			// The client left before the terminal event: settle drained usage
			// without HTTP replay or account failover.
			wsResult.UpstreamModel = upstreamModel
			if wsResult.BillingModel == "" {
				wsResult.BillingModel = billingModel
			}
			if wsResult.ImageCount > 0 {
				wsResult.ImageSize = imageSizeTier
				wsResult.ImageInputSize = imageInputSize
				wsResult.BillingModel = imageBillingModel
			}
			return wsResult, wsErr, false
		}
		s.clearOpenAIWSFallbackCooling(account.ID)
		firstTokenMs := int64(0)
		hasFirstTokenMs := wsResult != nil && wsResult.FirstTokenMs != nil
		if hasFirstTokenMs {
			firstTokenMs = int64(*wsResult.FirstTokenMs)
		}
		requestID := ""
		if wsResult != nil {
			requestID = strings.TrimSpace(wsResult.RequestID)
		}
		openaiws.LogOpenAIWSModeDebug(
			"forward_succeeded account_id=%d request_id=%s stream=%v has_first_token_ms=%v first_token_ms=%d ws_attempts=%d",
			account.ID,
			requestID,
			reqStream,
			hasFirstTokenMs,
			firstTokenMs,
			wsAttempts,
		)
		wsResult.UpstreamModel = upstreamModel
		if wsResult.BillingModel == "" {
			wsResult.BillingModel = billingModel
		}
		if wsResult.ImageCount > 0 {
			wsResult.ImageSize = imageSizeTier
			wsResult.ImageInputSize = imageInputSize
			wsResult.BillingModel = imageBillingModel
		}
		return wsResult, nil, false
	}
	// Keepalive comments may already have committed HTTP 200, but they are not
	// semantic output and must not prevent a replay-safe WS-to-HTTP fallback.
	canReplayThroughHTTP := !openAIStreamClientOutputStarted(c, false)

	if canReplayThroughHTTP && !codexContinuationRecoveryForbidden(c) && s.prepareOpenAIWSHTTPFallback(ctx, c, account, wsErr, p.body, canonicalTransportBody) {
		// Discard prewarm mutations; HTTP must replay the immutable full body.
		p.decoded = nil
		p.view = NewOpenAIRequestView(p.body)
		return nil, nil, true
	} else {
		if canReplayThroughHTTP {
			if _, retryable := classifyOpenAIWSReconnectReason(wsErr); retryable {
				return nil, s.newOpenAIWSReconnectFailoverError(c, account, wsErr), false
			}
		}
		if authFailover := s.newOpenAIWSDialAuthFailover(ctx, account, upstreamModel, wsErr); authFailover != nil {
			return nil, authFailover, false
		}
		s.writeOpenAIWSFallbackErrorResponse(c, account, wsErr)
		return nil, wsErr, false
	}
}
