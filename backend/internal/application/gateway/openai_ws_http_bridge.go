package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaitiming"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func (s *OpenAIGatewayService) openAIWSHTTPBridgeEnabled() bool {
	return s != nil && s.cfg != nil && s.cfg.Gateway.OpenAIWS.HTTPBridgeEnabled
}

func (s *OpenAIGatewayService) openAIWSHTTPBridgeThresholdBytes() int64 {
	if s == nil || s.cfg == nil {
		return openaiws.OpenAIWSHTTPBridgeThresholdBytesDefault
	}
	if s.cfg.Gateway.OpenAIWS.WSMaxRequestBytes > 0 {
		return s.cfg.Gateway.OpenAIWS.WSMaxRequestBytes
	}
	if s.cfg.Gateway.OpenAIWS.HTTPBridgeThresholdBytes <= 0 {
		return openaiws.OpenAIWSHTTPBridgeThresholdBytesDefault
	}
	return s.cfg.Gateway.OpenAIWS.HTTPBridgeThresholdBytes
}

// openAIWSHTTPBridgeThresholdBytesForAccount resolves the outbound request
// budget. OAuth uses the official fixed 128 MiB budget. API-key accounts may
// use the operator-configured Cloudflare-safe budget.
func (s *OpenAIGatewayService) openAIWSHTTPBridgeThresholdBytesForAccount(account *domain.Account) int64 {
	threshold, _ := s.openAIWSHTTPBridgeThreshold(account)
	return threshold
}

// openAIWSHTTPBridgeLocalThresholdBytesForAccount is the node-local budget
// before any upstream-announced handshake limit is considered.
func (s *OpenAIGatewayService) openAIWSHTTPBridgeLocalThresholdBytesForAccount(account *domain.Account) int64 {
	if account != nil && account.IsOpenAIOAuth() {
		return openaiws.OpenAIWSOAuthRequestBudgetBytes
	}
	if s == nil {
		return openaiws.OpenAIWSHTTPBridgeThresholdBytesDefault
	}
	if account != nil && account.IsOpenAIApiKey() && s.cfg != nil {
		if configured := s.cfg.Gateway.OpenAIWS.APIKeyWSMaxRequestBytes; configured > 0 {
			return configured
		}
		if legacy := s.cfg.Gateway.OpenAIWS.WSMaxRequestBytes; legacy > 0 {
			return legacy
		}
	}
	return s.openAIWSHTTPBridgeThresholdBytes()
}

func (s *OpenAIGatewayService) shouldBridgeOpenAIWSHTTP(account *domain.Account, payload []byte, previousResponseID string) bool {
	if account != nil && account.Platform == domain.PlatformGrok {
		return true
	}
	if strings.TrimSpace(previousResponseID) != "" {
		return false
	}
	return s.shouldRouteOpenAIWSHTTPPayloadForAccount(account, payload) && openaiws.OpenAIWSHTTPFullInputBody(payload)
}

func (s *OpenAIGatewayService) shouldBridgeOpenAIWSPassthroughFirstMessage(account *domain.Account, payload []byte) bool {
	if account != nil && account.Platform == domain.PlatformGrok {
		return true
	}
	if !s.shouldRouteOpenAIWSHTTPPayloadForAccount(account, payload) {
		return false
	}
	if !json.Valid(payload) {
		return false
	}

	i := openaiws.SkipOpenAIWSJSONSpace(payload, 0)
	if i >= len(payload) || payload[i] != '{' {
		return false
	}
	i++
	eventType := "response.create"
	previousResponseID := ""
	typeSeen, previousResponseIDSeen := false, false
	for {
		i = openaiws.SkipOpenAIWSJSONSpace(payload, i)
		if i >= len(payload) || payload[i] == '}' {
			break
		}
		keyStart := i
		keyEnd := openaiws.ScanOpenAIWSJSONString(payload, keyStart)
		i = openaiws.SkipOpenAIWSJSONSpace(payload, keyEnd)
		if i >= len(payload) || payload[i] != ':' {
			return false
		}
		i = openaiws.SkipOpenAIWSJSONSpace(payload, i+1)
		valueStart := i
		i = openaiws.SkipOpenAIWSJSONValue(payload, i)

		key := ""
		if keyEnd-keyStart <= 128 {
			_ = json.Unmarshal(payload[keyStart:keyEnd], &key)
		}
		switch key {
		case "type":
			if typeSeen {
				return false
			}
			typeSeen = true
			var value *string
			if err := json.Unmarshal(payload[valueStart:i], &value); err != nil {
				return false
			}
			if value == nil || strings.TrimSpace(*value) == "" {
				eventType = "response.create"
			} else {
				eventType = strings.TrimSpace(*value)
			}
		case "previous_response_id":
			if previousResponseIDSeen {
				return false
			}
			previousResponseIDSeen = true
			var value *string
			if err := json.Unmarshal(payload[valueStart:i], &value); err != nil {
				return false
			}
			if value != nil {
				previousResponseID = strings.TrimSpace(*value)
			}
		}
		i = openaiws.SkipOpenAIWSJSONSpace(payload, i)
		if i < len(payload) && payload[i] == ',' {
			i++
		}
	}
	return eventType == "response.create" && previousResponseID == "" && openaiws.OpenAIWSHTTPFullInputBody(payload)
}

