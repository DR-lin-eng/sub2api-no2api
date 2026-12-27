package gateway

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"

	"github.com/gin-gonic/gin"
)

// openAIResponsesHTTPForward holds retry budgets and the mutable request for a single account.
type openAIResponsesHTTPForward struct {
	service              *OpenAIGatewayService
	ctx                  context.Context
	c                    *gin.Context
	account              *domain.Account
	payload              *openAIResponsesForwardPayload
	token                string
	clientModel          string
	startTime            time.Time
	stream               bool
	codexCLI             bool
	distillation         bool
	reasoningEffort      *string
	reasoningEffortValue string
	firstOutputTimeout   time.Duration

	filteredHost                string
	filteredRetry               bool
	encryptedContentRetryTried  bool
	encryptedTargetedRetryTried bool
	agentTaskRecoveryTried      bool
	compactModelFallbackTried   bool
	authRecoveryTried           bool
	tlsRecovery                 *openAITLSHandshakeRecovery
	rejectedFields              *openAIResponsesRejectedFieldRetryState
}

func (s *OpenAIGatewayService) forwardOpenAIResponsesHTTP(ctx context.Context, c *gin.Context, account *domain.Account, route *openAIResponsesRoute, protocol openAIResponsesProtocol, p *openAIResponsesForwardPayload, token string) (*domain.OpenAIForwardResult, error) {
	reasoningEffort := extractOpenAIReasoningEffortFromRequestBody(c, p.body, p.upstreamModel, p.billingModel, route.clientModel)
	reasoningEffort = gatewayprotocol.ApplyThinkingEnabledFallbackForRequest(c, reasoningEffort, p.body, p.requestModel)
	reasoningEffortValue := ""
	if reasoningEffort != nil {
		reasoningEffortValue = *reasoningEffort
	}
	firstOutputTimeout := time.Duration(0)
	if route.stream && account.Platform == domain.PlatformOpenAI {
		firstOutputTimeout = s.openAIFirstOutputTimeoutWithContext(ctx, reasoningEffortValue)
	}

	forward := openAIResponsesHTTPForward{
		service: s, ctx: ctx, c: c, account: account, payload: p, token: token,
		clientModel: route.clientModel, startTime: route.startTime, stream: route.stream, codexCLI: protocol.codexCLI,
		distillation: route.distillation, reasoningEffort: reasoningEffort, reasoningEffortValue: reasoningEffortValue,
		firstOutputTimeout: firstOutputTimeout, rejectedFields: newOpenAIResponsesRejectedFieldRetryState(p.body),
		tlsRecovery: &openAITLSHandshakeRecovery{},
	}
	if retry, enabled := filteredAttempt(ctx); enabled {
		forward.filteredHost = s.OpenAIRequestFilteredHost(account)
		forward.filteredRetry = retry
	}
	return forward.run()
}

func (f *openAIResponsesHTTPForward) run() (*domain.OpenAIForwardResult, error) {
	for {
		resp, retry, err := f.send()
		if err != nil {
			return nil, err
		}
		if retry {
			continue
		}
		setOpenAIHTTPToolResultRetry(f.c, f.account, f.payload.body)
		if f.filteredHost != "" && resp.StatusCode >= 300 && resp.StatusCode < 400 {
			_ = resp.Body.Close()
			if f.filteredRetry {
				return nil, requestFilteredFailure()
			}
			return nil, &domain.UpstreamFailoverError{StatusCode: 502, Scope: domain.GatewayFailureScopeRequest, NextAccountAction: domain.NextAccountStop}
		}
		if resp.StatusCode >= http.StatusBadRequest {
			result, retry, err := f.handleRejectedResponse(resp)
			if retry {
				continue
			}
			return result, err
		}
		serviceTier := extractOpenAIServiceTierFromRequestBody(f.c, f.payload.body)
		// Once accepted, keep the raw request for replay checks and release the decoded map.
		f.payload.decoded = nil

		response, err := f.collectResponse(resp)
		_ = resp.Body.Close()
		if err != nil {
			if f.filteredRetry {
				return nil, err
			}
			if signal, ok := asOpenAICompactFallbackSignal(err); ok && !openAIResponseHasReportedUsage(response.usage) &&
				f.retryCompactModelFallback(http.StatusBadRequest, signal.message, signal.payload) {
				continue
			}
			if retry, retryErr := f.service.retryOpenAIHTTP200Failure(f.ctx, f.c, f.account, f.payload.body, f.payload.canonicalTransportBody, response.usage, err); retryErr != nil {
				return nil, retryErr
			} else if retry {
				continue
			}
			return nil, err
		}
		return f.completeResponse(resp, response, serviceTier), nil
	}
}

