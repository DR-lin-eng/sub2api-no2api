package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

var GrokUpstreamUserAgent = xai.CLIUserAgentForVersion(xai.CLIClientVersion)

type grokTeamRateLimitModelContextKey struct{}

func withGrokTeamRateLimitModel(ctx context.Context, model string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return ctx
	}
	return context.WithValue(ctx, grokTeamRateLimitModelContextKey{}, model)
}

func grokRequestedModelFromCtx(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	model, _ := ctx.Value(grokTeamRateLimitModelContextKey{}).(string)
	return strings.TrimSpace(model)
}

func isGrokHeavyTransientModel(model string) bool {
	model = strings.ToLower(xai.ResolveGrokTextResponsesModelID(model))
	return strings.Contains(model, "multi-agent")
}

func isGrokModelCapacityBurst(responseBody []byte) bool {
	low := strings.ToLower(strings.TrimSpace(string(responseBody)))
	return strings.Contains(low, "engine_overloaded") ||
		strings.Contains(low, "server_busy") ||
		strings.Contains(low, "too many concurrent") ||
		strings.Contains(low, "model capacity") ||
		strings.Contains(low, "capacity exceeded")
}

func (s *OpenAIGatewayService) blockGrokTransientModelCapacity(ctx context.Context, account *domain.Account, responseBody []byte) bool {
	model := grokRequestedModelFromCtx(ctx)
	if s == nil || account == nil || account.IsPoolMode() || !isGrokHeavyTransientModel(model) || !isGrokModelCapacityBurst(responseBody) {
		return false
	}
	decision := s.blockOpenAIAccountModelTransient(account, model, domain.GrokModelCapacityCooldown, time.Now())
	if decision.BlockUntil.IsZero() {
		return false
	}
	slog.Warn("grok_model_capacity_state",
		"account_id", account.ID,
		"model", openAIAccountModelTransientModel(model),
		"cooldown_ms", decision.Cooldown.Milliseconds(),
		"block_scope", "account_model",
	)
	return true
}

