package gateway

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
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
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	multimodalVideosGenerationsPath = "/v1/videos/generations"
	multimodalVideosEditsPath       = "/v1/videos/edits"
	multimodalVideosExtensionsPath  = "/v1/videos/extensions"

	MultimodalVideoRequestSessionPrefix = "multimodal-video:"
)

// multimodalMediaClientEndpointPath 返回媒体端点对应的客户端 API 路径，
// 用于自定义模型 request_adapter 的 match.endpoint 判定与 {{request.endpoint}} 变量。
func multimodalMediaClientEndpointPath(endpoint mediaprotocol.Operation) string {
	switch endpoint {
	case mediaprotocol.ImageGenerate:
		return domain.OpenAIImagesGenerationsEndpoint
	case mediaprotocol.ImageEdit:
		return domain.OpenAIImagesEditsEndpoint
	case mediaprotocol.VideoGenerate:
		return multimodalVideosGenerationsPath
	case mediaprotocol.VideoEdit:
		return multimodalVideosEditsPath
	case mediaprotocol.VideoExtend:
		return multimodalVideosExtensionsPath
	default:
		return ""
	}
}

func MultimodalMediaUpstreamPath(endpoint mediaprotocol.Operation, requestID string) (string, error) {
	switch endpoint {
	case mediaprotocol.ImageGenerate:
		return domain.OpenAIImagesGenerationsEndpoint, nil
	case mediaprotocol.ImageEdit:
		return domain.OpenAIImagesEditsEndpoint, nil
	// 上游媒体分组只公开 /v1/videos/generations；视频编辑与续写都通过
	// referenceVideos 在该端点上表达，上游没有独立的 edits/extensions 路径。
	case mediaprotocol.VideoGenerate,
		mediaprotocol.VideoEdit,
		mediaprotocol.VideoExtend:
		return multimodalVideosGenerationsPath, nil
	case mediaprotocol.VideoStatus:
		return "/v1/videos/" + url.PathEscape(strings.Trim(requestID, "/")), nil
	case mediaprotocol.VideoContent:
		return "/v1/videos/" + url.PathEscape(strings.Trim(requestID, "/")) + "/content", nil
	default:
		return "", fmt.Errorf("unsupported multimodal media endpoint: %s", endpoint)
	}
}

func buildMultimodalMediaURL(account *domain.Account, endpoint mediaprotocol.Operation, requestID string) (string, error) {
	if account == nil || !account.IsMultimodal() {
		return "", fmt.Errorf("multimodal account is required")
	}
	if endpoint.IsVideoTaskRequest() && strings.TrimSpace(requestID) == "" {
		return "", fmt.Errorf("multimodal media request id is required")
	}
	path, err := MultimodalMediaUpstreamPath(endpoint, requestID)
	if err != nil {
		return "", err
	}
	baseURL := strings.TrimSpace(account.GetMultimodalBaseURL())
	if baseURL == "" {
		return "", fmt.Errorf("multimodal account base_url is required")
	}
	return gatewayprotocol.BuildOpenAIEndpointURL(baseURL, path), nil
}

// MultimodalMediaVideoRequestSessionHash 为视频任务生成稳定的归属会话哈希。
// 使用独立前缀，避免与 Grok 视频任务在同一 sticky session 缓存中串号。
func MultimodalMediaVideoRequestSessionHash(requestID string, userID, apiKeyID int64) string {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" || userID <= 0 || apiKeyID <= 0 {
		return ""
	}
	ownerSeed := fmt.Sprintf("%d:%d:%s", userID, apiKeyID, requestID)
	return MultimodalVideoRequestSessionPrefix + gatewayprotocol.DeriveSessionHashFromSeed(ownerSeed)
}

// BindMultimodalMediaVideoRequestAccount 记录视频任务创建时使用的账号，
// 后续轮询与取片必须回到同一账号，否则上游任务不可见。
func (s *OpenAIGatewayService) BindMultimodalMediaVideoRequestAccount(
	ctx context.Context,
	groupID *int64,
	requestID string,
	userID, apiKeyID, accountID int64,
) error {
	if s == nil || s.cache == nil {
		return fmt.Errorf("multimodal video request binding cache is unavailable")
	}
	sessionHash := MultimodalMediaVideoRequestSessionHash(requestID, userID, apiKeyID)
	cacheKey := s.openAISessionCacheKey(sessionHash)
	if cacheKey == "" || accountID <= 0 {
		return fmt.Errorf("multimodal video request binding is invalid")
	}
	ttl := appsettings.OpenaiStickySessionTTL
	if s.cfg != nil && s.cfg.Gateway.OpenAIWS.StickySessionTTLSeconds > 0 {
		ttl = time.Duration(s.cfg.Gateway.OpenAIWS.StickySessionTTLSeconds) * time.Second
	}
	return s.cache.SetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), cacheKey, accountID, ttl)
}

func (s *OpenAIGatewayService) ResolveMultimodalMediaVideoRequestAccount(
	ctx context.Context,
	groupID *int64,
	requestID string,
	userID, apiKeyID int64,
) (int64, error) {
	if s == nil || s.cache == nil {
		return 0, fmt.Errorf("multimodal video request binding cache is unavailable")
	}
	sessionHash := MultimodalMediaVideoRequestSessionHash(requestID, userID, apiKeyID)
	cacheKey := s.openAISessionCacheKey(sessionHash)
	if cacheKey == "" {
		return 0, fmt.Errorf("multimodal video request binding is invalid")
	}
	return s.cache.GetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), cacheKey)
}