func (f *openAIResponsesHTTPForward) send() (resp *http.Response, retry bool, err error) {
	upstreamCtx, releaseUpstreamCtx := detachOpenAIUpstreamContext(f.ctx, f.account)
	var headerGuard *openAIFirstOutputHeaderGuard
	if f.firstOutputTimeout > 0 {
		upstreamCtx, headerGuard = newOpenAIFirstOutputHeaderGuard(
			upstreamCtx, releaseUpstreamCtx, f.startTime.Add(f.firstOutputTimeout),
		)
	}
	syncOpenAIResponsesInstructionsEcho(f.c, f.payload.body)
	upstreamReq, err := f.service.buildUpstreamRequestWithFingerprint(upstreamCtx, f.c, f.account, f.payload.body, f.token, f.stream, f.payload.promptCacheKey, f.codexCLI, f.payload.fingerprintIDs)
	if headerGuard == nil {
		releaseUpstreamCtx()
	}
	if err != nil {
		if headerGuard != nil {
			headerGuard.close()
		}
		return nil, false, err
	}

	if f.filteredHost != "" || f.filteredRetry {
		if f.filteredHost == "" || upstreamReq.URL.Scheme != "https" || !strings.EqualFold(strings.TrimSuffix(upstreamReq.URL.Hostname(), "."), f.filteredHost) ||
			(f.filteredRetry && !OpenAIRequestFilteredReplaySafe(f.c, f.payload.body)) {
			if headerGuard != nil {
				headerGuard.close()
			}
			if upstreamReq.Body != nil {
				_ = upstreamReq.Body.Close()
			}
			e := requestFilteredFailure()
			e.NextAccountAction = domain.NextAccountStop
			return nil, false, e
		}
		upstreamReq = upstreamReq.WithContext(accounttransport.WithHTTPUpstreamRedirectsDisabled(upstreamReq.Context()))
		if f.filteredRetry {
			logger.WriteSinkEvent("info", requestFilteredAuditComponent, "alternate_attempt", nil)
		}
	}
	// Get proxy URL
	proxyURL := ""
	if f.account.ProxyID != nil && f.account.Proxy != nil {
		proxyURL = f.account.Proxy.URL()
	}

	// Send request
	upstreamReq = f.tlsRecovery.trace(upstreamReq)
	upstreamStart := time.Now()
	clearOpenCodeInboundBody(f.c)
	resp, err = f.service.doOpenAIResponsesWithCompressionRecovery(f.ctx, f.c, upstreamReq, proxyURL, f.account, f.stream, f.payload.canonicalTransportBody, nil)
	if IsOpenAIDispatchStopped(err) || isOpenAIOAuthPrincipalChangedError(err) {
		if headerGuard != nil {
			headerGuard.close()
		}
		return nil, false, err
	}
	ops.SetOpsLatencyMs(f.c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
	if headerGuard != nil && headerGuard.stopHeaderWait() {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		headerGuard.close()
		return nil, false, f.service.newOpenAIFirstOutputTimeoutError(
			f.ctx, f.c, f.account, f.startTime, f.clientModel, f.reasoningEffortValue,
			f.firstOutputTimeout, "response_headers", nil,
		)
	}
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if headerGuard != nil {
			headerGuard.close()
		}
		if f.filteredRetry {
			return nil, false, f.service.handleOpenAIUpstreamTransportError(f.ctx, f.c, f.account, err, false)
		}
		if retry, retryErr := f.tlsRecovery.retry(f.ctx, f.c, f.account, err); retryErr != nil {
			return nil, false, retryErr
		} else if retry {
			return nil, true, nil
		}
		// Transport-level failure (proxy/DNS/TCP/TLS — no HTTP response). Convert to
		// a failover so the handler switches to a healthy account, and temporarily
		// unschedule the account on durable faults (e.g. rejected proxy credentials).
		return nil, false, f.service.handleOpenAIUpstreamTransportError(f.ctx, f.c, f.account, err, false)
	}
	if headerGuard != nil {
		resp.Body = &openAIRequestContextReadCloser{ReadCloser: resp.Body, cleanup: headerGuard.close}
	}

	return resp, false, nil
}

