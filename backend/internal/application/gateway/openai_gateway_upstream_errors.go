package gateway

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

func logOpenAIInstructionsRequiredDebug(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	upstreamStatusCode int,
	upstreamMsg string,
	requestBody []byte,
	upstreamBody []byte,
) {
	msg := strings.TrimSpace(upstreamMsg)
	if !isOpenAIInstructionsRequiredError(upstreamStatusCode, msg, upstreamBody) {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}

	accountID := int64(0)
	accountName := ""
	if account != nil {
		accountID = account.ID
		accountName = strings.TrimSpace(account.Name)
	}

	userAgent := ""
	originator := ""
	if c != nil {
		userAgent = strings.TrimSpace(c.GetHeader("User-Agent"))
		originator = strings.TrimSpace(c.GetHeader("originator"))
	}

	fields := []zap.Field{
		zap.String("component", "service.openai_gateway"),
		zap.Int64("account_id", accountID),
		zap.String("account_name", accountName),
		zap.Int("upstream_status_code", upstreamStatusCode),
		zap.String("upstream_error_message", msg),
		zap.String("request_user_agent", userAgent),
		zap.Bool("codex_official_client_match", openai.IsCodexOfficialClientByHeaders(userAgent, originator)),
	}
	fields = appendCodexCLIOnlyRejectedRequestFields(fields, c, requestBody)

	logger.FromContext(ctx).With(fields...).Warn("OpenAI 上游返回 Instructions are required，已记录请求详情用于排查")
}

func isOpenAIInstructionsRequiredError(upstreamStatusCode int, upstreamMsg string, upstreamBody []byte) bool {
	if upstreamStatusCode != http.StatusBadRequest {
		return false
	}

	hasInstructionRequired := func(text string) bool {
		lower := strings.ToLower(strings.TrimSpace(text))
		if lower == "" {
			return false
		}
		if strings.Contains(lower, "instructions are required") {
			return true
		}
		if strings.Contains(lower, "required parameter: 'instructions'") {
			return true
		}
		if strings.Contains(lower, "required parameter: instructions") {
			return true
		}
		if strings.Contains(lower, "missing required parameter") && strings.Contains(lower, "instructions") {
			return true
		}
		return strings.Contains(lower, "instruction") && strings.Contains(lower, "required")
	}

	if hasInstructionRequired(upstreamMsg) {
		return true
	}
	if len(upstreamBody) == 0 {
		return false
	}

	errMsg := gjson.GetBytes(upstreamBody, "error.message").String()
	errMsgLower := strings.ToLower(strings.TrimSpace(errMsg))
	errCode := strings.ToLower(strings.TrimSpace(gjson.GetBytes(upstreamBody, "error.code").String()))
	errParam := strings.ToLower(strings.TrimSpace(gjson.GetBytes(upstreamBody, "error.param").String()))
	errType := strings.ToLower(strings.TrimSpace(gjson.GetBytes(upstreamBody, "error.type").String()))

	if errParam == "instructions" {
		return true
	}
	if hasInstructionRequired(errMsg) {
		return true
	}
	if strings.Contains(errCode, "missing_required_parameter") && strings.Contains(errMsgLower, "instructions") {
		return true
	}
	if strings.Contains(errType, "invalid_request") && strings.Contains(errMsgLower, "instructions") && strings.Contains(errMsgLower, "required") {
		return true
	}

	return false
}

func (s *OpenAIGatewayService) shouldFailoverUpstreamError(statusCode int) bool {
	switch statusCode {
	case 401, 402, 403, 405, http.StatusRequestTimeout, 429, 529:
		return true
	default:
		return statusCode >= 500
	}
}