// SelectMultimodalMediaVideoRequestAccount 只接受任务创建时绑定的账号。
// 通用 sticky 选号可能逃逸到其它可用账号并覆盖归属语义，因此这里显式禁用逃逸。
func (s *OpenAIGatewayService) SelectMultimodalMediaVideoRequestAccount(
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
		Platform:              domain.PlatformMultimodal,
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

// ForwardMultimodalMedia forwards a media request using the legacy per-second
// resolution validation behavior. Callers that already resolved the group's
// billing mode should use ForwardMultimodalMediaWithResolutionTierBilling.
func (s *OpenAIGatewayService) ForwardMultimodalMedia(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	endpoint mediaprotocol.Operation,
	requestID string,
	body []byte,
	contentType string,
	videoHold *domain.BalanceHoldRecord,
) (*domain.OpenAIForwardResult, error) {
	return s.forwardMultimodalMedia(ctx, c, account, endpoint, requestID, body, contentType, videoHold, false)
}

// ForwardMultimodalMediaWithResolutionTierBilling forwards a request with an
// explicit per-request pricing decision. Unknown tiers are rejected only when
// this flag is true, preserving per-second video compatibility.
func (s *OpenAIGatewayService) ForwardMultimodalMediaWithResolutionTierBilling(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	endpoint mediaprotocol.Operation,
	requestID string,
	body []byte,
	contentType string,
	videoHold *domain.BalanceHoldRecord,
	resolutionTierBilling bool,
) (*domain.OpenAIForwardResult, error) {
	return s.forwardMultimodalMedia(ctx, c, account, endpoint, requestID, body, contentType, videoHold, resolutionTierBilling)
}

func (s *OpenAIGatewayService) forwardMultimodalMedia(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	endpoint mediaprotocol.Operation,
	requestID string,
	body []byte,
	contentType string,
	videoHold *domain.BalanceHoldRecord,
	resolutionTierBilling bool,
) (*domain.OpenAIForwardResult, error) {
	startTime := time.Now()
	if account == nil {
		return nil, fmt.Errorf("multimodal account is required")
	}
	if account.Platform != domain.PlatformMultimodal {
		return nil, fmt.Errorf("account platform %s is not supported for multimodal media", account.Platform)
	}
	route, err := resolveMultimodalUpstream(account, endpoint, requestID)
	if err != nil {
		return nil, err
	}
	arkNative := IsMultimodalArkNativeTask(c)
	thirdPartyVideo := route.driver != nil && route.driver.Name() == mediaprotocol.ThirdPartyVideo
	if arkNative {
		if err := requireArkNativeDriver(route.driver); err != nil {
			return nil, err
		}
	}
	if endpoint == mediaprotocol.VideoCancel {
		if !arkNative {
			return nil, fmt.Errorf("%w: task cancellation requires the native Ark task API", mediaprotocol.ErrUnsupported)
		}
		return s.cancelMultimodalArkTask(ctx, c, account, route, requestID, startTime)
	}
	targetURL := route.url
	if endpoint == mediaprotocol.VideoContent && route.driver == nil {
		token, _, err := s.InternalGetRequestCredential(ctx, c, account)
		if err != nil {
			return nil, err
		}
		return s.forwardMultimodalMediaVideoContent(ctx, c, account, token, requestID, startTime)
	}
	originalBody := body

	// Preserve client parameters before the upstream adapter forces SSE or maps
	// fields. Response format and billing must use the original request intent.
	requestInfo := grokupstream.ParseGrokMediaRequest(contentType, body)
	clientWantsStream := endpoint.IsGenerationRequest() && requestInfo.Stream
	var videoReq VideoBalanceHoldRequest
	if endpoint.IsVideoGenerationRequest() {
		requestInfo.ResolutionTierLocked = resolutionTierBilling
		videoReq, err = NewVideoBalanceHoldRequest(nil, account, requestInfo, body)
		if err != nil {
			return nil, err
		}
		if thirdPartyVideo && videoHold != nil && (videoHold.DurationSeconds != videoReq.DurationSeconds || videoHold.Resolution != videoReq.Resolution) {
			return nil, fmt.Errorf("video request does not match the reserved price")
		}
		if videoReq.SeedanceModel != "" || thirdPartyVideo {
			requestInfo.Resolution = videoReq.Resolution
			requestInfo.DurationSeconds = videoReq.DurationSeconds
		}
	}
	if route.driver == nil {
		body, contentType, err = PrepareMultimodalRelayStream(endpoint, body, contentType, clientWantsStream)
		if err != nil {
			return nil, err
		}
		body, err = NormalizeMultimodalVideoReferenceBody(endpoint, body)
		if err != nil {
			return nil, err
		}
	}
	upstreamModel := requestInfo.Model
	if endpoint.RequiresRequestBody() && (route.driver != nil || gjson.ValidBytes(body)) {
		if mappedModel := strings.TrimSpace(account.GetMappedModel(requestInfo.Model)); mappedModel != "" {
			upstreamModel = mappedModel
		}
		if upstreamModel != requestInfo.Model && gjson.ValidBytes(body) {
			body, err = sjson.SetBytes(body, "model", upstreamModel)
			if err != nil {
				return nil, fmt.Errorf("rewrite multimodal media account mapped model: %w", err)
			}
		}
	}
	if endpoint.RequiresRequestBody() && s.customModelCapabilities != nil {
		modality := "video"
		if endpoint.IsImageRequest() {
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
	if route.driver == nil && endpoint.RequiresRequestBody() && s.customModelCapabilities != nil {
		requestAdapter, configured, resolveErr := s.resolveCustomModelRequestAdapter(
			ctx,
			requestInfo.Model,
			upstreamModel,
		)
		if resolveErr != nil {
			return nil, resolveErr
		}
		if configured {
			clientEndpoint := multimodalMediaClientEndpointPath(endpoint)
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

	if route.driver != nil && endpoint.RequiresRequestBody() {
		body, err = encodeNativeMediaRequest(route.driver, endpoint, upstreamModel, body, originalBody, contentType, requestInfo, videoReq)
		if err != nil {
			return nil, err
		}
		if thirdPartyVideo {
			body, err = scopeVideoRequestID(c, account.ID, body)
			if err != nil {
				return nil, err
			}
		}
		contentType = "application/json"
	}
	token, _, err := s.InternalGetRequestCredential(ctx, c, account)
	if err != nil {
		return nil, err
	}
	var bodyReader io.Reader
	if endpoint.RequiresRequestBody() {
		bodyReader = bytes.NewReader(body)
	}
	upstreamCtx, releaseUpstreamCtx := detachUpstreamContext(ctx)
	defer releaseUpstreamCtx()
	method := http.MethodPost
	if endpoint.IsVideoLookupRequest() {
		method = http.MethodGet
	}
	if route.driver != nil {
		upstreamCtx = accounttransport.WithHTTPUpstreamRedirectsDisabled(upstreamCtx)
	}
	upstreamReq, err := http.NewRequestWithContext(upstreamCtx, method, targetURL, bodyReader)
	if err != nil {
		return nil, err
	}
	if route.driver != nil {
		path := upstreamReq.URL.Path
		if route.rawID != "" {
			path = strings.TrimSuffix(path, "/"+route.rawID) + "/{task_id}"
		}
		SetActualOpenAIUpstreamEndpoint(c, path)
	} else {
		ClearActualOpenAIUpstreamEndpoint(c)
	}
	upstreamReq.Header.Set("Authorization", "Bearer "+token)
	upstreamReq.Header.Set("Accept", "application/json")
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
	account.ApplyHeaderOverridesWithContext(ctx, upstreamReq.Header)

	upstreamStart := time.Now()
	resp, task, err := s.doMultimodalRequest(c, upstreamReq, account, route, endpoint, body)
	ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
	if err != nil {
		if thirdPartyVideo {
			return nil, err
		}
		if route.driver != nil && endpoint.IsGenerationRequest() {
			// A native task may already have been accepted. Its outcome is
			// unknown and the submission has no upstream idempotency key.
			return nil, fmt.Errorf("native media submission outcome unknown: %w", err)
		}
		return nil, s.handleOpenAIUpstreamTransportError(ctx, c, account, err, false)
	}
	defer func() { _ = resp.Body.Close() }()

	requestIDHeader := appsettings.FirstNonEmpty(resp.Header.Get("x-request-id"), resp.Header.Get("xai-request-id"))
	if route.driver != nil && endpoint.IsGenerationRequest() && (resp.StatusCode >= 500 || resp.StatusCode == http.StatusRequestTimeout) {
		ops.InternalSetOpsUpstreamError(c, resp.StatusCode, "native media submission outcome unknown", "")
		return nil, fmt.Errorf("native media submission outcome unknown (HTTP %d)", resp.StatusCode)
	}
	if route.driver != nil && resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, fmt.Errorf("unexpected native media redirect (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return s.handleMultimodalMediaErrorResponse(ctx, resp, c, account, requestIDHeader, upstreamModel)
	}

	responseContentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if route.driver != nil && !endpoint.IsImageRequest() && multimodalMediaIsEventStream(responseContentType) {
		return nil, fmt.Errorf("native media upstream returned an unexpected event stream")
	}
	var respBody, arkNativeUpstream []byte
	var imageSSEUsage *multimodalMediaUsageMetadata
	var firstTokenMs *int
	if route.driver != nil && endpoint.IsImageRequest() && multimodalMediaIsEventStream(responseContentType) {
		collector := NewMultimodalImageSSECollector()
		if err := ReadMultimodalSSEFrames(resp.Body, gatewayprotocol.ResolveUpstreamResponseReadLimit(s.cfg), collector.AddFrame); err != nil {
			return nil, err
		}
		if !collector.completed {
			return nil, fmt.Errorf("incomplete native image generation stream")
		}
		respBody, err = collector.Response()
		if err != nil {
			return nil, err
		}
	} else if endpoint.IsImageRequest() && multimodalMediaIsEventStream(responseContentType) {
		var usage multimodalMediaUsageMetadata
		respBody, usage, firstTokenMs, err = s.readMultimodalImageSSE(ctx, c, resp, requestInfo, clientWantsStream, startTime)
		if err != nil {
			if clientWantsStream && ops.IsResponseCommitted(c) {
				// Already delivered images still require settlement if a later read
				// fails. The handler must not fail over a committed stream.
				return multimodalMediaForwardResult(requestIDHeader, upstreamModel, requestInfo, usage, resp.Header, startTime, true, firstTokenMs), err
			}
			return nil, err
		}
		if clientWantsStream {
			return multimodalMediaForwardResult(requestIDHeader, upstreamModel, requestInfo, usage, resp.Header, startTime, true, firstTokenMs), nil
		} else {
			imageSSEUsage = &usage
			responseContentType = "application/json"
		}
	} else if !thirdPartyVideo {
		respBody, err = gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, func(c *gin.Context) {
			writeMultimodalMediaErrorResponse(c, http.StatusBadGateway, "upstream_error", "Upstream response too large")
		})
		if err != nil {
			return nil, err
		}
	}
	if route.driver != nil {
		// Prices, duration and usage are based on the client request even when
		// the native protocol moves the corresponding fields.
		if endpoint.IsImageRequest() {
			respBody, err = route.driver.DecodeImages(respBody, gjson.GetBytes(body, "response_format").String())
			if err != nil {
				return nil, err
			}
			responseContentType = "application/json"
		} else {
			if !thirdPartyVideo {
				arkNativeUpstream = respBody
				task, err = route.driver.DecodeTask(endpoint, respBody, route.rawID)
				if err != nil {
					return nil, err
				}
			}
			respBody, err = nativeVideoResponse(route.driver, account.ID, task, c)
			if err != nil {
				return nil, err
			}
			responseContentType = "application/json"
			if endpoint == mediaprotocol.VideoContent {
				return s.deliverNativeVideo(ctx, c, account, route.driver, requestID, task, respBody, startTime)
			}
		}
		body = originalBody
	}
	if endpoint.IsVideoGenerationRequest() || endpoint == mediaprotocol.VideoStatus {
		respBody = RenderMultimodalVideoResponse(endpoint, requestInfo, body, respBody)
	}
	if endpoint == mediaprotocol.VideoStatus && route.driver == nil {
		respBody = rewriteMultimodalVideoContentURLs(respBody, requestID, multimodalMediaContentProxyURL(c, requestID))
	}
	// 视频两段式计费必须在写回响应前完成：创建阶段绑定冻结记录并回显冻结金额，
	// 轮询阶段结算或释放，并把最终扣费金额一起返回给客户端。
	if endpoint.IsVideoGenerationRequest() || endpoint == mediaprotocol.VideoStatus {
		rendered, billingErr := s.applyMultimodalVideoBilling(ctx, c, account, endpoint, requestID, videoHold, respBody)
		if billingErr != nil {
			// 绑定或结算失败：不写回响应，交给 handler 返回错误并释放冻结。
			return nil, billingErr
		}
		respBody = rendered
	}
	if endpoint.IsVideoGenerationRequest() && videoHold == nil {
		if err := s.bindMultimodalVideoOwnerBeforeDelivery(ctx, c, account, respBody, route.driver != nil); err != nil {
			return nil, err
		}
	}
	if endpoint.IsImageRequest() {
		if gatewayprotocol.CountOpenAIResponseImageOutputsFromJSONBytes(respBody) <= 0 {
			ops.InternalSetOpsUpstreamError(c, http.StatusBadGateway, "multimodal upstream returned no image output", ops.TruncateString(string(respBody), 512))
			if route.driver != nil {
				return nil, fmt.Errorf("native media returned no image output")
			}
			return nil, &domain.UpstreamFailoverError{
				StatusCode:      http.StatusBadGateway,
				ResponseBody:    respBody,
				ResponseHeaders: resp.Header.Clone(),
			}
		}
	}
	usage := MultimodalMediaUsageFromResponse(endpoint, requestInfo, body, respBody)
	if videoReq.SeedanceModel != "" {
		usage.VideoDurationSeconds = videoReq.DurationSeconds
		usage.SeedanceModel, usage.VideoHasInput = videoReq.SeedanceModel, videoReq.VideoHasInput
	}
	if imageSSEUsage != nil {
		usage = *imageSSEUsage
	}
	// 图片最终计费档位由上游实际输出决定：必须在写回响应前确认该档位已配置价格，
	// 否则客户端会先拿到无法结算的图片，缺价错误只会在落账阶段写日志。
	if endpoint.IsImageRequest() {
		if priceErr := s.validateMultimodalImageSettlement(ctx, requestInfo.Model, gatewayprotocol.GetAPIKeyFromContext(c), usage); priceErr != nil {
			return nil, priceErr
		}
	}
	if arkNative {
		publicID := requestID
		if endpoint.IsVideoGenerationRequest() {
			publicID = grokupstream.ExtractGrokMediaVideoRequestID(respBody)
		}
		respBody, err = renderArkNativeTaskResponse(endpoint, publicID, arkNativeUpstream)
		if err != nil {
			return nil, err
		}
	}
	if clientWantsStream {
		if err := s.writeMediaJSONAsSSE(c, resp, respBody); err != nil {
			if !ops.IsResponseCommitted(c) {
				return nil, err
			}
			// The accepted task or generated image still needs settlement when
			// the client disconnects while receiving the final event.
			_ = c.Error(err)
		}
	} else {
		writeMultimodalMediaResponse(c, resp.StatusCode, responseContentType, respBody, resp.Header, s.responseHeaderFilter)
	}
	result := multimodalMediaForwardResult(requestIDHeader, upstreamModel, requestInfo, usage, resp.Header, startTime, clientWantsStream, firstTokenMs)
	result.ThirdPartyVideo = thirdPartyVideo
	return result, nil
}

func multimodalMediaForwardResult(requestID, upstreamModel string, requestInfo grokupstream.GrokMediaRequestInfo, usage multimodalMediaUsageMetadata, header http.Header, startTime time.Time, stream bool, firstTokenMs *int) *domain.OpenAIForwardResult {
	return &domain.OpenAIForwardResult{
		RequestID:              requestID,
		ResponseID:             usage.ResponseID,
		Usage:                  usage.Usage,
		Model:                  requestInfo.Model,
		BillingModel:           requestInfo.Model,
		UpstreamModel:          upstreamModel,
		ResponseHeaders:        header.Clone(),
		Duration:               time.Since(startTime),
		Stream:                 stream,
		FirstTokenMs:           firstTokenMs,
		ImageCount:             usage.ImageCount,
		ImageSize:              usage.ImageSize,
		ImageInputSize:         usage.ImageInputSize,
		ImageOutputSizes:       usage.ImageOutputSizes,
		ImageBillingSizeLocked: usage.ImageBillingSizeLocked,
		VideoCount:             usage.VideoCount,
		VideoResolution:        usage.VideoResolution,
		VideoDurationSeconds:   usage.VideoDurationSeconds,
		SeedanceModel:          usage.SeedanceModel,
		VideoHasInput:          usage.VideoHasInput,
	}
}

func (s *OpenAIGatewayService) forwardMultimodalMediaVideoContent(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	token, requestID string,
	startTime time.Time,
) (*domain.OpenAIForwardResult, error) {
	contentURL, err := buildMultimodalMediaURL(account, mediaprotocol.VideoContent, requestID)
	if err != nil {
		return nil, err
	}

	upstreamCtx, releaseUpstreamCtx := detachUpstreamContext(ctx)
	defer releaseUpstreamCtx()
	contentReq, err := http.NewRequestWithContext(
		accounttransport.WithHTTPUpstreamRedirectsDisabled(upstreamCtx),
		http.MethodGet,
		contentURL,
		nil,
	)
	if err != nil {
		return nil, err
	}
	contentReq.Header.Set("Accept", "*/*")
	if c != nil {
		if rangeHeader := strings.TrimSpace(c.GetHeader("Range")); rangeHeader != "" {
			contentReq.Header.Set("Range", rangeHeader)
		}
	}
	contentReq.Header.Set("Authorization", "Bearer "+token)
	account.ApplyHeaderOverridesWithContext(ctx, contentReq.Header)

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	upstreamStart := time.Now()
	contentResp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, contentReq, proxyURL, account)
	ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
	if err != nil {
		return nil, s.handleOpenAIUpstreamTransportError(ctx, c, account, err, false)
	}
	defer func() { _ = contentResp.Body.Close() }()
	contentRequestID := appsettings.FirstNonEmpty(contentResp.Header.Get("x-request-id"), contentResp.Header.Get("xai-request-id"))
	if contentResp.StatusCode >= 300 && contentResp.StatusCode < 400 {
		location := strings.TrimSpace(contentResp.Header.Get("Location"))
		if location == "" {
			return nil, fmt.Errorf("multimodal media content redirect is missing Location")
		}
		// 重定向同样会把内容交付给客户端，必须在放行前完成结算，否则只取片
		// 不轮询的客户端可以绕过计费白拿视频。
		if err := s.settleMultimodalVideoContentBalance(ctx, c, account, requestID); err != nil {
			return nil, err
		}
		gatewayprotocol.WriteOpenAIPassthroughResponseHeaders(c.Writer.Header(), contentResp.Header, s.responseHeaderFilter)
		c.Header("Location", location)
		c.Status(contentResp.StatusCode)
		ops.MarkResponseCommitted(c)
		return &domain.OpenAIForwardResult{
			RequestID:       contentRequestID,
			ResponseHeaders: contentResp.Header.Clone(),
			Duration:        time.Since(startTime),
		}, nil
	}
	if contentResp.StatusCode >= 400 && contentResp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		return s.handleMultimodalMediaErrorResponse(ctx, contentResp, c, account, contentRequestID, "")
	}
	if contentResp.StatusCode < 300 {
		// 内容真正交付前结算冻结；失败直接返回错误，不吐内容。
		if err := s.settleMultimodalVideoContentBalance(ctx, c, account, requestID); err != nil {
			return nil, err
		}
	}
	if err := writeMultimodalMediaContentResponse(c, contentResp); err != nil {
		return nil, err
	}
	return &domain.OpenAIForwardResult{
		RequestID:       contentRequestID,
		ResponseHeaders: contentResp.Header.Clone(),
		Duration:        time.Since(startTime),
	}, nil
}

// normalizeMultimodalVideoReferenceBody 把视频编辑/续写端点常用的
// video / video_url / videos 字段统一改写为上游 /v1/videos/generations
// 认识的 referenceVideos，避免参考视频在直通链路上丢失。
func NormalizeMultimodalVideoReferenceBody(endpoint mediaprotocol.Operation, body []byte) ([]byte, error) {
	if endpoint != mediaprotocol.VideoEdit && endpoint != mediaprotocol.VideoExtend {
		return body, nil
	}
	if !gjson.ValidBytes(body) {
		return body, nil
	}
	references := make([]string, 0, 1)
	var appendValue func(value gjson.Result)
	appendValue = func(value gjson.Result) {
		if !value.Exists() {
			return
		}
		if value.IsArray() {
			for _, item := range value.Array() {
				appendValue(item)
			}
			return
		}
		if value.Type == gjson.String {
			if trimmed := strings.TrimSpace(value.String()); trimmed != "" {
				references = append(references, trimmed)
			}
			return
		}
		if trimmed := grokupstream.GrokMediaJSONImageURL(value); trimmed != "" {
			references = append(references, trimmed)
		}
	}
	updated := body
	var err error
	if !gjson.GetBytes(body, "referenceVideos").Exists() {
		appendValue(gjson.GetBytes(body, "video_url"))
		appendValue(gjson.GetBytes(body, "video"))
		appendValue(gjson.GetBytes(body, "videos"))
		if len(references) == 0 {
			return body, nil
		}
		updated, err = sjson.SetBytes(body, "referenceVideos", references)
		if err != nil {
			return nil, fmt.Errorf("normalize multimodal video reference body: %w", err)
		}
	}
	for _, field := range []string{"video_url", "video", "videos"} {
		if !gjson.GetBytes(updated, field).Exists() {
			continue
		}
		if updated, err = sjson.DeleteBytes(updated, field); err != nil {
			return nil, fmt.Errorf("normalize multimodal video reference body: %w", err)
		}
	}
	return updated, nil
}

// Images use upstream SSE even when the client wants JSON. A streaming video
// client receives the same bound task acknowledgement as a JSON client.
func PrepareMultimodalRelayStream(endpoint mediaprotocol.Operation, body []byte, contentType string, clientStream bool) ([]byte, string, error) {
	upstreamStream := endpoint.IsImageRequest()
	if !upstreamStream && (!endpoint.IsVideoGenerationRequest() || !clientStream) {
		return body, contentType, nil
	}
	if gjson.ValidBytes(body) {
		if gjson.GetBytes(body, "stream").Bool() == upstreamStream {
			return body, contentType, nil
		}
		updated, err := sjson.SetBytes(body, "stream", upstreamStream)
		if err != nil {
			return body, contentType, err
		}
		return updated, contentType, nil
	}
	mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(contentType))
	if err != nil || !strings.EqualFold(mediaType, "multipart/form-data") {
		return body, contentType, nil
	}
	boundary := strings.TrimSpace(params["boundary"])
	if boundary == "" {
		return body, contentType, nil
	}
	rewritten, rewrittenType, err := appendMultipartFormField(body, boundary, "stream", strconv.FormatBool(upstreamStream))
	if err != nil {
		return body, contentType, nil
	}
	return rewritten, rewrittenType, nil
}

func appendMultipartFormField(body []byte, boundary, field, value string) ([]byte, string, error) {
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", err
		}
		if strings.EqualFold(part.FormName(), field) {
			continue
		}
		target, err := writer.CreatePart(part.Header)
		if err != nil {
			return nil, "", err
		}
		if _, err := io.Copy(target, part); err != nil {
			return nil, "", err
		}
	}
	if err := writer.WriteField(field, value); err != nil {
		return nil, "", err
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return buffer.Bytes(), writer.FormDataContentType(), nil
}