func (f *openAIResponsesHTTPForward) handleRejectedResponse(resp *http.Response) (result *domain.OpenAIForwardResult, retry bool, err error) {
	respBody, upstreamMsg, complete := f.service.readOpenAIUpstreamErrorWithCompleteness(resp)

	if f.filteredHost != "" && resp.StatusCode == 400 && f.service.requestFilteredSignal(f.c, respBody) {
		failure := requestFilteredFailure()
		if !complete || !OpenAIRequestFilteredReplaySafe(f.c, f.payload.body) {
			failure.NextAccountAction = domain.NextAccountStop
		}
		logger.WriteSinkEvent("info", requestFilteredAuditComponent, "rejected", nil)
		return nil, false, failure
	}
	if denied := openAIWorkspaceIPFailure(f.account, resp.StatusCode, resp.Header, respBody); denied != nil {
		return nil, false, denied
	}
	if resp.StatusCode >= 500 && openAIHTTPToolResultRetry(f.c, f.account, respBody) {
		return nil, false, f.service.toolResultFailover(f.ctx, f.c, f.account, resp.Header, respBody, f.payload.upstreamModel)
	}
	upstreamCode := gatewayprotocol.ExtractUpstreamErrorCode(respBody)
	if f.filteredRetry {
		result, err = f.service.HandleErrorResponse(f.ctx, resp, f.c, f.account, f.payload.body, f.payload.billingModel)
		return result, false, err
	}
	if !f.authRecoveryTried && f.service.openAITokenProvider != nil &&
		shouldRefreshOpenAIOAuth401(f.account, resp.StatusCode, respBody) {
		f.authRecoveryTried = true
		if refreshedToken, refreshErr := f.service.tryRefreshOpenAIRequestToken(f.ctx, f.c, f.account, "http"); refreshErr != nil {
			return nil, false, refreshErr
		} else if refreshedToken != "" {
			_ = resp.Body.Close()
			f.token = refreshedToken
			f.payload.decoded = nil
			return nil, true, nil
		}
	}
	if complete && f.retryCompactModelFallback(resp.StatusCode, upstreamMsg, respBody) {
		return nil, true, nil
	}
	if f.distillation {
		result, err = f.service.HandleErrorResponse(f.ctx, resp, f.c, f.account, f.payload.body, f.payload.billingModel)
		return result, false, err
	}
	if !f.agentTaskRecoveryTried && f.service.isAgentIdentityAccount(f.ctx, f.account) && openaiupstream.IsAgentIdentityTaskInvalidHTTPResponse(resp.StatusCode, respBody) {
		f.agentTaskRecoveryTried = true
		expectedTaskID := f.account.GetCredential("task_id")
		if err := f.service.recoverAgentIdentityTask(f.ctx, f.account, expectedTaskID); err != nil {
			return nil, false, fmt.Errorf("agent identity task recovery failed: %w", err)
		}
		return nil, true, nil
	}
	respBody = f.service.redactAgentIdentitySensitiveBody(f.ctx, f.account, respBody)
	resp.Body = io.NopCloser(bytes.NewReader(respBody))
	invalidEncryptedContentError := upstreamCode == "invalid_encrypted_content" ||
		(upstreamCode == "thinking_signature_invalid" &&
			strings.Contains(upstreamMsg, "The encrypted content") &&
			strings.Contains(upstreamMsg, "could not be verified") &&
			strings.Contains(upstreamMsg, "could not be decrypted or parsed"))
	if resp.StatusCode == http.StatusBadRequest && invalidEncryptedContentError {
		f.service.markCodexContinuationExternalOnInvalidEncryptedContent(f.ctx, f.c)
	}
	if !codexContinuationRecoveryForbidden(f.c) && !f.encryptedContentRetryTried && resp.StatusCode == http.StatusBadRequest && invalidEncryptedContentError {
		invalidDigests, targeted := collectOpenAIEncryptedContentDigestsForErrorRaw(f.payload.body, upstreamMsg)
		f.service.markInvalidEncrypted(invalidEncryptedScope(f.c, f.account, f.payload.lineageOriginalBody), invalidDigests, targeted)
		decoded, decodeErr := f.payload.decode(f.c)
		if decodeErr != nil {
			return nil, false, decodeErr
		}
		removed, usedTargetedStrip := false, false
		if targeted && !f.encryptedTargetedRetryTried {
			removed = stripOpenAIInvalidEncryptedContentItems(decoded, openAIEncryptedDigestSet(invalidDigests)) > 0
			usedTargetedStrip = removed
		}
		if !removed {
			removed = trimOpenAIEncryptedReasoningItems(decoded)
		}
		if removed {
			f.payload.body, err = gatewayprotocol.MarshalOpenAIUpstreamJSON(decoded)
			if err != nil {
				return nil, false, fmt.Errorf("serialize invalid_encrypted_content retry body: %w", err)
			}
			if usedTargetedStrip {
				f.encryptedTargetedRetryTried = true
			} else {
				f.encryptedContentRetryTried = true
			}
			f.rejectedFields.remember(f.payload.body)
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Retrying non-WSv2 request once after invalid_encrypted_content (account: %s)", f.account.Name)
			return nil, true, nil
		}
		logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Skip non-WSv2 invalid_encrypted_content retry because encrypted reasoning items are missing (account: %s)", f.account.Name)
	}
	if next, retry, retryErr := retryAccountBoundHistory(f.ctx, f.c, resp.StatusCode, complete, f.payload.body, respBody); retryErr != nil {
		return nil, false, retryErr
	} else if retry {
		f.payload.body, f.payload.view, f.payload.decoded = next, NewOpenAIRequestView(next), nil
		f.rejectedFields.remember(next)
		return nil, true, nil
	}
	if retryBody, reason, changed, retryErr := normalizeOpenAIResponsesRejectedFieldRetryBody(resp.StatusCode, f.payload.body, respBody); retryErr != nil {
		return nil, false, fmt.Errorf("normalize rejected Responses field retry body: %w", retryErr)
	} else if changed && complete && f.ctx.Err() == nil && f.rejectedFields.allowForRequest(f.c, retryBody) {
		f.payload.body = retryBody
		f.payload.view = NewOpenAIRequestView(f.payload.body)
		f.payload.decoded = nil
		logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Retrying non-WSv2 request after %s (account: %s)", reason, f.account.Name)
		return nil, true, nil
	}
	if !markUpstreamSafety(f.c, f.account, resp.StatusCode, respBody, resp.Header.Get("x-request-id"), f.payload.billingModel, f.payload.upstreamModel) && gatewayprotocol.GetOpsOpenAISafety(f.c) == nil && f.service.shouldFailoverOpenAIUpstreamResponse(resp.StatusCode, upstreamMsg, respBody) {
		upstreamDetail := ""
		if f.service.cfg != nil && f.service.cfg.Gateway.LogUpstreamErrorBody {
			maxBytes := f.service.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
			if maxBytes <= 0 {
				maxBytes = 2048
			}
			upstreamDetail = ops.TruncateString(string(respBody), maxBytes)
		}
		ops.AppendOpsUpstreamError(f.c, domain.OpsUpstreamErrorEvent{
			Platform:           f.account.Platform,
			AccountID:          f.account.ID,
			AccountName:        f.account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  resp.Header.Get("x-request-id"),
			Kind:               "failover",
			Message:            upstreamMsg,
			Detail:             upstreamDetail,
		})

		shouldDisable := f.service.handleFailoverSideEffects(f.ctx, resp, f.account, respBody, f.payload.upstreamModel)
		failure := gatewayprotocol.NewOpenAIUpstreamFailoverError(
			resp.StatusCode,
			resp.Header,
			respBody,
			upstreamMsg,
			!shouldDisable && f.account.IsPoolMode() && (f.account.IsPoolModeRetryableStatus(resp.StatusCode) || gatewayprotocol.IsOpenAITransientProcessingError(resp.StatusCode, upstreamMsg, respBody)),
		)
		if shouldDisable {
			failure.RetryableOnSameAccount = false
		}
		return nil, false, failure
	}
	result, err = f.service.HandleErrorResponse(f.ctx, resp, f.c, f.account, f.payload.body, f.payload.billingModel)
	return result, false, err
}

