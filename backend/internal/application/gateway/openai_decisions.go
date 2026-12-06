package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// ForwardDecisions forwards the public OpenAI Decisions API without routing it
// through the Responses protocol adapter. Decisions is a JSON-only, API-key
// endpoint; the request and typed answer payloads must remain byte-compatible
// with the upstream API.
func (s *OpenAIGatewayService) ForwardDecisions(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
) (*domain.OpenAIForwardResult, error) {
	startTime := time.Now()
	if s == nil || c == nil || account == nil {
		return nil, fmt.Errorf("service, context, and account are required")
	}
	if account.Type != domain.AccountTypeAPIKey {
		return nil, fmt.Errorf("decisions requires an OpenAI API key account")
	}
	if err := s.openAIAccountRuntimeBlockedFailover(account); err != nil {
		return nil, err
	}

	requestedModel := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	if requestedModel == "" {
		writeOpenAIDecisionsError(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return nil, fmt.Errorf("missing model in request")
	}
	billingModel := domain.ResolveOpenAIForwardModel(account, requestedModel, "")
	upstreamModel := domain.NormalizeOpenAIModelForUpstream(account, billingModel)
	upstreamBody := body
	if upstreamModel != requestedModel {
		upstreamBody = approuting.ReplaceModelInBody(body, upstreamModel)
	}

	baseURL := account.GetOpenAIBaseURL()
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}
	validatedURL, err := s.ValidateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base_url: %w", err)
	}
	targetURL := buildOpenAIDecisionsURL(validatedURL)
	SetActualOpenAIUpstreamEndpoint(c, "/v1/decisions")

	apiKey := account.GetOpenAIApiKey()
	if apiKey == "" {
		return nil, fmt.Errorf("account %d missing api_key", account.ID)
	}
	upstreamCtx, releaseUpstreamCtx := detachUpstreamContext(ctx)
	upstreamReq, err := http.NewRequestWithContext(upstreamCtx, http.MethodPost, targetURL, bytes.NewReader(upstreamBody))
	releaseUpstreamCtx()
	if err != nil {
		return nil, fmt.Errorf("build upstream request: %w", err)
	}
	upstreamReq = upstreamReq.WithContext(accounttransport.WithHTTPUpstreamProfile(upstreamReq.Context(), accounttransport.HTTPUpstreamProfileOpenAI))
	upstreamReq.Header.Set("Content-Type", "application/json")
	upstreamReq.Header.Set("Authorization", "Bearer "+apiKey)
	upstreamReq.Header.Set("Accept", "application/json")
	for key, values := range c.Request.Header {
		if openaiCCRawAllowedHeaders[strings.ToLower(key)] {
			for _, value := range values {
				upstreamReq.Header.Add(key, value)
			}
		}
	}
	if customUA := account.GetOpenAIUserAgent(); customUA != "" {
		upstreamReq.Header.Set("user-agent", customUA)
	}
	account.ApplyHeaderOverridesWithContext(ctx, upstreamReq.Header)
	s.applyOpenAILocationHeader(upstreamCtx, upstreamReq.Header, account)

	proxyURL := ""
	if account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	upstreamStart := time.Now()
	resp, err := s.doAccountHTTPUpstream(upstreamReq, proxyURL, account)
	ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
	if err != nil {
		safeErr := upstreamerror.SanitizeUpstreamErrorMessage(err.Error())
		ops.InternalSetOpsUpstreamError(c, 0, safeErr, "")
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: 0,
			Kind:               "request_error",
			Message:            safeErr,
		})
		writeOpenAIDecisionsError(c, http.StatusBadGateway, "upstream_error", "Upstream request failed")
		return nil, fmt.Errorf("upstream request failed: %s", safeErr)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, gatewayprotocol.OpenAITooLargeError)
	if err != nil {
		if !errors.Is(err, gatewayprotocol.ErrUpstreamResponseBodyTooLarge) {
			writeOpenAIDecisionsError(c, http.StatusBadGateway, "api_error", "Failed to read upstream response")
		}
		return nil, fmt.Errorf("read decisions response: %w", err)
	}

	if resp.StatusCode >= http.StatusBadRequest {
		upstreamMessage := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(respBody)))
		if s.autoDisableOnUpstreamInsufficientBalance(ctx, account, resp.StatusCode, respBody) {
			return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(resp.StatusCode, resp.Header, respBody, upstreamMessage, false)
		}
		if s.shouldFailoverOpenAIUpstreamResponse(resp.StatusCode, upstreamMessage, respBody) {
			shouldDisable := s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, respBody, upstreamModel)
			return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(
				resp.StatusCode,
				resp.Header,
				respBody,
				upstreamMessage,
				!shouldDisable && account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode),
			)
		}
	}

	writeOpenAIDecisionsResponse(c, resp, respBody, s.responseHeaderFilter)
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("upstream returned status %d", resp.StatusCode)
	}

	usage, _ := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(respBody)
	return &domain.OpenAIForwardResult{
		RequestID:        gatewayprotocol.FirstNonEmptyString(resp.Header.Get("x-request-id"), resp.Header.Get("request-id")),
		ResponseID:       extractOpenAIResponseIDFromJSONBytes(respBody),
		Usage:            usage,
		Model:            requestedModel,
		BillingModel:     billingModel,
		UpstreamModel:    upstreamModel,
		UpstreamEndpoint: "/v1/decisions",
		ResponseHeaders:  resp.Header.Clone(),
		Duration:         time.Since(startTime),
		Stream:           false,
	}, nil
}

func writeOpenAIDecisionsResponse(c *gin.Context, resp *http.Response, body []byte, filter *responseheaders.CompiledHeaderFilter) {
	if c == nil || resp == nil || c.Writer.Written() {
		return
	}
	responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, filter)
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	c.Data(resp.StatusCode, contentType, body)
}

func writeOpenAIDecisionsError(c *gin.Context, statusCode int, errType, message string) {
	if c == nil || c.Writer.Written() {
		return
	}
	c.JSON(statusCode, gin.H{"error": gin.H{"type": errType, "message": message}})
}