func (s *OpenAIGatewayService) shouldFailoverOpenAIUpstreamResponse(statusCode int, upstreamMsg string, upstreamBody []byte) bool {
	if gatewayprotocol.IsOpenAIInvalidPromptPolicyError(upstreamMsg, upstreamBody) {
		// Route through the failover envelope so the handler can stop immediately
		// with a request-scoped 400 instead of retrying this prompt on other accounts.
		return true
	}
	if hit, _, _, _, _ := gatewayprotocol.DetectOpenAIUpstreamSafetyRefusal(statusCode, upstreamBody); hit {
		return false
	}
	if gatewayprotocol.IsClaudeSafeguardForAccount(nil, statusCode, upstreamBody) {
		return false
	}
	if _, policy := openAIUpstreamPolicyErrorDetails(upstreamBody); policy {
		return false
	}
	// A bare generic upstream envelope is not a deterministic client error. It
	// is also the sentinel used for transport failures, so keep it behind the
	// account failover loop instead of exposing it as a 400/502 response.
	if isOpenAIGenericUpstreamFailure(upstreamMsg, upstreamBody) {
		return true
	}
	if gatewayprotocol.IsOpenAIContextWindowError(upstreamMsg, upstreamBody) {
		return false
	}
	if gatewayprotocol.IsOpenAIRequestBodyTooLargeError(statusCode, upstreamMsg, upstreamBody) {
		return true
	}
	if s.shouldFailoverUpstreamError(statusCode) {
		return true
	}
	return gatewayprotocol.IsOpenAITransientProcessingError(statusCode, upstreamMsg, upstreamBody)
}

func openAIUpstreamErrorBodyReadLimitForConfig(cfg *config.Config) int64 {
	limit := appsettings.OpenAIUpstreamErrorBodyReadLimit
	if cfg != nil && cfg.Gateway.LogUpstreamErrorBody && cfg.Gateway.LogUpstreamErrorBodyMaxBytes > int(limit) {
		limit = int64(cfg.Gateway.LogUpstreamErrorBodyMaxBytes)
	}
	return limit
}

func (s *OpenAIGatewayService) readUpstreamErrorBody(resp *http.Response) []byte {
	if resp == nil || resp.Body == nil {
		return nil
	}
	cfg := (*config.Config)(nil)
	if s != nil {
		cfg = s.cfg
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, openAIUpstreamErrorBodyReadLimitForConfig(cfg)))
	return body
}

func (s *OpenAIGatewayService) handleFailoverSideEffects(ctx context.Context, resp *http.Response, account *domain.Account, responseBody []byte, canonicalModel ...string) bool {
	if len(canonicalModel) > 0 {
		return s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, responseBody, canonicalModel[0])
	}
	return s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, responseBody)
}