type openAIWSToolCallReplayCollector struct {
	items        []json.RawMessage
	seen         map[string]struct{}
	allItems     []json.RawMessage
	allSeen      map[string]int
	allBytes     int
	allTruncated bool
	allOnly      bool // Reuse ordered history for video, persistent turns and full retries.
	budget       *openAIWSBridgeHistoryBudget
	disabled     bool
	toolOverflow bool
}

func (c *openAIWSToolCallReplayCollector) AddEvent(eventType string, message []byte) {
	if c.disabled || c.toolOverflow {
		return
	}
	view := gatewayprotocol.RequestJSONReadOnlyString(message)
	switch strings.TrimSpace(eventType) {
	case "response.output_item.done":
		item := gjson.Get(view, "item")
		c.addAllItem(item)
		c.addItem(item)
	case "response.completed", "response.done":
		output := gjson.Get(view, "response.output")
		if !output.IsArray() {
			return
		}
		hadItems := len(c.allItems) != 0
		output.ForEach(func(_, item gjson.Result) bool {
			c.addAllItem(item)
			c.addItem(item)
			return !c.toolOverflow
		})
		// Restore the terminal snapshot order only when it covers every
		// collected item. Keep item.done data missing from sparse terminals.
		if hadItems && !c.allTruncated && len(c.allItems) > 1 && output.Get("#").Int() == int64(len(c.allItems)) {
			ordered := make([]json.RawMessage, 0, len(c.allItems))
			used := make([]bool, len(c.allItems))
			output.ForEach(func(_, item gjson.Result) bool {
				key := openAIWSReplayItemKey(item)
				index, ok := c.allSeen[key]
				if !ok || used[index] {
					return false
				}
				used[index] = true
				ordered = append(ordered, c.allItems[index])
				return true
			})
			if len(ordered) == len(c.allItems) {
				c.allItems = ordered
				for i, item := range ordered {
					c.allSeen[openAIWSReplayItemKey(gjson.ParseBytes(item))] = i
				}
			}
		}
	}
}

func (c *openAIWSToolCallReplayCollector) Items() []json.RawMessage {
	if c.allOnly {
		return c.AllItems()
	}
	return slices.Clone(c.items)
}

// ReplayComplete reports whether Items holds every output item of the turn,
// i.e. nothing was filtered out, truncated, or skipped.
func (c *openAIWSToolCallReplayCollector) ReplayComplete() bool {
	return c != nil && !c.disabled && !c.toolOverflow && !c.allTruncated && (c.allOnly || len(c.allItems) == len(c.items))
}

func (c *openAIWSToolCallReplayCollector) AllItems() []json.RawMessage {
	if c == nil || c.allTruncated {
		return nil
	}
	return slices.Clone(c.allItems)
}

func openAIWSReplayItemKey(item gjson.Result) string {
	if id := strings.TrimSpace(item.Get("id").Str); id != "" {
		return id
	}
	if call := strings.TrimSpace(item.Get("call_id").Str); call != "" {
		// A hosted video call and its result can share a call_id and omit id.
		if kind := item.Get("type").Str; openaivideo.IsCallItem(kind) {
			return kind + ":" + call
		}
		return call
	}
	return strings.TrimSpace(item.Raw)
}

