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
	appcatalog "github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func (s *OpenAIGatewayService) BindGrokMediaVideoRequestAccount(
	ctx context.Context,
	groupID *int64,
	requestID string,
	userID, apiKeyID, accountID int64,
) error {
	if s == nil || s.cache == nil {
		return fmt.Errorf("grok video request binding cache is unavailable")
	}
	sessionHash := grokupstream.GrokMediaVideoRequestSessionHash(requestID, userID, apiKeyID)
	cacheKey := s.openAISessionCacheKey(sessionHash)
	if cacheKey == "" || accountID <= 0 {
		return fmt.Errorf("grok video request binding is invalid")
	}
	ttl := appsettings.OpenaiStickySessionTTL
	if s.cfg != nil && s.cfg.Gateway.OpenAIWS.StickySessionTTLSeconds > 0 {
		ttl = time.Duration(s.cfg.Gateway.OpenAIWS.StickySessionTTLSeconds) * time.Second
	}
	return s.cache.SetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), cacheKey, accountID, ttl)
}

func (s *OpenAIGatewayService) ResolveGrokMediaVideoRequestAccount(
	ctx context.Context,
	groupID *int64,
	requestID string,
	userID, apiKeyID int64,
) (int64, error) {
	if s == nil || s.cache == nil {
		return 0, fmt.Errorf("grok video request binding cache is unavailable")
	}
	cacheKey := s.openAISessionCacheKey(grokupstream.GrokMediaVideoRequestSessionHash(requestID, userID, apiKeyID))
	if cacheKey == "" {
		return 0, fmt.Errorf("grok video request binding is invalid")
	}
	return s.cache.GetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), cacheKey)
}