func (s *OpenAIGatewayService) forwardGrokResponses(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
	originalModel string,
	reqStream bool,
	startTime time.Time,
) (*domain.OpenAIForwardResult, error) {
	if account.Type != domain.AccountTypeOAuth && account.Type != domain.AccountTypeAPIKey {
		return nil, fmt.Errorf("grok account type %s is not supported by Responses forwarding", account.Type)
	}

	upstreamModel := account.GetMappedModel(originalModel)
	if strings.TrimSpace(upstreamModel) == "" {
		upstreamModel = domain.GrokDefaultResponsesModel
	}
	modelCtx := withGrokTeamRateLimitModel(ctx, upstreamModel)
	if domain.IsGrokImageGenerationModel(upstreamModel) {
		return nil, fmt.Errorf("model %s is an image model and is not available on the Responses endpoint; use /v1/images/generations instead", upstreamModel)
	}
	patchedBody, clientToolMapping, err := patchGrokResponsesBodyWithClientTools(body, upstreamModel)
	if err != nil {
		ops.InternalSetOpsUpstreamError(c, http.StatusBadRequest, err.Error(), "")
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
			"type": "invalid_request_error", "message": err.Error(), "param": "tools",
		}})
		return nil, err
	}
	setGrokResponsesClientToolMapping(c, clientToolMapping)
	// OpenAI /responses/compact is not a native xAI endpoint. Convert it into a
	// normal Grok Responses turn that asks for a structured summary, then map the
	// reply back to an OpenAI compaction item on the way out.
	compact := gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) || IsOpenAINativeCompactionV2(c) || HasCompactionTriggerInRequestInput(c, body)
	if compact {
		if reqStream && !openAICompactClientWantsStream(c) {
			MarkOpenAICompactClientStream(c)
			defer c.Set(openAICompactClientStreamKey, false)
			if s.cfg != nil {
				defer StartOpenAICompactSSEKeepalive(c, time.Duration(s.cfg.Gateway.StreamKeepaliveInterval)*time.Second)()
			}
		}
		patchedBody, err = buildGrokCompactRequestBody(patchedBody)
		if err != nil {
			return nil, err
		}
	}
	// Derive the identity from the request xAI will actually see. This makes
	// Codex Responses Lite additional_tools part of the stable tool prefix.
	cacheIdentity := ""
	if !compact {
		cacheIdentity = gatewayprotocol.ResolveGrokCacheIdentity(c, patchedBody, "", upstreamModel)
		mixedCacheIntent := inspectGrokFreeToolCacheIntent(patchedBody)
		patchedBody, err = applyGrokResponsesCacheIdentityWithIntent(patchedBody, hasGrokResponsesToolIntent(body), cacheIdentity, account.IsGrokOAuth())
		if err != nil {
			return nil, fmt.Errorf("apply grok prompt cache identity: %w", err)
		}
		// Free OAuth + client function tools: reuse Messages mixed-tools cache route
		// (append web_search/x_search so xAI does not force non-cacheable build-free).
		patchedBody, err = applyGrokFreeRequestToolCacheRouteWithIntent(c, patchedBody, mixedCacheIntent, account, cacheIdentity)
		if err != nil {
			return nil, fmt.Errorf("apply grok Free function-tool cache route: %w", err)
		}
	}
	token, _, err := s.InternalGetRequestCredential(modelCtx, c, account)
	if err != nil {
		return nil, err
	}

	upstreamCtx, releaseUpstreamCtx := detachUpstreamContext(modelCtx)
	defer releaseUpstreamCtx()

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	upstreamStart := time.Now()
	var resp *http.Response
	for attempt := 0; ; attempt++ {
		upstreamReq, buildErr := buildGrokResponsesRequest(upstreamCtx, c, account, patchedBody, token, cacheIdentity, s.cfg)
		if buildErr != nil {
			return nil, buildErr
		}

		resp, err = s.doAccountHTTPUpstream(upstreamReq, proxyURL, account)
		ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(upstreamStart).Milliseconds())
		if err != nil {
			return nil, s.handleOpenAIUpstreamTransportError(modelCtx, c, account, err, false)
		}

		// xAI can reject encrypted reasoning copied from a response produced under
		// another account or cache identity. Retry once with the same routing and
		// credential after removing only the rejected encrypted reasoning payload.
		if attempt > 0 || (resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusUnprocessableEntity) {
			break
		}
		respBody := s.readUpstreamErrorBody(resp)
		if resp.Body != nil {
			_ = resp.Body.Close()
		}
		replay, decode := grokReplayFailure(resp.StatusCode, respBody)
		if !replay || modelCtx.Err() != nil {
			resp.Body = io.NopCloser(bytes.NewReader(respBody))
			break
		}
		retryBody, changed, trimErr := prepareGrokReplayRetry(patchedBody, decode)
		if trimErr != nil {
			return nil, fmt.Errorf("prepare Grok invalid encrypted_content retry: %w", trimErr)
		}
		if !changed {
			resp.Body = io.NopCloser(bytes.NewReader(respBody))
			break
		}

		patchedBody = retryBody
		slog.Info("grok_replay_decode_retry", "account_id", account.ID, "cache_identity_present", cacheIdentity != "")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody := s.readUpstreamErrorBody(resp)
		resp.Body = io.NopCloser(bytes.NewReader(respBody))
		upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(upstreamerror.InternalExtractUpstreamErrorMessage(respBody))
		if upstreamMsg == "" {
			upstreamMsg = fmt.Sprintf("xAI upstream returned status %d", resp.StatusCode)
		}
		kind := "http_error"
		if s.shouldFailoverGrokUpstreamError(resp.StatusCode, respBody) {
			kind = "failover"
		}
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  appsettings.FirstNonEmpty(resp.Header.Get("x-request-id"), resp.Header.Get("xai-request-id")),
			Kind:               kind,
			Message:            upstreamMsg,
		})
		s.handleGrokAccountUpstreamError(modelCtx, account, resp.StatusCode, resp.Header, respBody)
		if s.shouldFailoverGrokUpstreamError(resp.StatusCode, respBody) {
			return nil, &domain.UpstreamFailoverError{
				StatusCode:             resp.StatusCode,
				ResponseBody:           respBody,
				ResponseHeaders:        resp.Header.Clone(),
				RetryableOnSameAccount: account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode),
			}
		}
		return s.HandleErrorResponse(modelCtx, resp, c, account, patchedBody, upstreamModel)
	}

	s.updateGrokUsageFromResponse(modelCtx, account, resp.Header, resp.StatusCode)

	var usage *domain.OpenAIUsage
	var firstTokenMs *int
	responseID := ""
	searchCount := 0
	if reqStream && !compact {
		maxLineSize := appbilling.DefaultMaxLineSize
		if s.cfg != nil && s.cfg.Gateway.MaxLineSize > 0 {
			maxLineSize = s.cfg.Gateway.MaxLineSize
		}
		resp.Body = newGrokResponsesBillingPingFilterBody(resp.Body, account, maxLineSize)
		if hasGrokResponsesClientToolMapping(clientToolMapping) {
			resp.Body = newGrokResponsesClientToolStreamBody(resp.Body, clientToolMapping, maxLineSize)
		}
		streamResult, err := s.handleStreamingResponse(ctx, resp, c, account, startTime, originalModel, upstreamModel)
		if err != nil {
			return nil, err
		}
		usage = streamResult.usage
		firstTokenMs = streamResult.firstTokenMs
		responseID = strings.TrimSpace(streamResult.responseID)
		searchCount = streamResult.searchCount
	} else {
		nonStreamResult, err := s.handleNonStreamingResponse(withGrokCompact(ctx, compact), resp, c, account, originalModel, upstreamModel)
		if err != nil {
			return nil, err
		}
		usage = nonStreamResult.usage
		responseID = strings.TrimSpace(nonStreamResult.responseID)
		searchCount = nonStreamResult.searchCount
	}

	if usage == nil {
		usage = &domain.OpenAIUsage{}
	}
	reasoningEffort := extractOpenAIReasoningEffortFromBody(patchedBody, originalModel)
	return &domain.OpenAIForwardResult{
		RequestID:                     appsettings.FirstNonEmpty(resp.Header.Get("x-request-id"), resp.Header.Get("xai-request-id")),
		ResponseID:                    responseID,
		Usage:                         *usage,
		Model:                         originalModel,
		UpstreamModel:                 upstreamModel,
		UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),
		ReasoningEffort:               reasoningEffort,
		Stream:                        reqStream,
		OpenAIWSMode:                  false,
		ResponseHeaders:               resp.Header.Clone(),
		Duration:                      time.Since(startTime),
		FirstTokenMs:                  firstTokenMs,
		SearchCount:                   searchCount,
	}, nil
}