func multimodalMediaIsEventStream(contentType string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(contentType)), "text/event-stream")
}

type multimodalMediaUsageMetadata struct {
	ResponseID       string
	Usage            domain.OpenAIUsage
	ImageCount       int
	ImageSize        string
	ImageInputSize   string
	ImageOutputSizes []string
	// ImageBillingSizeLocked 表示图片计费档位锁定为请求档位，不允许落账时被上游尺寸覆盖。
	ImageBillingSizeLocked bool
	VideoCount             int
	VideoResolution        string
	VideoDurationSeconds   int
	SeedanceModel          string
	VideoHasInput          bool
}

func MultimodalMediaUsageFromResponse(
	endpoint mediaprotocol.Operation,
	requestInfo grokupstream.GrokMediaRequestInfo,
	requestBody []byte,
	responseBody []byte,
) multimodalMediaUsageMetadata {
	usage, _ := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(responseBody)
	meta := multimodalMediaUsageMetadata{Usage: usage}
	switch endpoint {
	case mediaprotocol.ImageGenerate, mediaprotocol.ImageEdit:
		meta.ImageCount = gatewayprotocol.CountOpenAIResponseImageOutputsFromJSONBytes(responseBody)
		// 提交上游前只按请求档位校验过价格：请求给出了可分类尺寸时锁定该档位，
		// 不允许落账时被上游输出尺寸改档；未指定尺寸时按上游实际输出计费。
		if tier, ok := domain.ClassifyImageBillingTier(requestInfo.Size); ok {
			meta.ImageSize = tier
			meta.ImageBillingSizeLocked = true
		}
		meta.ImageInputSize = requestInfo.Size
		meta.ImageOutputSizes = gatewayprotocol.CollectOpenAIResponseImageOutputSizesFromJSONBytes(responseBody)
	case mediaprotocol.VideoGenerate, mediaprotocol.VideoEdit,
		mediaprotocol.VideoExtend:
		meta.ResponseID = grokupstream.ExtractGrokMediaVideoRequestID(responseBody)
		meta.VideoCount = 1
		meta.VideoResolution = requestInfo.Resolution
		meta.VideoDurationSeconds = MultimodalVideoBillingDurationSeconds(requestInfo, requestBody)
		// Keep the legacy media-unit counter populated for existing usage displays.
		meta.ImageCount = 1
	}
	return meta
}