// SelectGrokMediaVideoRequestAccount admits only the account bound when the
// video task was created. Generic sticky selection may escape a degraded or
// busy account and overwrite the ownership semantics required by lookups.
func (s *OpenAIGatewayService) SelectGrokMediaVideoRequestAccount(
	ctx context.Context,
	groupID *int64,
	sessionHash string,
	accountID int64,
	requestedModel string,
) (*scheduler.AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
	decision := domain.OpenAIAccountScheduleDecision{Layer: appsettings.OpenAIAccountScheduleLayerSessionSticky}
	if s == nil || accountID <= 0 || strings.TrimSpace(sessionHash) == "" {
		return nil, decision, domain.ErrNoAvailableAccounts
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = scheduler.WithOpenAIProfitControlSuppressed(ctx)
	scheduler := NewDefaultOpenAIAccountSchedulerState(s, nil)
	selection, _, err := scheduler.SelectBySessionHash(ctx, domain.OpenAIAccountScheduleRequest{
		GroupID:               groupID,
		Platform:              domain.PlatformGrok,
		SessionHash:           sessionHash,
		StickyAccountID:       accountID,
		PreserveStickyBinding: true,
		DisableStickyEscape:   true,
		RequestedModel:        requestedModel,
		RequiredTransport:     domain.OpenAIUpstreamTransportHTTPSSE,
	})
	if err != nil {
		return nil, decision, err
	}
	if selection == nil || selection.Account == nil {
		return nil, decision, domain.ErrNoAvailableAccounts
	}
	decision.StickySessionHit = true
	decision.SelectedAccountID = selection.Account.ID
	decision.SelectedAccountType = selection.Account.Type
	return selection, decision, nil
}

func (s *OpenAIGatewayService) ForwardGrokMedia(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	endpoint grokupstream.GrokMediaEndpoint,
	requestID string,
	body []byte,
	contentType string,
) (*domain.OpenAIForwardResult, error) {
	startTime := time.Now()
	if account == nil {
		return nil, fmt.Errorf("grok account is required")
	}
	if account.Platform != domain.PlatformGrok {
		return nil, fmt.Errorf("account platform %s is not supported for grok media", account.Platform)
	}
	if endpoint == grokupstream.GrokMediaEndpointVideoContent {
		token, _, err := s.InternalGetRequestCredential(ctx, c, account)
		if err != nil {
			return nil, err
		}
		return s.forwardGrokMediaVideoContent(ctx, c, account, token, requestID, startTime)
	}
	targetURL, err := grokupstream.BuildGrokMediaURL(account, s.cfg, endpoint, requestID)
	if err != nil {
		return nil, err
	}

	body, contentType, err = grokupstream.PrepareGrokMediaForwardBody(endpoint, body, contentType)
	if err != nil {
		return nil, err
	}
	body, contentType, err = grokupstream.NormalizeGrokMediaForwardBody(endpoint, body, contentType)
	if err != nil {
		return nil, err
	}
	requestInfo := grokupstream.ParseGrokMediaRequest(contentType, body)
	upstreamModel := requestInfo.Model
	if endpoint.RequiresRequestBody() && gjson.ValidBytes(body) {
		if mappedModel := strings.TrimSpace(account.GetMappedModel(requestInfo.Model)); mappedModel != "" {
			upstreamModel = mappedModel
		}
		if upstreamModel != requestInfo.Model {
			body, err = sjson.SetBytes(body, "model", upstreamModel)
			if err != nil {
				return nil, fmt.Errorf("rewrite grok media account mapped model: %w", err)
			}
		}
	}
	body, contentType, err = grokupstream.SanitizeGrokMediaForwardBody(endpoint, body, contentType)
	if err != nil {
		return nil, err
	}
	if endpoint.RequiresRequestBody() && s.customModelCapabilities != nil {
		modality := "video"
		if endpoint == grokupstream.GrokMediaEndpointImagesGenerations || endpoint == grokupstream.GrokMediaEndpointImagesEdits {
			modality = "image"
		}
		body, err = appcatalog.ApplyModelAttributes(
			ctx,
			s.customModelCapabilities,
			requestInfo.Model,
			modality,
			nil,
			body,
			contentType,
		)
		if err != nil {
			return nil, err
		}
	}
	var adapterHeaders map[string]string
	if endpoint.RequiresRequestBody() && s.customModelCapabilities != nil {
		requestAdapter, configured, resolveErr := s.resolveCustomModelRequestAdapter(
			ctx,
			requestInfo.Model,
			upstreamModel,
		)
		if resolveErr != nil {
			return nil, resolveErr
		}
		if configured {
			clientEndpoint := grokupstream.GrokMediaClientEndpointPath(endpoint)
			adapted, adaptErr := applyCustomModelRequestAdapter(
				body,
				contentType,
				clientEndpoint,
				grokupstream.BuildGrokMediaRequestVariables(requestInfo, clientEndpoint, body, contentType, upstreamModel),
				requestAdapter,
				func() (map[string]any, error) { return gatewayprotocol.CustomModelJSONAdapterBase(body, contentType) },
			)
			if adaptErr != nil {
				return nil, adaptErr
			}
			body = adapted.Body
			contentType = adapted.ContentType
			adapterHeaders = adapted.Headers
			if adapted.Endpoint != clientEndpoint {
				targetURL, err = grokupstream.ReplaceGrokMediaURLPath(targetURL, adapted.Endpoint)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	modelCtx := withGrokTeamRateLimitModel(ctx, upstreamModel)
	token, _, err := s.InternalGetRequestCredential(modelCtx, c, account)
	if err != nil {
		return nil, err
	}

	var bodyReader io.Reader
	if endpoint.RequiresRequestBody() {
		bodyReader = bytes.NewReader(body)
	}
	upstreamCtx, releaseUpstreamCtx := detachUpstreamContext(modelCtx)
	defer releaseUpstreamCtx()
	upstreamReq, err := http.NewRequestWithContext(upstreamCtx, endpoint.HttpMethod(), targetURL, bodyReader)
	if err != nil {
		return nil, err
	}
	upstreamReq.Header.Set("Authorization", "Bearer "+token)
	upstreamReq.Header.Set("Accept", "application/json")
	if account.IsGrokOAuth() && domain.IsGrokCLIProxyTarget(targetURL) {
		grokupstream.ApplyGrokCLIHeaders(upstreamReq.Header)
	}
	if endpoint.RequiresRequestBody() {
		contentType = strings.TrimSpace(contentType)
		if contentType == "" {
			contentType = "application/json"
		}
		upstreamReq.Header.Set("Content-Type", contentType)
	}
	// 自定义模型模板请求头先应用，账号级请求头覆写最后应用并优先。
	for name, value := range adapterHeaders {
		upstreamReq.Header.Set(domain.ResolveWireCasing(name), value)
	}
	// 账号级请求头覆写最后应用，配置值优先于内置默认头。
	account.ApplyHeaderOverridesWithContext(ctx, upstreamReq.Header)

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	upstreamStart := time.Now()
	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, upstreamReq, proxyURL, account)
	ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
	if err != nil {
		return nil, s.handleOpenAIUpstreamTransportError(modelCtx, c, account, err, false)
	}
	defer func() { _ = resp.Body.Close() }()

	requestIDHeader := appsettings.FirstNonEmpty(resp.Header.Get("x-request-id"), resp.Header.Get("xai-request-id"))
	requestModel := requestInfo.Model
	if resp.StatusCode >= 400 {
		return s.handleGrokMediaErrorResponse(modelCtx, resp, c, account, requestIDHeader, upstreamModel)
	}

	s.updateGrokUsageFromResponse(modelCtx, account, resp.Header, resp.StatusCode)
	respBody, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, gatewayprotocol.OpenAITooLargeError)
	if err != nil {
		return nil, err
	}
	if endpoint == grokupstream.GrokMediaEndpointImagesGenerations || endpoint == grokupstream.GrokMediaEndpointImagesEdits {
		if gatewayprotocol.CountOpenAIResponseImageOutputsFromJSONBytes(respBody) <= 0 {
			ops.InternalSetOpsUpstreamError(c, http.StatusBadGateway, "xAI upstream returned no image output", ops.TruncateString(string(respBody), 512))
			return nil, &domain.UpstreamFailoverError{
				StatusCode:      http.StatusBadGateway,
				ResponseBody:    respBody,
				ResponseHeaders: resp.Header.Clone(),
			}
		}
	}
	if endpoint == grokupstream.GrokMediaEndpointVideoStatus {
		respBody = grokupstream.RewriteGrokMediaVideoContentURLs(
			respBody,
			requestID,
			grokupstream.GrokMediaContentProxyURL(c, requestID),
		)
	}
	grokupstream.WriteGrokMediaResponse(c, resp, respBody, s.responseHeaderFilter)
	usage := grokupstream.GrokMediaUsageFromResponse(endpoint, requestInfo, respBody)
	return &domain.OpenAIForwardResult{
		RequestID:              requestIDHeader,
		ResponseID:             usage.ResponseID,
		Usage:                  usage.Usage,
		Model:                  requestModel,
		BillingModel:           requestModel,
		UpstreamModel:          upstreamModel,
		ResponseHeaders:        resp.Header.Clone(),
		Duration:               time.Since(startTime),
		ImageCount:             usage.ImageCount,
		ImageSize:              usage.ImageSize,
		ImageInputSize:         usage.ImageInputSize,
		ImageOutputSizes:       usage.ImageOutputSizes,
		ImageBillingSizeLocked: usage.ImageBillingSizeLocked,
		VideoCount:             usage.VideoCount,
		VideoResolution:        usage.VideoResolution,
		VideoDurationSeconds:   usage.VideoDurationSeconds,
	}, nil
}

func (s *OpenAIGatewayService) forwardGrokMediaVideoContent(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	token, requestID string,
	startTime time.Time,
) (*domain.OpenAIForwardResult, error) {
	statusURL, err := grokupstream.BuildGrokMediaURL(account, s.cfg, grokupstream.GrokMediaEndpointVideoStatus, requestID)
	if err != nil {
		return nil, err
	}

	upstreamCtx, releaseUpstreamCtx := detachUpstreamContext(ctx)
	defer releaseUpstreamCtx()
	statusReq, err := http.NewRequestWithContext(
		accounttransport.WithHTTPUpstreamRedirectsDisabled(upstreamCtx),
		http.MethodGet,
		statusURL,
		nil,
	)
	if err != nil {
		return nil, err
	}
	statusReq.Header.Set("Authorization", "Bearer "+token)
	statusReq.Header.Set("Accept", "application/json")
	if account.IsGrokOAuth() && domain.IsGrokCLIProxyTarget(statusURL) {
		grokupstream.ApplyGrokCLIHeaders(statusReq.Header)
	}
	account.ApplyHeaderOverridesWithContext(ctx, statusReq.Header)

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	upstreamStart := time.Now()
	statusResp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, statusReq, proxyURL, account)
	if err != nil {
		ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
		return nil, s.handleOpenAIUpstreamTransportError(ctx, c, account, err, false)
	}
	statusRequestID := appsettings.FirstNonEmpty(statusResp.Header.Get("x-request-id"), statusResp.Header.Get("xai-request-id"))
	if statusResp.StatusCode >= 300 {
		defer func() { _ = statusResp.Body.Close() }()
		ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
		if statusResp.StatusCode < 400 {
			return nil, fmt.Errorf("grok media status redirect is not allowed")
		}
		return s.handleGrokMediaErrorResponse(ctx, statusResp, c, account, statusRequestID, "")
	}
	statusBody, err := gatewayprotocol.ReadUpstreamResponseBody(statusResp.Body, s.cfg, c, gatewayprotocol.OpenAITooLargeError)
	_ = statusResp.Body.Close()
	if err != nil {
		ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
		return nil, err
	}

	contentURL, err := grokupstream.GrokMediaSignedVideoContentURL(statusBody, requestID)
	if err != nil {
		ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
		return nil, err
	}
	signedContent := contentURL != ""
	if !signedContent {
		contentURL, err = grokupstream.BuildGrokMediaURL(account, s.cfg, grokupstream.GrokMediaEndpointVideoContent, requestID)
		if err != nil {
			ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
			return nil, err
		}
	}

	contentReq, err := http.NewRequestWithContext(
		accounttransport.WithHTTPUpstreamRedirectsDisabled(upstreamCtx),
		http.MethodGet,
		contentURL,
		nil,
	)
	if err != nil {
		ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
		return nil, err
	}
	contentReq.Header.Set("Accept", "*/*")
	if c != nil {
		if rangeHeader := strings.TrimSpace(c.GetHeader("Range")); rangeHeader != "" {
			contentReq.Header.Set("Range", rangeHeader)
		}
	}
	if !signedContent {
		contentReq.Header.Set("Authorization", "Bearer "+token)
		if account.IsGrokOAuth() && domain.IsGrokCLIProxyTarget(contentURL) {
			grokupstream.ApplyGrokCLIHeaders(contentReq.Header)
		}
		account.ApplyHeaderOverridesWithContext(ctx, contentReq.Header)
	}

	contentResp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, contentReq, proxyURL, account)
	ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
	if err != nil {
		return nil, s.handleOpenAIUpstreamTransportError(ctx, c, account, err, false)
	}
	defer func() { _ = contentResp.Body.Close() }()
	contentRequestID := appsettings.FirstNonEmpty(contentResp.Header.Get("x-request-id"), contentResp.Header.Get("xai-request-id"), statusRequestID)
	if contentResp.StatusCode >= 300 && contentResp.StatusCode < 400 {
		return nil, fmt.Errorf("grok media signed content redirect is not allowed")
	}
	if contentResp.StatusCode >= 400 && contentResp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		return s.handleGrokMediaErrorResponse(ctx, contentResp, c, account, contentRequestID, "")
	}

	s.updateGrokUsageFromResponse(ctx, account, contentResp.Header, contentResp.StatusCode)
	if err := grokupstream.WriteGrokMediaContentResponse(c, contentResp); err != nil {
		return nil, err
	}
	return &domain.OpenAIForwardResult{
		RequestID:       contentRequestID,
		ResponseHeaders: contentResp.Header.Clone(),
		Duration:        time.Since(startTime),
	}, nil
}