func (s *OpenAIGatewayService) HandleErrorResponse(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *domain.Account,
	requestBody []byte,
	requestedModel ...string,
) (*domain.OpenAIForwardResult, error) {
	body := s.readUpstreamErrorBody(resp)
	body = s.redactAgentIdentitySensitiveBody(ctx, account, body)
	MarkOpenAIVerificationRecommendation(c, body, resp.StatusCode)
	upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(body)))
	// Context overflow belongs to this request. Account policies and generic
	// error rewrites must not hide the reason clients need to compact their input.
	if resp.StatusCode == http.StatusBadRequest && gatewayprotocol.IsOpenAIContextWindowError(upstreamMsg, body) {
		ops.InternalSetOpsUpstreamError(c, resp.StatusCode, upstreamMsg, "")
		ops.MarkResponseCommitted(c)
		writeOpenAIUpstreamClientError(c, resp.StatusCode, body, upstreamMsg)
		return nil, fmt.Errorf("upstream context window error: %d %s", resp.StatusCode, upstreamMsg)
	}
	models := requestedModel
	if model, _, _ := extractOpenAIRequestMetaFromBody(requestBody); model != "" {
		models = append(append([]string(nil), models...), model)
	}
	if markUpstreamSafety(c, account, resp.StatusCode, body, resp.Header.Get("x-request-id"), models...) {
		status := GetOpsCyberPolicy(c).UpstreamStatus
		ops.MarkResponseCommitted(c)
		ops.InternalSetOpsUpstreamError(c, status, upstreamMsg, "")
		writeOpenAIUpstreamClientError(c, status, body, upstreamMsg)
		return nil, fmt.Errorf("upstream safeguard rejection: %d", status)
	}
	if err := writeMarkedSafetyRule(c, account, resp.StatusCode, body, nil); err != nil {
		return nil, err
	}
	if gatewayprotocol.IsOpenAIInvalidPromptPolicyError(upstreamMsg, body) {
		return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(
			resp.StatusCode,
			resp.Header,
			body,
			upstreamMsg,
			false,
		)
	}
	if isOpenAIGenericUpstreamFailure(upstreamMsg, body) {
		// Generic upstream envelopes are retryable infrastructure signals, even
		// when a provider labels them HTTP 400. Keep them out of the deterministic
		// client-error writer below.
		reqModel := ""
		if len(requestedModel) > 0 {
			reqModel = requestedModel[0]
		}
		if failoverErr := s.failoverOpenAIUpstreamHTTPError(ctx, c, account, resp, body, upstreamMsg, reqModel); failoverErr != nil {
			return nil, failoverErr
		}
	}
	if s.autoDisableOnUpstreamInsufficientBalance(ctx, account, resp.StatusCode, body) {
		return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(
			resp.StatusCode,
			resp.Header,
			body,
			upstreamMsg,
			false,
		)
	}

	if policyErr, handled := writeOpenAIUpstreamPolicyError(c, resp.StatusCode, body); handled {
		return nil, policyErr
	}
	if account != nil && account.Platform == domain.PlatformGrok && grokupstream.IsGrokContentPolicyRejection(resp.StatusCode, body) {
		clientMsg := grokupstream.GrokContentPolicyClientMessage(body)
		gatewayprotocol.MarkOpsOpenAISafety(c, gatewayprotocol.OpenAISafetyMark{UpstreamStatus: resp.StatusCode, Code: "content_policy_violation", Category: "openai_safety:content_policy", Message: clientMsg, UpstreamRequestID: resp.Header.Get("x-request-id")})
		ops.InternalSetOpsUpstreamError(c, resp.StatusCode, clientMsg, ops.TruncateString(string(body), 2048))
		if writeOpenAIResponsesErrorAfterKeepalive(c, 403, "content_policy_violation", clientMsg) {
			return nil, fmt.Errorf("grok content policy rejection")
		}
		gatewayprotocol.WriteOpenAIPassthroughResponseHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
		ops.MarkResponseCommitted(c)
		c.JSON(http.StatusForbidden, gin.H{
			"error": gin.H{
				"type":    "invalid_request_error",
				"message": clientMsg,
			},
		})
		return nil, fmt.Errorf("grok content policy rejection: %s", clientMsg)
	}

	upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(body)))
	upstreamDetail := ""
	if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		upstreamDetail = ops.TruncateString(string(body), maxBytes)
	}
	ops.InternalSetOpsUpstreamError(c, resp.StatusCode, upstreamMsg, upstreamDetail)
	logOpenAIInstructionsRequiredDebug(ctx, c, account, resp.StatusCode, upstreamMsg, requestBody, body)

	if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		logger.LegacyPrintf("service.openai_gateway",
			"OpenAI upstream error %d (account=%d platform=%s type=%s): %s",
			resp.StatusCode,
			account.ID,
			account.Platform,
			account.Type,
			gatewayprotocol.TruncateForLog(body, s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes),
		)
	}

	if gatewayprotocol.IsOpenAIRequestBodyTooLargeError(resp.StatusCode, upstreamMsg, body) {
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  resp.Header.Get("x-request-id"),
			Kind:               "failover",
			Message:            upstreamMsg,
			Detail:             upstreamDetail,
		})
		s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, body, requestedModel...)
		return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(
			resp.StatusCode,
			resp.Header,
			body,
			upstreamMsg,
			false,
		)
	}

	if status, errType, errMsg, matched := errorpolicy.ApplyErrorPassthroughRule(
		c,
		domain.PlatformOpenAI,
		resp.StatusCode,
		body,
		http.StatusBadGateway,
		"upstream_error",
		"Upstream request failed",
	); matched {
		ops.MarkResponseCommitted(c)
		if !writeOpenAIResponsesErrorAfterKeepalive(c, status, errType, errMsg) {
			c.JSON(status, gin.H{
				"error": gin.H{
					"type":    errType,
					"message": errMsg,
				},
			})
		}
		if upstreamMsg == "" {
			upstreamMsg = errMsg
		}
		if upstreamMsg == "" {
			return nil, fmt.Errorf("upstream error: %d (passthrough rule matched)", resp.StatusCode)
		}
		return nil, fmt.Errorf("upstream error: %d (passthrough rule matched) message=%s", resp.StatusCode, upstreamMsg)
	}

	// Check custom error codes
	if !account.ShouldHandleErrorCode(resp.StatusCode) {
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  resp.Header.Get("x-request-id"),
			Kind:               "http_error",
			Message:            upstreamMsg,
			Detail:             upstreamDetail,
		})
		ops.MarkResponseCommitted(c)
		if !writeOpenAIResponsesErrorAfterKeepalive(c, http.StatusInternalServerError, "upstream_error", "Upstream gateway error") {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": gin.H{
					"type":    "upstream_error",
					"message": "Upstream gateway error",
				},
			})
		}
		if upstreamMsg == "" {
			return nil, fmt.Errorf("upstream error: %d (not in custom error codes)", resp.StatusCode)
		}
		return nil, fmt.Errorf("upstream error: %d (not in custom error codes) message=%s", resp.StatusCode, upstreamMsg)
	}

	// Handle upstream error (mark account status)
	var reqModel string
	if len(requestedModel) > 0 {
		reqModel = strings.TrimSpace(requestedModel[0])
	}
	if reqModel == "" {
		reqModel, _, _ = extractOpenAIRequestMetaFromBody(requestBody)
		reqModel = canonicalOpenAIAccountSchedulingModel(account, reqModel)
	}
	shouldDisable := gatewayprotocol.GetOpsOpenAISafety(c) == nil && GetOpsCyberPolicy(c) == nil && s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, body, reqModel)
	kind := "http_error"
	if shouldDisable {
		kind = "failover"
	}
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform:           account.Platform,
		AccountID:          account.ID,
		AccountName:        account.Name,
		UpstreamStatusCode: resp.StatusCode,
		UpstreamRequestID:  resp.Header.Get("x-request-id"),
		Kind:               kind,
		Message:            upstreamMsg,
		Detail:             upstreamDetail,
	})
	if shouldDisable {
		return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(resp.StatusCode, resp.Header, body, upstreamMsg, false)
	}

	ops.MarkResponseCommitted(c)

	// A non-failover 400 is deterministic for the submitted request. Preserve the
	// sanitized OpenAI error metadata so downstream clients do not retry it as a 502.
	if isOpenAIDeterministicClientError(resp.StatusCode) {
		if account != nil && account.IsGrok() {
			if exceeded, ok := grokupstream.DetectGrokContextLengthExceeded(resp.StatusCode, body); ok {
				ops.InternalSetOpsUpstreamError(c, resp.StatusCode, exceeded.Message, upstreamDetail)
				if window := grokupstream.GrokContextWindowForClient(resp.Header, exceeded.Window); window > 0 {
					c.Header(grokupstream.GrokContextWindowHeader, strconv.FormatInt(window, 10))
				}
				if !writeOpenAIResponsesErrorAfterKeepalive(c, resp.StatusCode, "context_length_exceeded", exceeded.Message) {
					c.JSON(resp.StatusCode, gin.H{"error": gin.H{"type": "invalid_request_error", "code": "context_length_exceeded", "message": exceeded.Message}})
				}
				return nil, fmt.Errorf("upstream context length exceeded: %d", resp.StatusCode)
			}
		}
		writeOpenAIUpstreamClientError(c, resp.StatusCode, body, upstreamMsg)
		if upstreamMsg == "" {
			return nil, fmt.Errorf("upstream error: %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("upstream error: %d message=%s", resp.StatusCode, upstreamMsg)
	}

	// Return appropriate error response
	var errType, errMsg string
	var statusCode int

	switch resp.StatusCode {
	case 401:
		statusCode = http.StatusBadGateway
		errType = "upstream_error"
		errMsg = "Upstream authentication failed, please contact administrator"
	case 402:
		statusCode = http.StatusBadGateway
		errType = "upstream_error"
		errMsg = "Upstream payment required: insufficient balance or billing issue"
	case 403:
		statusCode = http.StatusBadGateway
		errType = "upstream_error"
		errMsg = "Upstream access forbidden, please contact administrator"
	case 429:
		statusCode = http.StatusTooManyRequests
		errType = "rate_limit_error"
		errMsg = "Upstream rate limit exceeded, please retry later"
	default:
		statusCode = http.StatusBadGateway
		errType = "upstream_error"
		errMsg = "Upstream request failed"
	}
	if gatewayprotocol.IsOpenAIContextWindowError(upstreamMsg, body) && upstreamMsg != "" {
		errMsg = upstreamMsg
	}

	if !writeOpenAIResponsesErrorAfterKeepalive(c, statusCode, errType, errMsg) {
		c.JSON(statusCode, gin.H{
			"error": gin.H{
				"type":    errType,
				"message": errMsg,
			},
		})
	}

	if upstreamMsg == "" {
		return nil, fmt.Errorf("upstream error: %d", resp.StatusCode)
	}
	return nil, fmt.Errorf("upstream error: %d message=%s", resp.StatusCode, upstreamMsg)
}

// compatErrorWriter is the signature for format-specific error writers used by
// the compat paths (Chat Completions and Anthropic Messages).
type compatErrorWriter func(c *gin.Context, statusCode int, errType, message string)

// handleCompatErrorResponse is the shared non-failover error handler for the
// Chat Completions and Anthropic Messages compat paths. It mirrors the logic of
// handleErrorResponse (passthrough rules, ShouldHandleErrorCode, rate-limit
// tracking, secondary failover) but delegates the final error write to the
// format-specific writer function.
func (s *OpenAIGatewayService) handleCompatErrorResponse(
	resp *http.Response,
	c *gin.Context,
	account *domain.Account,
	writeError compatErrorWriter,
	requestedModel ...string,
) (*domain.OpenAIForwardResult, error) {
	return s.handleCompatErrorResponseWithCode(resp, c, account, writeError, nil, requestedModel...)
}

func (s *OpenAIGatewayService) handleCompatErrorResponseWithCode(
	resp *http.Response,
	c *gin.Context,
	account *domain.Account,
	writeError compatErrorWriter,
	writeCodedError func(*gin.Context, int, string, string, string),
	requestedModel ...string,
) (*domain.OpenAIForwardResult, error) {
	body := s.readUpstreamErrorBody(resp)
	if denied := openAIWorkspaceIPFailure(account, resp.StatusCode, resp.Header, body); denied != nil {
		return nil, denied
	}
	body = s.redactAgentIdentitySensitiveBody(context.Background(), account, body)
	MarkOpenAIVerificationRecommendation(c, body, resp.StatusCode)
	requestCtx := context.Background()
	if c != nil && c.Request != nil {
		requestCtx = c.Request.Context()
	}
	upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(body)))
	if resp.StatusCode == http.StatusBadRequest && gatewayprotocol.IsOpenAIContextWindowError(upstreamMsg, body) {
		ops.InternalSetOpsUpstreamError(c, resp.StatusCode, upstreamMsg, "")
		ops.MarkResponseCommitted(c)
		ops.MarkClientRequestError(c)
		writeError(c, resp.StatusCode, "invalid_request_error", upstreamMsg)
		return nil, fmt.Errorf("upstream context window error: %d %s", resp.StatusCode, upstreamMsg)
	}
	if markUpstreamSafety(c, account, resp.StatusCode, body, resp.Header.Get("x-request-id"), requestedModel...) {
		status := GetOpsCyberPolicy(c).UpstreamStatus
		ops.MarkResponseCommitted(c)
		ops.InternalSetOpsUpstreamError(c, status, upstreamMsg, "")
		writeError(c, status, "invalid_request_error", upstreamMsg)
		return nil, fmt.Errorf("upstream safeguard rejection: %d", status)
	}
	if err := writeMarkedSafetyRule(c, account, resp.StatusCode, body, writeError); err != nil {
		return nil, err
	}
	if gatewayprotocol.IsOpenAIInvalidPromptPolicyError(upstreamMsg, body) {
		return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(resp.StatusCode, resp.Header, body, upstreamMsg, false)
	}
	if isOpenAIGenericUpstreamFailure(upstreamMsg, body) {
		// This helper is normally reached only after the caller's failover
		// predicate returned false. Keep the invariant local as well so direct
		// callers cannot accidentally commit the internal sentinel.
		requestedModelValue := ""
		if len(requestedModel) > 0 {
			requestedModelValue = requestedModel[0]
		}
		if failoverErr := s.failoverOpenAIUpstreamHTTPError(
			requestCtx,
			c,
			account,
			resp,
			body,
			upstreamMsg,
			requestedModelValue,
		); failoverErr != nil {
			return nil, failoverErr
		}
	}
	if s.autoDisableOnUpstreamInsufficientBalance(requestCtx, account, resp.StatusCode, body) {
		return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(
			resp.StatusCode,
			resp.Header,
			body,
			upstreamMsg,
			false,
		)
	}

	if detail, policy := openAIUpstreamPolicyErrorDetails(body); policy {
		markOpenAICyberPolicyEvent(c, body, resp.StatusCode, nil)
		ops.InternalSetOpsUpstreamError(c, resp.StatusCode, detail.Message, "")
		ops.MarkResponseCommitted(c)
		if c != nil && c.Request != nil && c.Request.URL != nil &&
			strings.HasSuffix(strings.TrimRight(c.Request.URL.Path, "/"), "/chat/completions") {
			policyErr, _ := writeOpenAIUpstreamPolicyErrorForEndpoint(c, resp.StatusCode, body)
			return nil, policyErr
		}
		writeError(c, openAIPolicyClientStatus(resp.StatusCode), detail.Type, detail.Message)
		return nil, fmt.Errorf("upstream response failed: %s", detail.Message)
	}
	if account != nil && account.Platform == domain.PlatformGrok && grokupstream.IsGrokContentPolicyRejection(resp.StatusCode, body) {
		clientMsg := grokupstream.GrokContentPolicyClientMessage(body)
		gatewayprotocol.MarkOpsOpenAISafety(c, gatewayprotocol.OpenAISafetyMark{UpstreamStatus: resp.StatusCode, Code: "content_policy_violation", Category: "openai_safety:content_policy", Message: clientMsg, UpstreamRequestID: resp.Header.Get("x-request-id")})
		ops.InternalSetOpsUpstreamError(c, resp.StatusCode, clientMsg, ops.TruncateString(string(body), 2048))
		ops.MarkResponseCommitted(c)
		writeError(c, http.StatusForbidden, "invalid_request_error", clientMsg)
		return nil, fmt.Errorf("grok content policy rejection: %s", clientMsg)
	}

	if upstreamMsg == "" {
		upstreamMsg = fmt.Sprintf("Upstream error: %d", resp.StatusCode)
	}
	upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(upstreamMsg)

	upstreamDetail := ""
	if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		upstreamDetail = ops.TruncateString(string(body), maxBytes)
	}
	ops.InternalSetOpsUpstreamError(c, resp.StatusCode, upstreamMsg, upstreamDetail)

	// Apply error passthrough rules
	if status, errType, errMsg, matched := errorpolicy.ApplyErrorPassthroughRule(
		c, account.Platform, resp.StatusCode, body,
		http.StatusBadGateway, "api_error", "Upstream request failed",
	); matched {
		ops.MarkResponseCommitted(c)
		writeError(c, status, errType, errMsg)
		if upstreamMsg == "" {
			upstreamMsg = errMsg
		}
		if upstreamMsg == "" {
			return nil, fmt.Errorf("upstream error: %d (passthrough rule matched)", resp.StatusCode)
		}
		return nil, fmt.Errorf("upstream error: %d (passthrough rule matched) message=%s", resp.StatusCode, upstreamMsg)
	}

	// Check custom error codes — if the account does not handle this status,
	// return a generic error without exposing upstream details.
	if !account.ShouldHandleErrorCode(resp.StatusCode) {
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  resp.Header.Get("x-request-id"),
			Kind:               "http_error",
			Message:            upstreamMsg,
			Detail:             upstreamDetail,
		})
		ops.MarkResponseCommitted(c)
		writeError(c, http.StatusInternalServerError, "api_error", "Upstream gateway error")
		if upstreamMsg == "" {
			return nil, fmt.Errorf("upstream error: %d (not in custom error codes)", resp.StatusCode)
		}
		return nil, fmt.Errorf("upstream error: %d (not in custom error codes) message=%s", resp.StatusCode, upstreamMsg)
	}

	// Track rate limits and decide whether to trigger secondary failover.
	var modelForCooldown string
	if len(requestedModel) > 0 {
		modelForCooldown = requestedModel[0]
	}
	shouldDisable := gatewayprotocol.GetOpsOpenAISafety(c) == nil && GetOpsCyberPolicy(c) == nil && s.handleOpenAIAccountUpstreamError(
		c.Request.Context(), account, resp.StatusCode, resp.Header, body, modelForCooldown,
	)
	kind := "http_error"
	if shouldDisable {
		kind = "failover"
	}
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform:           account.Platform,
		AccountID:          account.ID,
		AccountName:        account.Name,
		UpstreamStatusCode: resp.StatusCode,
		UpstreamRequestID:  resp.Header.Get("x-request-id"),
		Kind:               kind,
		Message:            upstreamMsg,
		Detail:             upstreamDetail,
	})
	if shouldDisable {
		return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(resp.StatusCode, resp.Header, body, upstreamMsg, false)
	}

	ops.MarkResponseCommitted(c)

	// Map status code to error type and write response
	errType := "api_error"
	switch {
	case resp.StatusCode == 400:
		ops.MarkClientRequestError(c)
		errType = "invalid_request_error"
	case resp.StatusCode == 404:
		errType = "not_found_error"
	case resp.StatusCode == 429:
		errType = "rate_limit_error"
	case resp.StatusCode >= 500:
		errType = "api_error"
	}

	if writeCodedError != nil && resp.StatusCode == http.StatusBadRequest && gatewayprotocol.GetOpsOpenAISafety(c) == nil && GetOpsCyberPolicy(c) == nil {
		writeCodedError(c, resp.StatusCode, errType, upstreamMsg, publicCompatBadRequestCode(body))
	} else {
		writeError(c, resp.StatusCode, errType, upstreamMsg)
	}
	return nil, fmt.Errorf("upstream error: %d %s", resp.StatusCode, upstreamMsg)
}