func isGrokInvalidEncryptedContentResponse(status int, body []byte) bool {
	retry, _ := grokReplayFailure(status, body)
	return retry
}

// Keep the one existing attempt budget. An explicit history decoder error
// may also require removing empty reasoning items without an encrypted field.
func grokReplayFailure(status int, body []byte) (retry, decode bool) {
	if status != http.StatusBadRequest && status != http.StatusUnprocessableEntity {
		return false, false
	}
	if usage, ok := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(body); ok && openAIResponseHasReportedUsage(&usage) {
		return false, false
	}
	code := strings.ToLower(strings.TrimSpace(appsettings.FirstNonEmpty(gjson.GetBytes(body, "code").Str, gjson.GetBytes(body, "error.code").Str)))
	switch code {
	case "invalid_encrypted_content", "invalid_compaction", "compaction_decode_error":
		return true, false
	}
	for _, path := range []string{"error.message", "error.error", "error", "message", "detail"} {
		text := strings.ToLower(gjson.GetBytes(body, path).Str)
		if text == "" {
			continue
		}
		if (code == "" || code == "invalid-argument") && strings.Contains(text, "encrypted_content") && (strings.Contains(text, "decrypt") || (code != "" && strings.Contains(text, "unmodified"))) {
			return true, false
		}
		if (strings.Contains(text, "decode") || strings.Contains(text, "deserialize")) && (strings.Contains(text, "compaction") || strings.Contains(text, "summary") || strings.Contains(text, "encrypted_content") || strings.Contains(text, "response history")) {
			return true, true
		}
	}
	return false, false
}

// requestHasGrokEncryptedReasoning reports whether the outbound Responses body
// still carries reasoning.encrypted_content that can be stripped for retry.
func requestHasGrokEncryptedReasoning(body []byte) bool {
	input := gjson.GetBytes(body, "input")
	if !input.Exists() {
		return false
	}
	items := input.Array()
	if input.IsObject() {
		items = []gjson.Result{input}
	}
	for _, item := range items {
		if strings.TrimSpace(item.Get("type").String()) != "reasoning" {
			continue
		}
		enc := item.Get("encrypted_content")
		if enc.Exists() && enc.Type != gjson.Null && strings.TrimSpace(enc.String()) != "" {
			return true
		}
	}
	return false
}

type grokEncryptedContentStripRetriedKey struct{}

func markGrokEncryptedContentStripRetried(ctx context.Context) context.Context {
	return context.WithValue(ctx, grokEncryptedContentStripRetriedKey{}, true)
}

func grokEncryptedContentStripRetried(ctx context.Context) bool {
	v, _ := ctx.Value(grokEncryptedContentStripRetriedKey{}).(bool)
	return v
}