func (c *openAIWSToolCallReplayCollector) addAllItem(item gjson.Result) {
	if !item.Exists() || item.Type != gjson.JSON {
		return
	}
	raw := strings.TrimSpace(item.Raw)
	kind := strings.TrimSpace(item.Get("type").Str)
	if raw == "" || !strings.HasPrefix(raw, "{") || kind == "" {
		return
	}
	if openaivideo.IsCallItem(kind) {
		// The response may carry encrypted reasoning before the call. Switch
		// to the already bounded, ordered snapshot instead of copying it.
		c.allOnly = true
	}
	if c.allTruncated {
		return
	}
	key := openAIWSReplayItemKey(item)
	if _, ok := c.allSeen[key]; ok {
		return
	}
	if kind == "video_read_call" && item.Get("execution").Type == gjson.Null &&
		item.Get("video_id").Str != "" && item.Get("file_id").Str == "" && len(raw) <= openaiws.OpenAIWSAccountFailoverReplayMaxBytes-c.allBytes {
		// Only the replay input needs execution. Leave downstream bytes intact.
		if updated, err := sjson.Set(raw, "execution", "client"); err == nil {
			raw = updated
		}
	}
	if len(c.allItems) >= openaiws.OpenAIWSAccountFailoverReplayMaxItems || c.allBytes+len(raw) > openaiws.OpenAIWSAccountFailoverReplayMaxBytes ||
		(c.budget != nil && !c.budget.reserve(int64(len(raw)+len(key)+openAIWSBridgeHistoryItemOverhead))) {
		c.allTruncated = true
		c.allItems, c.allSeen = nil, nil
		return
	}
	if c.allSeen == nil {
		c.allSeen = make(map[string]int)
	}
	c.allSeen[strings.Clone(key)] = len(c.allItems)
	c.allItems = append(c.allItems, json.RawMessage(raw))
	c.allBytes += len(raw)
}

func (c *openAIWSToolCallReplayCollector) addItem(item gjson.Result) {
	if c.allOnly || !item.Exists() || item.Type != gjson.JSON {
		return
	}
	raw := strings.TrimSpace(item.Raw)
	if raw == "" || !strings.HasPrefix(raw, "{") {
		return
	}
	if !gatewayprotocol.IsCodexToolCallContextItemType(item.Get("type").String()) {
		return
	}
	key := strings.TrimSpace(item.Get("id").String())
	if key == "" {
		key = strings.TrimSpace(item.Get("call_id").String())
	}
	if key == "" {
		key = raw
	}
	if _, ok := c.seen[key]; ok {
		return
	}
	if c.budget != nil && !c.budget.reserve(int64(len(raw)+len(key)+openAIWSBridgeHistoryItemOverhead)) {
		c.toolOverflow = true
		c.items, c.seen = nil, nil
		return
	}
	if c.seen == nil {
		c.seen = make(map[string]struct{})
	}
	c.seen[strings.Clone(key)] = struct{}{}
	c.items = append(c.items, json.RawMessage(raw))
}

func (s *OpenAIGatewayService) proxyOpenAIWSHTTPBridgeTurn(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	token string,
	payload []byte,
	payloadBytes int,
	originalModel string,
	imageBillingModel string,
	imageSizeTier string,
	imageInputSize string,
	grokCacheIdentity string,
	turn int,
	writeClientMessage func([]byte) error,
) (*domain.OpenAIForwardResult, error) {
	fingerprintIDs := resolveCodexFingerprintIDsFromGinContext(account, c)
	if turn > 1 {
		fingerprintIDs = nextCodexFingerprintTurn(fingerprintIDs)
	}
	return s.proxyOpenAIWSHTTPBridgeTurnWithFingerprint(
		ctx, c, account, token, payload, payloadBytes, originalModel,
		imageBillingModel, imageSizeTier, imageInputSize, grokCacheIdentity, turn,
		fingerprintIDs, nil, writeClientMessage,
	)
}