func (f *openAIResponsesHTTPForward) collectResponse(resp *http.Response) (openaiStreamingResult, error) {
	if f.stream {
		// Capture the immutable request bytes and client context, without retaining retry state.
		c := f.c
		replayModel, replayBody, canonicalBody := f.payload.requestModel, f.payload.body, f.payload.canonicalTransportBody
		setOpenAIStreamReplaySafeLazy(c, func() bool {
			return openAIPassthroughRequestReplaySafe(c, replayModel, replayBody, canonicalBody, false)
		})
		result, err := f.service.handleStreamingResponseWithReasoning(f.ctx, resp, c, f.account, f.startTime, f.clientModel, f.payload.upstreamModel, f.reasoningEffortValue)
		if result == nil {
			return openaiStreamingResult{}, err
		}
		return *result, err
	}
	result, err := f.service.handleNonStreamingResponse(f.ctx, resp, f.c, f.account, f.clientModel, f.payload.upstreamModel)
	if result == nil {
		return openaiStreamingResult{}, err
	}
	return openaiStreamingResult{
		usage:            result.usage,
		responseID:       result.responseID,
		imageCount:       result.imageCount,
		searchCount:      result.searchCount,
		imageOutputSizes: result.imageOutputSizes,
	}, err
}

func (f *openAIResponsesHTTPForward) retryCompactModelFallback(status int, message string, payload []byte) bool {
	retryBody, fallbackModel, retry := f.service.prepareOpenAICompactFallbackRetry(
		f.ctx, f.c, f.account, f.clientModel, f.payload.body, status, message, payload, f.compactModelFallbackTried,
	)
	if !retry {
		return false
	}
	f.payload.body = retryBody
	f.payload.view = NewOpenAIRequestView(retryBody)
	f.payload.decoded = nil
	f.payload.upstreamModel = fallbackModel
	f.payload.requestModel = fallbackModel
	f.reasoningEffort = extractOpenAIReasoningEffortFromBody(retryBody, fallbackModel, f.payload.billingModel, f.clientModel)
	f.reasoningEffortValue = ""
	if f.reasoningEffort != nil {
		f.reasoningEffortValue = *f.reasoningEffort
	}
	f.compactModelFallbackTried = true
	return true
}