// stripAnthropicThinkingSignatures removes thinking.signature from Claude
// history so a different Grok OAuth account can accept multi-turn tool
// continuations after decrypt failures. Returns ok=false when nothing changed.
func stripAnthropicThinkingSignatures(body []byte) ([]byte, bool) {
	if len(body) == 0 || !bytes.Contains(body, []byte(`"signature"`)) {
		return body, false
	}
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		return body, false
	}
	messages, ok := req["messages"].([]any)
	if !ok || len(messages) == 0 {
		return body, false
	}
	changed := false
	for _, rawMsg := range messages {
		msg, ok := rawMsg.(map[string]any)
		if !ok {
			continue
		}
		content, ok := msg["content"].([]any)
		if !ok {
			continue
		}
		for _, rawBlock := range content {
			block, ok := rawBlock.(map[string]any)
			if !ok {
				continue
			}
			if typ, _ := block["type"].(string); typ != "thinking" {
				continue
			}
			if _, has := block["signature"]; has {
				delete(block, "signature")
				changed = true
			}
		}
	}
	if !changed {
		return body, false
	}
	out, err := json.Marshal(req)
	if err != nil {
		return body, false
	}
	return out, true
}

func prepareGrokReplayRetry(body []byte, decodeFailure bool) ([]byte, bool, error) {
	var requestBody map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&requestBody); err != nil {
		return nil, false, err
	}
	// A non-decoder error can only retry if opaque replay data exists.
	if !decodeFailure {
		encrypted := func(v any) bool {
			item, _ := v.(map[string]any)
			typ := strings.TrimSpace(gatewayprotocol.StringValue(item["type"]))
			_, has := item["encrypted_content"]
			return has && (typ == "reasoning" || gatewayprotocol.IsOpenAICompactionType(typ))
		}
		input := requestBody["input"]
		items, _ := input.([]any)
		if !encrypted(input) && !slices.ContainsFunc(items, encrypted) {
			return body, false, nil
		}
	}
	changed := trimOpenAIEncryptedReasoningItems(requestBody)
	if dropEmptyGrokReplayReasoning(requestBody) {
		changed = true
	}
	if !changed {
		return body, false, nil
	}

	retryBody, err := gatewayprotocol.MarshalOpenAIUpstreamJSON(requestBody)
	if err != nil {
		return nil, false, err
	}
	return retryBody, true, nil
}

func dropEmptyGrokReplayReasoning(requestBody map[string]any) bool {
	if requestBody == nil {
		return false
	}
	remove := func(raw any) bool {
		item, ok := raw.(map[string]any)
		if !ok || !strings.EqualFold(strings.TrimSpace(gatewayprotocol.StringValue(item["type"])), "reasoning") {
			return false
		}
		summary, _ := item["summary"].([]any)
		_, hasEncrypted := item["encrypted_content"]
		return !hasEncrypted && len(summary) == 0 && !grokReasoningItemHasContent(item["content"])
	}
	switch input := requestBody["input"].(type) {
	case []any:
		filtered := input[:0]
		changed := false
		for _, item := range input {
			if remove(item) {
				changed = true
				continue
			}
			filtered = append(filtered, item)
		}
		if changed {
			if len(filtered) == 0 {
				delete(requestBody, "input")
			} else {
				requestBody["input"] = filtered
			}
		}
		return changed
	case map[string]any:
		if remove(input) {
			delete(requestBody, "input")
			return true
		}
	}
	return false
}

func grokReasoningItemHasContent(content any) bool {
	switch value := content.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(value) != ""
	case []any:
		return len(value) > 0
	default:
		return true
	}
}

func patchGrokResponsesBodyWithClientTools(body []byte, upstreamModel string) ([]byte, apicompat.ResponsesClientToolMapping, error) {
	if !json.Valid(body) {
		return nil, apicompat.ResponsesClientToolMapping{}, fmt.Errorf("invalid json request body")
	}
	promoted, err := gatewayprotocol.SanitizeGrokResponsesInput(body)
	if err != nil {
		return nil, apicompat.ResponsesClientToolMapping{}, err
	}
	adapted, mapping, err := adaptGrokResponsesClientTools(promoted)
	if err != nil {
		return nil, apicompat.ResponsesClientToolMapping{}, err
	}
	patched, err := gatewayprotocol.PatchGrokResponsesBodyBase(adapted, upstreamModel)
	if err != nil {
		return nil, apicompat.ResponsesClientToolMapping{}, err
	}
	return patched, mapping, nil
}