// A configured client-facing rewrite may change the response, but not the
// audit category. Hard cyber and Claude blocks keep their own protocol writer.
func writeMarkedSafetyRule(c *gin.Context, account *domain.Account, statusCode int, body []byte, writeError compatErrorWriter) error {
	if gatewayprotocol.GetOpsOpenAISafety(c) == nil || GetOpsCyberPolicy(c) != nil {
		return nil
	}
	platform, fallback := domain.PlatformOpenAI, "upstream_error"
	if writeError != nil && account != nil {
		platform, fallback = account.Platform, "api_error"
	}
	status, typ, msg, ok := errorpolicy.ApplyErrorPassthroughRule(c, platform, statusCode, body, http.StatusBadGateway, fallback, "Upstream request failed")
	if !ok {
		return nil
	}
	ops.MarkResponseCommitted(c)
	if writeError != nil {
		writeError(c, status, typ, msg)
	} else if !writeOpenAIResponsesErrorAfterKeepalive(c, status, typ, msg) {
		c.JSON(status, gin.H{"error": gin.H{"type": typ, "message": msg}})
	}
	return fmt.Errorf("upstream error: %d (passthrough rule matched)", statusCode)
}

// Only expose known error categories. A message prefix or an arbitrary
// provider-specific string is not a structured client error code.
func publicCompatBadRequestCode(body []byte) string {
	if !gjson.ValidBytes(body) {
		return ""
	}
	field := gjson.GetBytes(body, "error.code")
	if field.Type != gjson.String {
		return ""
	}
	code := strings.TrimSpace(field.Str)
	if code == "upstream_error" || code == "invalid_function_parameters" || isOpenAIStreamDeterministicClientErrorCode(code) {
		return code
	}
	return ""
}