func (f *openAIResponsesHTTPForward) completeResponse(resp *http.Response, response openaiStreamingResult, serviceTier *string) *domain.OpenAIForwardResult {
	responseID := strings.TrimSpace(response.responseID)
	usage := response.usage
	f.service.completeOpenAIHTTPResponse(f.ctx, f.c, f.account, resp.Header, responseID)

	if usage == nil {
		usage = &domain.OpenAIUsage{}
	}

	forwardResult := &domain.OpenAIForwardResult{
		ResponseHeaders:               resp.Header,
		RequestID:                     resp.Header.Get("x-request-id"),
		ResponseID:                    responseID,
		Usage:                         *usage,
		Model:                         f.clientModel,
		BillingModel:                  f.payload.billingModel,
		UpstreamModel:                 f.payload.upstreamModel,
		UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(f.c),
		UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(f.c),
		ServiceTier:                   serviceTier,
		ReasoningEffort:               f.reasoningEffort,
		Stream:                        f.stream,
		OpenAIWSMode:                  false,
		Duration:                      time.Since(f.startTime),
		FirstTokenMs:                  response.firstTokenMs,
		OpenAITiming:                  observedOpenAITiming(f.c),
	}
	if response.searchCount > 0 && f.account != nil && f.account.IsGrok() {
		forwardResult.SearchCount = response.searchCount
	}
	if response.imageCount > 0 {
		forwardResult.ImageCount = response.imageCount
		forwardResult.ImageSize = f.payload.imageSizeTier
		forwardResult.ImageInputSize = f.payload.imageInputSize
		forwardResult.ImageOutputSizes = response.imageOutputSizes
		forwardResult.BillingModel = f.payload.imageBillingModel
	}

	return forwardResult
}