func (s *OpenAIGatewayService) bridgeGrokComposerImageInputs(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	body []byte,
	token string,
) ([]byte, domain.OpenAIUsage, bool, error) {
	if !shouldBridgeGrokComposerImageInputs(body) {
		return body, domain.OpenAIUsage{}, false, nil
	}

	var reqBody map[string]any
	if err := json.Unmarshal(body, &reqBody); err != nil {
		return body, domain.OpenAIUsage{}, false, fmt.Errorf("parse grok composer image bridge request: %w", err)
	}

	imageURLs := collectGrokComposerImageURLs(reqBody)
	if len(imageURLs) == 0 {
		return body, domain.OpenAIUsage{}, false, nil
	}

	descriptions := make([]string, 0, len(imageURLs))
	var bridgeUsage domain.OpenAIUsage
	for index, imageURL := range imageURLs {
		description, usage, err := s.describeGrokComposerImage(ctx, c, account, token, imageURL, index+1)
		if err != nil {
			return body, bridgeUsage, false, err
		}
		descriptions = append(descriptions, description)
		addOpenAIUsage(&bridgeUsage, usage)
	}

	if !rewriteGrokComposerImagesAsText(reqBody, descriptions) {
		return body, bridgeUsage, false, nil
	}
	bridgedBody, err := gatewayprotocol.MarshalOpenAIUpstreamJSON(reqBody)
	if err != nil {
		return body, bridgeUsage, false, fmt.Errorf("serialize grok composer image bridge request: %w", err)
	}
	return bridgedBody, bridgeUsage, true, nil
}

func shouldBridgeGrokComposerImageInputs(body []byte) bool {
	if len(body) == 0 || !isGrokComposerModel(gjson.GetBytes(body, "model").String()) {
		return false
	}
	messages := gjson.GetBytes(body, "messages")
	if !messages.Exists() {
		return false
	}
	return gatewayprotocol.OpenAIJSONValueMayContainImageInput(messages)
}

func isGrokComposerModel(model string) bool {
	model = strings.TrimSpace(strings.ToLower(model))
	if model == "" {
		return false
	}
	if strings.Contains(model, "/") {
		parts := strings.Split(model, "/")
		model = strings.TrimSpace(parts[len(parts)-1])
	}
	return strings.Contains(model, "composer")
}

func collectGrokComposerImageURLs(reqBody map[string]any) []string {
	messages, ok := reqBody["messages"].([]any)
	if !ok {
		return nil
	}

	var imageURLs []string
	for _, msg := range messages {
		msgMap, ok := msg.(map[string]any)
		if !ok {
			continue
		}
		parts, ok := msgMap["content"].([]any)
		if !ok {
			continue
		}
		for _, part := range parts {
			if imageURL := grokComposerImageURLFromPart(part); imageURL != "" {
				imageURLs = append(imageURLs, imageURL)
			}
		}
	}
	return imageURLs
}

func grokComposerImageURLFromPart(part any) string {
	partMap, ok := part.(map[string]any)
	if !ok {
		return ""
	}
	if strings.TrimSpace(strings.ToLower(fmt.Sprint(partMap["type"]))) != "image_url" {
		return ""
	}
	switch imageURL := partMap["image_url"].(type) {
	case string:
		return normalizeGrokComposerImageURL(imageURL)
	case map[string]any:
		raw, _ := imageURL["url"].(string)
		return normalizeGrokComposerImageURL(raw)
	default:
		return ""
	}
}

func normalizeGrokComposerImageURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isEmptyBase64DataURI(trimmed) {
		return ""
	}
	return trimmed
}