// MultimodalVideoBillingDurationSeconds 处理 duration=-1（仅 Seedance 可用）。
// 兼容中转保持 15 秒预留。原生方舟在选号后按实际版本确定上限。
func MultimodalVideoBillingDurationSeconds(requestInfo grokupstream.GrokMediaRequestInfo, requestBody []byte) int {
	if gjson.ValidBytes(requestBody) {
		if raw := gjson.GetBytes(requestBody, "duration"); raw.Exists() && raw.Int() < 0 {
			return domain.VideoBillingMaxDurationSeconds
		}
	}
	return requestInfo.DurationSeconds
}

func (s *OpenAIGatewayService) handleMultimodalMediaErrorResponse(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *domain.Account,
	requestIDHeader string,
	requestedModel string,
) (*domain.OpenAIForwardResult, error) {
	body := s.readUpstreamErrorBody(resp)
	s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, body, requestedModel)
	upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(body)))
	if upstreamMsg == "" {
		upstreamMsg = fmt.Sprintf("multimodal upstream returned status %d", resp.StatusCode)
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

	if status, errType, errMsg, matched := errorpolicy.ApplyErrorPassthroughRule(
		c,
		account.Platform,
		resp.StatusCode,
		body,
		http.StatusBadGateway,
		"upstream_error",
		"Upstream request failed",
	); matched {
		ops.MarkResponseCommitted(c)
		writeMultimodalMediaErrorResponse(c, status, errType, errMsg)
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
		writeMultimodalMediaErrorResponse(c, http.StatusInternalServerError, "upstream_error", "Upstream gateway error")
		return nil, fmt.Errorf("upstream error: %d (not in custom error codes) message=%s", resp.StatusCode, upstreamMsg)
	}

	kind := "http_error"
	if s.shouldFailoverOpenAIUpstreamResponse(resp.StatusCode, upstreamMsg, body) {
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
	writeMultimodalMediaErrorResponse(c, resp.StatusCode, multimodalMediaErrorType(resp.StatusCode), upstreamMsg)
	return nil, fmt.Errorf("upstream error: %d %s", resp.StatusCode, upstreamMsg)
}

func multimodalMediaErrorType(statusCode int) string {
	switch statusCode {
	case http.StatusBadRequest:
		return "invalid_request_error"
	case http.StatusNotFound:
		return "not_found_error"
	case http.StatusTooManyRequests:
		return "rate_limit_error"
	default:
		return "upstream_error"
	}
}

func writeMultimodalMediaErrorResponse(c *gin.Context, statusCode int, errType, message string) {
	if OpenAIImagesJSONKeepalivePresent(c) {
		writeOpenAIImagesUpstreamErrorResponse(c, &domain.OpenAIImagesUpstreamError{StatusCode: statusCode, ErrorType: errType, Message: message})
		return
	}
	if c == nil || c.Writer == nil || c.Writer.Written() {
		return
	}
	c.JSON(statusCode, gin.H{
		"error": gin.H{
			"type":    strings.TrimSpace(errType),
			"message": strings.TrimSpace(message),
		},
	})
}

func writeMultimodalMediaResponse(
	c *gin.Context,
	statusCode int,
	contentType string,
	body []byte,
	upstreamHeader http.Header,
	filter *responseheaders.CompiledHeaderFilter,
) {
	if c == nil {
		return
	}
	gatewayprotocol.WriteOpenAIPassthroughResponseHeaders(c.Writer.Header(), upstreamHeader, filter)
	contentType = strings.TrimSpace(contentType)
	if contentType == "" {
		contentType = "application/json"
	}
	// Gin's Data renderer preserves an existing Content-Type, including the
	// upstream SSE value copied above. Explicitly replace it after aggregation.
	c.Header("Content-Type", contentType)
	// 聚合后长度已变化，上游 Content-Length 必须丢弃。
	c.Writer.Header().Del("Content-Length")
	c.Data(statusCode, contentType, body)
}

func writeMultimodalMediaContentResponse(c *gin.Context, resp *http.Response) error {
	if c == nil || resp == nil || resp.Body == nil {
		return fmt.Errorf("multimodal media content response is incomplete")
	}
	for _, name := range []string{
		"Content-Type",
		"Content-Length",
		"Content-Range",
		"Accept-Ranges",
		"Content-Disposition",
	} {
		if value := strings.TrimSpace(resp.Header.Get(name)); value != "" {
			c.Header(name, value)
		}
	}
	if strings.TrimSpace(c.Writer.Header().Get("Content-Length")) == "" && resp.ContentLength >= 0 {
		c.Header("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}
	if strings.TrimSpace(c.Writer.Header().Get("Content-Type")) == "" {
		c.Header("Content-Type", "application/octet-stream")
	}
	c.Status(resp.StatusCode)
	ops.MarkResponseCommitted(c)
	_, err := io.Copy(c.Writer, resp.Body)
	return err
}

// renderMultimodalVideoResponse 把上游视频任务响应整理成稳定结构，
// 避免把上游私有字段直接暴露给客户端：
//   - id / task_id 统一为同一个任务标识（上游可能只给 job_id）；
//   - 补 object=video、progress、created_at，创建阶段再补 model / seconds / size；
//   - 删除 quoted_price_usd（上游自己的报价，与本地计费无关）、重复的 job_id；
//   - 删除全零 usage（上游在任务创建阶段尚未产生真实用量）。
func RenderMultimodalVideoResponse(
	endpoint mediaprotocol.Operation,
	requestInfo grokupstream.GrokMediaRequestInfo,
	requestBody []byte,
	responseBody []byte,
) []byte {
	if !gjson.ValidBytes(responseBody) {
		return responseBody
	}
	root := gjson.ParseBytes(responseBody)
	if !root.IsObject() {
		return responseBody
	}
	taskID := appsettings.FirstNonEmpty(
		strings.TrimSpace(root.Get("id").String()),
		strings.TrimSpace(root.Get("task_id").String()),
		strings.TrimSpace(root.Get("job_id").String()),
	)
	if taskID == "" {
		return responseBody
	}

	rendered := responseBody
	setField := func(path string, value any) {
		updated, err := sjson.SetBytes(rendered, path, value)
		if err == nil {
			rendered = updated
		}
	}
	deleteField := func(path string) {
		if !gjson.GetBytes(rendered, path).Exists() {
			return
		}
		updated, err := sjson.DeleteBytes(rendered, path)
		if err == nil {
			rendered = updated
		}
	}

	setField("id", taskID)
	setField("task_id", taskID)
	setField("object", "video")
	if !root.Get("created_at").Exists() {
		setField("created_at", time.Now().Unix())
	}
	if !root.Get("progress").Exists() {
		setField("progress", multimodalVideoProgressForStatus(root.Get("status").String()))
	}

	deleteField("quoted_price_usd")
	deleteField("job_id")
	if multimodalVideoUsageIsZero(root.Get("usage")) {
		deleteField("usage")
	}

	if endpoint.IsVideoGenerationRequest() {
		if !root.Get("model").Exists() && strings.TrimSpace(requestInfo.Model) != "" {
			setField("model", requestInfo.Model)
		}
		if !root.Get("seconds").Exists() {
			if seconds := multimodalVideoRequestedSeconds(requestBody); seconds > 0 {
				setField("seconds", seconds)
			}
		}
		if !root.Get("size").Exists() && strings.TrimSpace(requestInfo.Resolution) != "" {
			setField("size", requestInfo.Resolution)
		}
		return rendered
	}

	// 轮询阶段没有请求体，只能从上游响应里把等价字段改名到标准位置。
	if !root.Get("seconds").Exists() {
		if duration := root.Get("duration"); duration.Exists() && duration.Int() > 0 {
			setField("seconds", duration.Int())
		}
	}
	if !root.Get("size").Exists() {
		if size := strings.TrimSpace(root.Get("resolution").String()); size != "" {
			setField("size", size)
		}
	}
	return rendered
}

func multimodalVideoProgressForStatus(status string) int {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "done", "completed", "succeeded", "success":
		return 100
	default:
		return 0
	}
}

// multimodalVideoRequestedSeconds 只回显客户端显式请求的时长；
// duration=-1 表示按模型最长时长生成，实际值未知，因此不输出。
func multimodalVideoRequestedSeconds(requestBody []byte) int {
	if !gjson.ValidBytes(requestBody) {
		return 0
	}
	duration := gjson.GetBytes(requestBody, "duration")
	if !duration.Exists() || duration.Int() <= 0 {
		return 0
	}
	return int(duration.Int())
}

func multimodalVideoUsageIsZero(usage gjson.Result) bool {
	if !usage.Exists() || !usage.IsObject() {
		return false
	}
	zero := true
	usage.ForEach(func(_, item gjson.Result) bool {
		switch item.Type {
		case gjson.Number:
			if item.Float() != 0 {
				zero = false
				return false
			}
		case gjson.String:
			if strings.TrimSpace(item.String()) != "" {
				zero = false
				return false
			}
		case gjson.Null:
		default:
			// 嵌套结构或布尔值不参与零值判定，避免误删有效统计。
			zero = false
			return false
		}
		return true
	})
	return zero
}

// rewriteMultimodalVideoContentURLs 把上游自有的取片地址改写成本服务的代理地址，
// 避免把需要上游 API Key 的 URL 暴露给客户端。外部 CDN 地址保持原样。
func rewriteMultimodalVideoContentURLs(body []byte, requestID, proxyURL string) []byte {
	return grokupstream.RewriteGrokMediaVideoContentURLs(body, requestID, proxyURL)
}

func multimodalMediaContentProxyURL(c *gin.Context, requestID string) string {
	return grokupstream.GrokMediaContentProxyURL(c, requestID)
}