func (s *OpenAIGatewayService) handleGrokMediaErrorResponse(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *domain.Account,
	requestIDHeader string,
	requestedModel string,
) (*domain.OpenAIForwardResult, error) {
	body := s.readUpstreamErrorBody(resp)
	// Reconcile readiness before configurable passthrough branches can return;
	// otherwise a Grok 429 can remain schedulable.
	s.handleGrokAccountUpstreamError(withGrokTeamRateLimitModel(ctx, requestedModel), account, resp.StatusCode, resp.Header, body)
	upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(grokupstream.GrokUpstreamErrorMessage(body)))
	if upstreamMsg == "" {
		upstreamMsg = fmt.Sprintf("xAI upstream returned status %d", resp.StatusCode)
	}

	upstreamDetail := ""
	if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		upstreamDetail = ops.TruncateString(string(body), maxBytes)
	}
	ops.InternalSetOpsUpstreamError(c, resp.StatusCode, upstreamMsg, upstreamDetail)
	if grokupstream.IsGrokContentPolicyRejection(resp.StatusCode, body) {
		clientMsg := grokupstream.GrokContentPolicyClientMessage(body)
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  requestIDHeader,
			Kind:               "http_error",
			Message:            clientMsg,
			Detail:             upstreamDetail,
		})
		ops.MarkResponseCommitted(c)
		grokupstream.WriteGrokMediaErrorResponse(c, http.StatusForbidden, "invalid_request_error", clientMsg, grokupstream.GrokUpstreamErrorCode(body))
		return nil, fmt.Errorf("grok content policy rejection: %s", clientMsg)
	}

	if status, errType, errMsg, matched := errorpolicy.ApplyErrorPassthroughRuleWithMessage(
		c,
		account.Platform,
		resp.StatusCode,
		body,
		http.StatusBadGateway,
		"upstream_error",
		"Upstream request failed",
		grokupstream.GrokUpstreamErrorMessage,
	); matched {
		ops.MarkResponseCommitted(c)
		grokupstream.WriteGrokMediaErrorResponse(c, status, errType, errMsg, "")
		return nil, fmt.Errorf("upstream error: %d (passthrough rule matched) message=%s", resp.StatusCode, upstreamMsg)
	}

	if !account.ShouldHandleErrorCode(resp.StatusCode) {
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  requestIDHeader,
			Kind:               "http_error",
			Message:            upstreamMsg,
			Detail:             upstreamDetail,
		})
		ops.MarkResponseCommitted(c)
		grokupstream.WriteGrokMediaErrorResponse(c, http.StatusInternalServerError, "upstream_error", "Upstream gateway error", "")
		return nil, fmt.Errorf("upstream error: %d (not in custom error codes) message=%s", resp.StatusCode, upstreamMsg)
	}

	kind := "http_error"
	if s.shouldFailoverGrokUpstreamError(resp.StatusCode, body) {
		kind = "failover"
	}
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform:           account.Platform,
		AccountID:          account.ID,
		AccountName:        account.Name,
		UpstreamStatusCode: resp.StatusCode,
		UpstreamRequestID:  requestIDHeader,
		Kind:               kind,
		Message:            upstreamMsg,
		Detail:             upstreamDetail,
	})
	if kind == "failover" {
		return nil, &domain.UpstreamFailoverError{
			StatusCode:             resp.StatusCode,
			ResponseBody:           body,
			ResponseHeaders:        resp.Header.Clone(),
			RetryableOnSameAccount: account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode),
		}
	}

	ops.MarkResponseCommitted(c)
	grokupstream.WriteGrokMediaErrorResponse(c, resp.StatusCode, grokupstream.GrokMediaErrorType(resp.StatusCode), upstreamMsg, grokupstream.GrokUpstreamErrorCode(body))
	return nil, fmt.Errorf("upstream error: %d %s", resp.StatusCode, upstreamMsg)
}