func (s *OpenAIGatewayService) describeGrokComposerImage(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	token string,
	imageURL string,
	index int,
) (string, domain.OpenAIUsage, error) {
	modelCtx := withGrokTeamRateLimitModel(ctx, domain.GrokComposerImageBridgeVisionModel)
	body, err := buildGrokComposerImageDescriptionBody(imageURL, index)
	if err != nil {
		return "", domain.OpenAIUsage{}, err
	}

	upstreamCtx, releaseUpstreamCtx := detachUpstreamContext(modelCtx)
	// Image-description probes are auxiliary requests, not conversation turns.
	// Do not bind them to the caller's Grok prompt-cache identity.
	upstreamReq, err := buildGrokResponsesRequest(upstreamCtx, c, account, body, token, "", s.cfg)
	releaseUpstreamCtx()
	if err != nil {
		return "", domain.OpenAIUsage{}, fmt.Errorf("build grok composer image bridge request: %w", err)
	}

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	resp, err := s.doAccountHTTPUpstream(upstreamReq, proxyURL, account)
	if err != nil {
		return "", domain.OpenAIUsage{}, s.handleOpenAIUpstreamTransportError(modelCtx, c, account, err, false)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody := s.readUpstreamErrorBody(resp)
		upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(upstreamerror.InternalExtractUpstreamErrorMessage(respBody))
		if upstreamMsg == "" {
			upstreamMsg = fmt.Sprintf("xAI image bridge upstream returned status %d", resp.StatusCode)
		}
		kind := "http_error"
		if s.shouldFailoverGrokUpstreamError(resp.StatusCode, respBody) {
			kind = "failover"
		}
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform:           account.Platform,
			AccountID:          account.ID,
			AccountName:        account.Name,
			UpstreamStatusCode: resp.StatusCode,
			UpstreamRequestID:  appsettings.FirstNonEmpty(resp.Header.Get("x-request-id"), resp.Header.Get("xai-request-id")),
			Kind:               kind,
			Message:            upstreamMsg,
		})
		s.handleGrokAccountUpstreamError(modelCtx, account, resp.StatusCode, resp.Header, respBody)
		if s.shouldFailoverGrokUpstreamError(resp.StatusCode, respBody) {
			return "", domain.OpenAIUsage{}, &domain.UpstreamFailoverError{
				StatusCode:             resp.StatusCode,
				ResponseBody:           respBody,
				ResponseHeaders:        resp.Header.Clone(),
				RetryableOnSameAccount: account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode),
			}
		}
		return "", domain.OpenAIUsage{}, fmt.Errorf("grok composer image bridge upstream error: %s", upstreamMsg)
	}

	s.updateGrokUsageFromResponse(modelCtx, account, resp.Header, resp.StatusCode)
	respBody, err := gatewayprotocol.ReadUpstreamResponseBody(resp.Body, s.cfg, c, nil)
	if err != nil {
		return "", domain.OpenAIUsage{}, fmt.Errorf("read grok composer image bridge response: %w", err)
	}

	var parsed apicompat.ResponsesResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", domain.OpenAIUsage{}, fmt.Errorf("parse grok composer image bridge response: %w", err)
	}
	description := strings.TrimSpace(grokResponsesOutputText(&parsed))
	if description == "" {
		return "", CopyOpenAIUsageFromResponsesUsage(parsed.Usage), fmt.Errorf("grok composer image bridge returned empty description")
	}
	return description, CopyOpenAIUsageFromResponsesUsage(parsed.Usage), nil
}

func buildGrokComposerImageDescriptionBody(imageURL string, index int) ([]byte, error) {
	prompt := fmt.Sprintf("Describe image %d in concise, factual text for a downstream coding/composer model. Include visible text, UI elements, diagrams, errors, and spatial relationships. Do not mention that you are an image analysis bridge.", index)
	req := map[string]any{
		"model":             domain.GrokComposerImageBridgeVisionModel,
		"stream":            false,
		"store":             false,
		"max_output_tokens": domain.GrokComposerImageBridgeMaxOutputTokens,
		"input": []any{
			map[string]any{
				"type": "message",
				"role": "user",
				"content": []any{
					map[string]any{"type": "input_text", "text": prompt},
					map[string]any{"type": "input_image", "image_url": imageURL},
				},
			},
		},
	}
	return gatewayprotocol.MarshalOpenAIUpstreamJSON(req)
}

func grokResponsesOutputText(resp *apicompat.ResponsesResponse) string {
	if resp == nil {
		return ""
	}
	var parts []string
	for _, output := range resp.Output {
		for _, content := range output.Content {
			if content.Type == "output_text" || content.Type == "text" || content.Type == "input_text" {
				if text := strings.TrimSpace(content.Text); text != "" {
					parts = append(parts, text)
				}
			}
		}
	}
	return strings.Join(parts, "\n\n")
}

func rewriteGrokComposerImagesAsText(reqBody map[string]any, descriptions []string) bool {
	messages, ok := reqBody["messages"].([]any)
	if !ok {
		return false
	}

	imageIndex := 0
	changed := false
	for _, msg := range messages {
		msgMap, ok := msg.(map[string]any)
		if !ok {
			continue
		}
		parts, ok := msgMap["content"].([]any)
		if !ok {
			continue
		}
		var textParts []string
		messageChanged := false
		for _, part := range parts {
			if imageURL := grokComposerImageURLFromPart(part); imageURL != "" {
				if imageIndex < len(descriptions) {
					textParts = append(textParts, fmt.Sprintf("Image %d description: %s", imageIndex+1, strings.TrimSpace(descriptions[imageIndex])))
				}
				imageIndex++
				messageChanged = true
				continue
			}
			if text := grokComposerTextFromPart(part); text != "" {
				textParts = append(textParts, text)
			}
		}
		if messageChanged {
			msgMap["content"] = strings.Join(textParts, "\n\n")
			changed = true
		}
	}
	return changed
}