func (s *OpenAIGatewayService) proxyOpenAIWSHTTPBridgeTurnWithFingerprint(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	token string,
	payload []byte,
	payloadBytes int,
	originalModel string,
	imageBillingModel string,
	imageSizeTier string,
	imageInputSize string,
	grokCacheIdentity string,
	turn int,
	fingerprintIDs *codexFingerprintIDs,
	replayCollector *openAIWSToolCallReplayCollector,
	writeClientMessage func([]byte) error,
) (*domain.OpenAIForwardResult, error) {
	if s == nil {
		return nil, errors.New("service is nil")
	}
	if s.httpUpstream == nil {
		return nil, errors.New("openai http upstream is nil")
	}
	if account == nil {
		return nil, errors.New("account is nil")
	}
	if writeClientMessage == nil {
		return nil, errors.New("client websocket writer is nil")
	}
	visibleOutputTTFT := s.useOpenAIVisibleOutputTTFT(ctx)
	responseModelObserver := &gatewayprotocol.UpstreamResponseModelObserver{}
	timingCollector := &openaitiming.Collector{}

	body, err := openaiws.PrepareOpenAIWSHTTPBridgeBody(payload)
	if err != nil {
		return nil, fmt.Errorf("prepare http bridge body: %w", err)
	}
	if account.IsOpenAI() {
		body = CleanVideoReplayInput(body)
	}
	if account.Platform != domain.PlatformGrok && isOpenAIResponsesLiteWebSocketPayload(payload) {
		liteBody, liteChanged, liteErr := normalizeOpenAIResponsesLitePayloadForAccount(body, account)
		if liteErr != nil {
			return nil, fmt.Errorf("normalize responses Lite payload: %w", liteErr)
		}
		if liteChanged {
			body = liteBody
		}
	}

	if account.IsOpenAIOAuth() && !account.IsOpenAISIWC() {
		body, _, err = normalizeCodexAdditionalToolsIDsBody(body)
		if err != nil {
			return nil, fmt.Errorf("normalize HTTP bridge additional_tools IDs: %w", err)
		}
	}
	modelCtx := withOpenAIOAuthGatewayTurnKey(ctx, turn)
	if account.Platform == domain.PlatformGrok {
		modelCtx = withGrokTeamRateLimitModel(ctx, openaiws.ResolveGrokWSUpstreamModel(account, body, originalModel))
	}
	upstreamCtx, releaseUpstreamCtx := detachOpenAIUpstreamContext(modelCtx, account)
	var upstreamReq *http.Request
	if account.Platform == domain.PlatformGrok {
		upstreamModel := openaiws.ResolveGrokWSUpstreamModel(account, body, originalModel)
		grokIntentSourceBody := body
		body, err = gatewayprotocol.PatchGrokResponsesBody(body, upstreamModel)
		if err != nil {
			releaseUpstreamCtx()
			return nil, err
		}
		grokMixedCacheIntent := inspectGrokFreeToolCacheIntent(body)
		body, err = applyGrokResponsesCacheIdentityWithIntent(body, hasGrokResponsesToolIntent(grokIntentSourceBody), grokCacheIdentity, account.IsGrokOAuth())
		if err != nil {
			releaseUpstreamCtx()
			return nil, fmt.Errorf("apply grok prompt cache identity: %w", err)
		}
		body, err = applyGrokFreeRequestToolCacheRouteWithIntent(c, body, grokMixedCacheIntent, account, grokCacheIdentity)
		if err != nil {
			releaseUpstreamCtx()
			return nil, fmt.Errorf("apply grok Free function-tool cache route: %w", err)
		}
		upstreamReq, err = buildGrokResponsesRequest(upstreamCtx, c, account, body, token, grokCacheIdentity, s.cfg)
	} else {
		upstreamReq, err = s.buildUpstreamRequestOpenAIPassthroughWithFingerprint(upstreamCtx, c, account, body, token, fingerprintIDs)
	}
	releaseUpstreamCtx()
	if err != nil {
		return nil, err
	}
	if account.Platform != domain.PlatformGrok && isOpenAIResponsesLiteWebSocketPayload(payload) {
		upstreamReq.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")
	}
	// The passthrough builder already stripped the mapped Lite body marker.
	stripMappedGPT55LiteHeader(upstreamReq, account, body)

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	if c != nil {
		c.Set("openai_passthrough", true)
		c.Set("openai_ws_http_bridge", true)
	}

	turnStart := time.Now()
	resp, err := s.doAccountHTTPUpstream(upstreamReq, proxyURL, account)
	if err != nil {
		if limited := openAIOAuthGatewayRateLimitFailover(err); limited != nil {
			return nil, limited
		}
		if turn == 1 {
			return nil, s.handleOpenAIUpstreamTransportError(modelCtx, c, account, err, true)
		}
		safeErr := upstreamerror.SanitizeUpstreamErrorMessage(err.Error())
		_ = writeClientMessage(openaiws.BuildOpenAIWSHTTPBridgeErrorEvent(http.StatusBadGateway, gatewayprotocol.OpenAIGenericUpstreamFailureClientMessage))
		return nil, fmt.Errorf("upstream http bridge request failed: %s", safeErr)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, openaiws.OpenAIWSHTTPBridgeErrorBodyLimitBytes))
		if denied := openAIWorkspaceIPFailure(account, resp.StatusCode, resp.Header, respBody); denied != nil {
			return nil, denied
		}
		markOpenAICyberPolicyEvent(c, respBody, resp.StatusCode, nil)
		if resp.StatusCode >= 500 && openAIToolResultRetryAllowed(c, account) && openAIToolResultTransientFailure(respBody) &&
			openAICompleteToolResultRequest(body) {
			return nil, s.toolResultFailover(ctx, c, account, resp.Header, respBody, originalModel)
		}
		upstreamMsg := upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(respBody)))
		if upstreamMsg == "" {
			upstreamMsg = http.StatusText(resp.StatusCode)
		}
		shouldFailover := s.shouldFailoverOpenAIUpstreamResponse(resp.StatusCode, upstreamMsg, respBody)
		if account.Platform == domain.PlatformGrok {
			shouldFailover = s.shouldFailoverGrokUpstreamError(resp.StatusCode, respBody)
			s.handleGrokAccountUpstreamError(modelCtx, account, resp.StatusCode, resp.Header, respBody)
			if shouldFailover && (turn == 1 || resp.StatusCode == http.StatusTooManyRequests) {
				return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(resp.StatusCode, resp.Header, respBody, upstreamMsg, false)
			}
		} else if shouldFailover && (turn == 1 || resp.StatusCode == http.StatusTooManyRequests || gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(respBody)) {
			return nil, s.handleFailoverErrorResponsePassthrough(ctx, resp, c, account, body, respBody)
		}
		if account.Platform != domain.PlatformGrok && (shouldFailover || gatewayprotocol.ShouldCooldownOpenAITransientUpstreamError(resp.StatusCode, respBody)) {
			canonicalModel := canonicalOpenAIAccountSchedulingModel(account, originalModel)
			s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, respBody, canonicalModel)
		}
		clientMessage := upstreamMsg
		if IsOpenAIGenericUpstreamFailureBody(respBody) {
			clientMessage = gatewayprotocol.OpenAIGenericUpstreamFailureClientMessage
		}
		_ = writeClientMessage(openaiws.BuildOpenAIWSHTTPBridgeErrorEvent(resp.StatusCode, clientMessage))
		return nil, fmt.Errorf("upstream http bridge error: status=%d message=%s", resp.StatusCode, upstreamMsg)
	}
	switch account.Platform {
	case domain.PlatformGrok:
		s.updateGrokUsageFromResponse(modelCtx, account, resp.Header, resp.StatusCode)
	case domain.PlatformOpenAI:
		s.adaptOpenAIHTTP200JSONError(resp, !isEventStreamResponse(resp.Header) && openAIToolResultTurn(body))
	}

	responseID := ""
	usage := domain.OpenAIUsage{}
	imageCounter := gatewayprotocol.NewOpenAIImageOutputCounter()
	var firstTokenMs *int
	var localFirstEventTTFTMs *int
	reqStream := openaiws.OpenAIWSPayloadBoolFromRaw(body, "stream", true)
	eventCount := 0
	tokenEventCount := 0
	terminalEventCount := 0
	if replayCollector == nil {
		replayCollector = &openAIWSToolCallReplayCollector{}
	}
	firstEventType := ""
	lastEventType := ""
	upstreamTerminalEvent := ""
	sawDone := false
	wroteDownstream := false
	pendingClientMessages := make([][]byte, 0, 4)
	pendingClientMessageBytes := int64(0)
	capacityFailoverSuppressedLogged := false
	clientDisconnected := false
	var createdAtStamper gatewayprotocol.ResponsesCreatedAtStamper
	mappedModel := ""
	needModelReplace := false
	var mappedModelBytes []byte
	if originalModel != "" {
		mappedModel = strings.TrimSpace(gjson.GetBytes(body, "model").String())
		if mappedModel == "" {
			mappedModel = domain.NormalizeOpenAIModelForUpstream(account, account.GetMappedModel(originalModel))
		}
		needModelReplace = mappedModel != "" && mappedModel != originalModel
		if needModelReplace {
			mappedModelBytes = []byte(mappedModel)
		}
	}

	resultWithUsage := func() *domain.OpenAIForwardResult {
		if localFirstEventTTFTMs != nil &&
			(upstreamTerminalEvent == "response.completed" || upstreamTerminalEvent == "response.done") {
			firstTokenMs = localFirstEventTTFTMs
		}
		imageCount := imageCounter.Count()
		result := &domain.OpenAIForwardResult{
			RequestID:                     responseID,
			Usage:                         usage,
			Model:                         originalModel,
			UpstreamModel:                 mappedModel,
			UpstreamResponseModel:         responseModelObserver.Model(),
			OpenAITiming:                  timingCollector.Snapshot(),
			UpstreamResponseModelConflict: responseModelObserver.Conflict(),
			ServiceTier:                   extractOpenAIServiceTierFromBody(body),
			ReasoningEffort:               gatewayprotocol.ApplyThinkingEnabledFallback(extractOpenAIReasoningEffortFromBody(body, mappedModel, originalModel), body, mappedModel),
			Stream:                        reqStream,
			OpenAIWSMode:                  true,
			UpstreamTerminalEvent:         upstreamTerminalEvent,
			ResponseHeaders:               openaiws.CloneHeader(resp.Header),
			Duration:                      time.Since(turnStart),
			FirstTokenMs:                  firstTokenMs,
		}
		if replayInput := replayCollector.Items(); len(replayInput) > 0 {
			result.WsReplayInput = replayInput
			result.WsReplayInputExists = true
		}
		result.WsAccountFailoverReplayInput = replayCollector.AllItems()
		if imageCount > 0 {
			result.ImageCount = imageCount
			result.ImageSize = imageSizeTier
			result.ImageInputSize = imageInputSize
			result.ImageOutputSizes = imageCounter.Sizes()
			result.BillingModel = imageBillingModel
		}
		return result
	}

	scanner := bufio.NewScanner(resp.Body)
	maxLineSize := appbilling.DefaultMaxLineSize
	if s.cfg != nil && s.cfg.Gateway.MaxLineSize > 0 {
		maxLineSize = s.cfg.Gateway.MaxLineSize
	}
	scanBuf := gatewayprotocol.GetSSEScannerBuf64K()
	scanner.Buffer(scanBuf[:0], maxLineSize)
	defer gatewayprotocol.PutSSEScannerBuf64K(scanBuf)

	for scanner.Scan() {
		line := scanner.Text()
		data, ok := gatewayprotocol.ExtractOpenAISSEDataLine(line)
		if !ok {
			continue
		}
		trimmedData := strings.TrimSpace(data)
		if trimmedData == "" {
			continue
		}
		if trimmedData == "[DONE]" {
			sawDone = true
			continue
		}

		upstreamMessage := []byte(trimmedData)
		if normalized, changed := normalizeCompletedImageGenerationStatus(upstreamMessage); changed {
			upstreamMessage = normalized
		}
		eventType, eventResponseID, response := openaiws.ParseOpenAIWSEventEnvelope(upstreamMessage)
		if account.Platform == domain.PlatformOpenAI {
			if !wroteDownstream && !clientDisconnected && (eventType == "" || eventType == "error" || eventType == "response.failed") &&
				!isOpenAIWorkspaceIPEvent(account, upstreamMessage) && openAIToolResultRetryAllowed(c, account) && openAIToolResultTransientFailure(upstreamMessage) &&
				openAICompleteToolResultRequest(body) {
				return nil, s.toolResultFailover(ctx, c, account, resp.Header, upstreamMessage, originalModel)
			}
			if eventType == openAIStreamKeepaliveEventType && !wroteDownstream {
				// WebSocket pings already keep the client alive.
				continue
			}
			if eventType == "" && openAIResponsesCapacityFailure(upstreamMessage) {
				upstreamMessage, _ = normalizeOpenAIResponsesErrorEvent(upstreamMessage)
				eventType, eventResponseID, response = openaiws.ParseOpenAIWSEventEnvelope(upstreamMessage)
			}
		}
		createdAtStamper.Observe(upstreamMessage, eventType)
		responseModelObserver.ObserveOpenAI(upstreamMessage, eventType)
		timingCollector.Observe(upstreamMessage, eventType)
		if responseID == "" && eventResponseID != "" {
			responseID = eventResponseID
		}
		if eventType != "" {
			eventCount++
			if firstEventType == "" {
				firstEventType = eventType
			}
			lastEventType = eventType
		}
		isTokenEvent := openaiws.IsOpenAIWSTokenEvent(eventType)
		if isTokenEvent {
			tokenEventCount++
		}
		isLocalFirstEventTTFT := isOpenAILocalFirstEventType(eventType)
		if isOpenAIWSTTFTEvent(eventType, visibleOutputTTFT) &&
			(firstTokenMs == nil || isLocalFirstEventTTFT) {
			ms := int(time.Since(turnStart).Milliseconds())
			if isLocalFirstEventTTFT {
				if localFirstEventTTFTMs == nil {
					localFirstEventTTFTMs = &ms
				}
			} else if firstTokenMs == nil {
				firstTokenMs = &ms
			}
		}
		if openaiws.OpenAIWSEventShouldParseUsage(eventType) {
			openaiws.ParseOpenAIWSResponseUsageFromCompletedEvent(upstreamMessage, &usage)
		}
		if eventType == "response.incomplete" {
			gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, 200, upstreamMessage, "")
		}
		if eventType == "error" || eventType == "response.failed" {
			if isOpenAIWorkspaceIPEvent(account, upstreamMessage) {
				if !wroteDownstream {
					return nil, newOpenAIWorkspaceIPFailure(resp.Header)
				}
				upstreamMessage = openAIWorkspaceIPClientEvent(upstreamMessage)
			}
			markOpenAICyberPolicyEvent(c, upstreamMessage, http.StatusOK, &usage)
		}
		imageCounter.AddSSEData(upstreamMessage)

		if needModelReplace && len(mappedModelBytes) > 0 && openaiws.OpenAIWSEventMayContainModel(eventType) && strings.Contains(trimmedData, mappedModel) {
			upstreamMessage = openaiws.ReplaceOpenAIWSMessageModel(upstreamMessage, mappedModel, originalModel)
		}
		if s.toolCorrector != nil && openaiws.OpenAIWSEventMayContainToolCalls(eventType) && openaiws.OpenAIWSMessageLikelyContainsToolCalls(upstreamMessage) {
			if corrected, changed := s.toolCorrector.CorrectToolCallsInSSEBytes(upstreamMessage); changed {
				upstreamMessage = corrected
			}
		}
		if stamped, changed := createdAtStamper.Stamp(upstreamMessage, eventType); changed {
			upstreamMessage = stamped
		}
		replayCollector.AddEvent(eventType, upstreamMessage)

		var upstreamEventErr error
		if eventType == "error" || eventType == "response.failed" {
			errMessage := extractOpenAISSEErrorMessage(upstreamMessage)
			if errMessage == "" {
				errMessage = "upstream error event"
			}
			statusCode := OpenAIStreamFailureStatus(upstreamMessage, errMessage)
			shouldFailover := openAIStreamFailedEventShouldFailover(upstreamMessage, errMessage)
			if eventType == "error" {
				errCodeRaw, errTypeRaw, _ := openaiws.ParseOpenAIWSErrorEventFields(upstreamMessage)
				statusCode = openaiws.OpenAIWSErrorHTTPStatusFromRaw(errCodeRaw, errTypeRaw)
				shouldFailover = s.shouldFailoverOpenAIUpstreamResponse(statusCode, errMessage, upstreamMessage)
			}
			requestScopedCapacity := gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(upstreamMessage)
			if account.Platform == domain.PlatformGrok && eventType == "error" {
				// SSE error events do not carry an HTTP status. The local status
				// mapper therefore defaults unknown xAI codes (for example
				// new_sensitive) to 502; classify the body as a request-scoped
				// 403 before applying status-based failover or account state.
				if grokupstream.IsGrokContentPolicyRejection(http.StatusForbidden, upstreamMessage) {
					shouldFailover = false
				} else {
					shouldFailover = s.shouldFailoverGrokUpstreamError(statusCode, upstreamMessage)
					s.handleGrokAccountUpstreamError(modelCtx, account, statusCode, resp.Header, upstreamMessage)
				}
			} else if eventType == "error" && shouldFailover && !requestScopedCapacity {
				accountStatus := statusCode
				if transientStatus := openaiws.OpenAIWSPayloadTransientStatus(upstreamMessage); transientStatus != 0 {
					accountStatus = transientStatus
				}
				canonicalModel := canonicalOpenAIAccountSchedulingModel(account, originalModel)
				s.handleOpenAIAccountUpstreamError(ctx, account, accountStatus, resp.Header, upstreamMessage, canonicalModel)
			}
			canRetryTurn := turn == 1 || statusCode == http.StatusTooManyRequests ||
				(account.Platform == domain.PlatformOpenAI && requestScopedCapacity)
			if !wroteDownstream && shouldFailover && canRetryTurn {
				if account.Platform == domain.PlatformGrok {
					return nil, gatewayprotocol.NewOpenAIUpstreamFailoverError(statusCode, resp.Header, upstreamMessage, errMessage, false)
				}
				return nil, s.newOpenAIStreamFailoverError(
					c, account, true, resp.Header.Get("x-request-id"), upstreamMessage, errMessage, resp.Header,
				)
			}
			if wroteDownstream && requestScopedCapacity && !capacityFailoverSuppressedLogged {
				logOpenAICapacityFailoverSuppressed(ctx, account, "ws_http_bridge", resp.Header.Get("x-request-id"), eventType)
				capacityFailoverSuppressedLogged = true
			}
			if eventType == "error" {
				upstreamEventErr = errors.New(errMessage)
			}
		}

		clientMessage := upstreamMessage
		if eventType == "error" || eventType == "response.failed" {
			if rewritten, changed := sanitizeOpenAICapacityShedErrorForClient(clientMessage); changed {
				clientMessage = rewritten
			}
		}
		if !clientDisconnected {
			// Each turn has its own replay boundary. Later turns require the
			// complete current-turn payload reconstructed by relayHTTP.
			stageBeforeSemanticOutput := account.Platform == domain.PlatformOpenAI && !wroteDownstream
			stageFull := int64(len(clientMessage)) > openAIFirstOutputStageMaxBytes-pendingClientMessageBytes
			commitStagedMessages := !stageBeforeSemanticOutput ||
				(turn > 1 && (stageFull || upstreamEventErr != nil)) ||
				openAIStreamDataStartsClientOutput(string(clientMessage), eventType) ||
				openaiws.IsOpenAIWSTerminalEvent(eventType)
			if stageBeforeSemanticOutput && !commitStagedMessages {
				if stageFull {
					return nil, s.newOpenAIStreamFailoverError(
						c,
						account,
						true,
						resp.Header.Get("x-request-id"),
						nil,
						"OpenAI WS HTTP bridge first-output staging limit exceeded",
						resp.Header,
					)
				}
				pendingClientMessages = append(pendingClientMessages, append([]byte(nil), clientMessage...))
				pendingClientMessageBytes += int64(len(clientMessage))
			} else {
				messages := append(pendingClientMessages, clientMessage)
				pendingClientMessages = nil
				pendingClientMessageBytes = 0
				for _, message := range messages {
					if err := writeClientMessage(message); err != nil {
						if openaiws.IsOpenAIWSClientDisconnectError(err) {
							clientDisconnected = true
							closeStatus, closeReason := openaiws.SummarizeOpenAIWSReadCloseError(err)
							openaiws.LogOpenAIWSModeInfo(
								"ingress_ws_http_bridge_client_disconnected_drain account_id=%d turn=%d close_status=%s close_reason=%s",
								account.ID,
								turn,
								closeStatus,
								openaiws.TruncateOpenAIWSLogValue(closeReason, openaiws.OpenAIWSHeaderValueMaxLen),
							)
							break
						}
						return nil, openaiws.WrapOpenAIWSIngressTurnError(
							"write_client",
							fmt.Errorf("write client websocket event: %w", err),
							wroteDownstream,
						)
					}
					wroteDownstream = true
				}
			}
		}

		if upstreamEventErr != nil {
			return resultWithUsage(), upstreamEventErr
		}
		if openaiws.IsOpenAIWSTerminalEvent(eventType) {
			upstreamTerminalEvent = s.handleOpenAIWSTerminalTransientFailure(ctx, account, canonicalOpenAIAccountSchedulingModel(account, originalModel), resp.Header, upstreamMessage)
			terminalEventCount++
			firstTokenMsValue := -1
			if firstTokenMs != nil {
				firstTokenMsValue = *firstTokenMs
			}
			openaiws.LogOpenAIWSModeInfo(
				"ingress_ws_http_bridge_turn_completed account_id=%d turn=%d response_id=%s payload_bytes=%d duration_ms=%d events=%d token_events=%d terminal_events=%d first_event=%s last_event=%s first_token_ms=%d client_disconnected=%v",
				account.ID,
				turn,
				openaiws.TruncateOpenAIWSLogValue(responseID, openaiws.OpenAIWSIDValueMaxLen),
				payloadBytes,
				time.Since(turnStart).Milliseconds(),
				eventCount,
				tokenEventCount,
				terminalEventCount,
				openaiws.TruncateOpenAIWSLogValue(firstEventType, openaiws.OpenAIWSLogValueMaxLen),
				openaiws.TruncateOpenAIWSLogValue(lastEventType, openaiws.OpenAIWSLogValueMaxLen),
				firstTokenMsValue,
				clientDisconnected,
			)
			result := resultWithUsage()
			if account.IsOpenAIOAuth() && !clientDisconnected {
				result.ResponseID = openAIWSCompletedParentID(upstreamTerminalEvent, response)
				if result.ResponseID != "" {
					result.RequestID = result.ResponseID
				}
			}
			return result, nil
		}
	}
	if err := scanner.Err(); err != nil {
		streamErr := fmt.Errorf("read upstream http bridge stream: %w", err)
		if turn == 1 && !wroteDownstream {
			return nil, s.handleOpenAIUpstreamTransportError(modelCtx, c, account, streamErr, true)
		}
		return resultWithUsage(), streamErr
	}
	terminalErr := errors.New("upstream http bridge stream ended before terminal event")
	if sawDone {
		terminalErr = errors.New("upstream http bridge stream sent [DONE] before terminal event")
	}
	if turn == 1 && !wroteDownstream {
		return nil, s.handleOpenAIUpstreamTransportError(modelCtx, c, account, terminalErr, true)
	}
	return resultWithUsage(), terminalErr
}