func grokComposerTextFromPart(part any) string {
	partMap, ok := part.(map[string]any)
	if !ok {
		return ""
	}
	partType := strings.TrimSpace(strings.ToLower(fmt.Sprint(partMap["type"])))
	switch partType {
	case "text", "input_text":
		text, _ := partMap["text"].(string)
		return strings.TrimSpace(text)
	default:
		return ""
	}
}

func addOpenAIUsage(dst *domain.OpenAIUsage, usage domain.OpenAIUsage) {
	if dst == nil {
		return
	}
	dst.InputTokens += usage.InputTokens
	dst.ImageInputTokens += usage.ImageInputTokens
	dst.OutputTokens += usage.OutputTokens
	dst.ReasoningTokens = apicompat.SumReasoningTokens(dst.ReasoningTokens, usage.ReasoningTokens)
	dst.CacheCreationInputTokens += usage.CacheCreationInputTokens
	dst.CacheReadInputTokens += usage.CacheReadInputTokens
	dst.ImageOutputTokens += usage.ImageOutputTokens
}

func buildGrokResponsesRequest(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, token, cacheIdentity string, cfg *config.Config) (*http.Request, error) {
	targetURL, err := grokupstream.BuildGrokResponsesURL(account, cfg)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if account.IsGrokOAuth() {
		grokupstream.ApplyGrokCLIHeaders(req.Header)
	}
	applyGrokCacheHeaders(req.Header, cacheIdentity)
	if c != nil {
		if v := c.GetHeader("OpenAI-Beta"); strings.TrimSpace(v) != "" {
			req.Header.Set("OpenAI-Beta", v)
		}
	}
	// 账号级请求头覆写最后应用，使配置值优先于上面的内置默认头；
	// 打到官方 CLI 网关时身份头仍由共享传输层最终强制。
	account.ApplyHeaderOverridesWithContext(ctx, req.Header)
	return req, nil
}

func (s *OpenAIGatewayService) updateGrokUsageSnapshot(ctx context.Context, account *domain.Account, snapshot *xai.QuotaSnapshot) {
	if s == nil || account == nil || account.ID <= 0 || snapshot == nil {
		return
	}
	accountID := account.ID
	now := time.Now()
	resetAt, hasActiveLimit := grokupstream.GrokRateLimitResetAtForAccount(account, snapshot, now)
	if hasActiveLimit {
		grokupstream.NormalizeGrokExhaustedWindowResets(snapshot, resetAt, now)
	}
	recovery := grokupstream.IsSuccessfulGrokRateLimitRecovery(account, snapshot)
	critical := snapshot.StatusCode == http.StatusTooManyRequests || hasActiveLimit || recovery
	if s.codexSnapshotThrottle != nil {
		allowed := s.codexSnapshotThrottle.Allow(accountID, now)
		if !critical && !allowed {
			return
		}
	}

	stateCtx := ctx
	if hasActiveLimit {
		var cancel context.CancelFunc
		stateCtx, cancel = gatewayprotocol.OpenAIAccountStateContext(ctx)
		defer cancel()
	}
	if s.accountRepo != nil {
		_ = s.accountRepo.UpdateExtra(stateCtx, accountID, map[string]any{
			domain.GrokQuotaSnapshotExtraKey: snapshot,
		})
	}
	// Pool-mode accounts retain the snapshot for observability while the
	// upstream pool remains responsible for account health and rotation.
	if hasActiveLimit && !account.IsPoolMode() {
		s.rateLimitGrok(stateCtx, account, resetAt)
	} else if recovery {
		grokupstream.ClearGrokRateLimitAfterRecovery(stateCtx, s.accountRepo, account)
	}
}

func (s *OpenAIGatewayService) updateGrokUsageFromResponse(ctx context.Context, account *domain.Account, headers http.Header, statusCode int) {
	snapshot := ParseGrokQuotaSnapshot(headers, statusCode, time.Now())
	if snapshot != nil {
		grokupstream.StampGrokQuotaSnapshotForPlan(account, snapshot, grokRequestedModelFromCtx(ctx))
		s.updateGrokUsageSnapshot(ctx, account, snapshot)
		return
	}
	// Successful responses are recovery evidence even when the upstream omits
	// optional quota headers. Do not replace an informative stored snapshot with
	// an empty one; only clear the exact observed cooldown generation.
	recoverySnapshot := &xai.QuotaSnapshot{StatusCode: statusCode}
	if grokupstream.IsSuccessfulGrokRateLimitRecovery(account, recoverySnapshot) {
		grokupstream.ClearGrokRateLimitAfterRecovery(ctx, s.accountRepo, account)
	}
}

func ParseGrokQuotaSnapshot(headers http.Header, statusCode int, now time.Time) *xai.QuotaSnapshot {
	snapshot := xai.ParseQuotaHeaders(headers, statusCode)
	if snapshot == nil && statusCode == http.StatusTooManyRequests {
		return &xai.QuotaSnapshot{
			StatusCode: statusCode,
			UpdatedAt:  now.UTC().Format(time.RFC3339),
		}
	}
	return snapshot
}

func (s *OpenAIGatewayService) rateLimitGrok(ctx context.Context, account *domain.Account, resetAt time.Time) {
	if s == nil || account == nil {
		return
	}
	resetAt = gatewayprotocol.NormalizeGrokRateLimitResetAt(account, resetAt, time.Now())

	runtimeUntil := resetAt
	if account.TempUnschedulableUntil != nil && account.TempUnschedulableUntil.After(runtimeUntil) {
		runtimeUntil = *account.TempUnschedulableUntil
	}
	s.BlockAccountScheduling(account, runtimeUntil, "429")
	grokupstream.PersistGrokRateLimit(ctx, s.accountRepo, account, resetAt)
}

func (s *OpenAIGatewayService) handleGrokAccountUpstreamError(ctx context.Context, account *domain.Account, statusCode int, headers http.Header, responseBody []byte) {
	if s == nil || account == nil {
		return
	}
	if s.rateLimitService != nil && gatewayOptionalRateLimitService(s.rateLimitService).TryAutoDeleteOAuthAccountOnAuthError(ctx, account, statusCode, responseBody) {
		return
	}
	if grokupstream.IsGrokContentPolicyRejection(statusCode, responseBody) {
		return
	}
	if s.autoDisableOnUpstreamInsufficientBalance(ctx, account, statusCode, responseBody) {
		return
	}
	now := time.Now()
	snapshot := ParseGrokQuotaSnapshot(headers, statusCode, now)
	grokupstream.StampGrokQuotaSnapshotForPlan(account, snapshot, grokRequestedModelFromCtx(ctx))
	s.updateGrokUsageSnapshot(ctx, account, snapshot)
	if s.blockGrokTransientModelCapacity(ctx, account, responseBody) {
		return
	}
	if statusCode == http.StatusForbidden && s.applyGrokForbiddenPolicy(ctx, account, responseBody) {
		return
	}
	if account.IsPoolMode() {
		slog.Info("grok_pool_mode_error_state_skipped", "account_id", account.ID, "status_code", statusCode)
		return
	}
	switch statusCode {
	case http.StatusUnauthorized:
		s.tempUnscheduleGrok(ctx, account, 10*time.Minute, "grok credentials unauthorized")
	case http.StatusPaymentRequired:
		s.tempUnscheduleGrok(ctx, account, grokupstream.GrokPaymentRequiredCooldown, grokupstream.GrokPaymentRequiredReason)
	case http.StatusForbidden:
		s.tempUnscheduleGrok(ctx, account, 30*time.Minute, "grok access or entitlement denied")
	case http.StatusTooManyRequests:
		// updateGrokUsageSnapshot installs rate-limit state for non-pool accounts.
	default:
		if statusCode >= 500 {
			s.tempUnscheduleGrok(ctx, account, 2*time.Minute, "grok upstream temporary error")
		}
	}
	_ = responseBody
}

func (s *OpenAIGatewayService) tempUnscheduleGrok(ctx context.Context, account *domain.Account, cooldown time.Duration, reason string) {
	if s == nil || account == nil {
		return
	}
	if !appscheduler.GlobalTempUnschedulableEnabled(ctx, s.settingService) {
		return
	}
	until := time.Now().Add(cooldown)
	if account.TempUnschedulableUntil != nil && account.TempUnschedulableUntil.After(until) {
		until = *account.TempUnschedulableUntil
	}
	s.BlockAccountScheduling(account, until, "grok_temp_unschedulable")
	if s.accountRepo != nil {
		stateCtx, cancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
		defer cancel()
		_ = s.accountRepo.SetTempUnschedulable(stateCtx, account.ID, until, reason)
	}
}
