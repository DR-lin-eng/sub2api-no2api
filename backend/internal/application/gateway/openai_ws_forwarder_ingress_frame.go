package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	coderws "github.com/coder/websocket"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type openAIWSClientPayload struct {
	payloadRaw         []byte
	rawForHash         []byte
	fingerprintIDs     *codexFingerprintIDs
	promptCacheKey     string
	previousResponseID string
	originalModel      string
	imageBillingModel  string
	imageSizeTier      string
	imageInputSize     string
	payloadBytes       int
	// clientWindowID is the Codex context window from the client payload,
	// read before fingerprint/sanitize rewrites client_metadata.
	clientWindowID string
	// requestedReasoningEffort is the client effort when group policy rewrote it.
	requestedReasoningEffort *string
}

func wrapCodexContinuationIngressError(err error) error {
	var terminalErr *CodexContinuationTerminalError
	if errors.As(err, &terminalErr) {
		return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, terminalErr.Message, terminalErr)
	}
	return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid Codex continuation request", err)
}

func applyOpenAIWSIngressPayloadMutation(current []byte, path string, value any) ([]byte, error) {
	next, err := sjson.SetBytes(current, path, value)
	if err == nil {
		return next, nil
	}

	// 仅在确实需要修改 payload 且 sjson 失败时，退回 map 路径确保兼容性。
	payload := make(map[string]any)
	if unmarshalErr := gatewayprotocol.DecodeOpenAIRequestObject(current, &payload); unmarshalErr != nil {
		return nil, err
	}
	switch path {
	case "type", "model":
		payload[path] = value
	case "client_metadata." + openaiws.OpenAIWSTurnMetadataHeader:
		openaiws.SetOpenAIWSTurnMetadata(payload, fmt.Sprintf("%v", value))
	case "client_metadata.x-codex-window-id":
		metadata, _ := payload["client_metadata"].(map[string]any)
		if metadata == nil {
			metadata = make(map[string]any)
			payload["client_metadata"] = metadata
		}
		metadata["x-codex-window-id"] = value
	default:
		return nil, err
	}
	rebuilt, marshalErr := json.Marshal(payload)
	if marshalErr != nil {
		return nil, marshalErr
	}
	return rebuilt, nil
}

func (u *openAIWSIngressSession) parseClientPayload(turn int, raw []byte) (openAIWSClientPayload, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "empty websocket request payload", nil)
	}
	if !gjson.ValidBytes(trimmed) {
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", errors.New("invalid json"))
	}
	if u.c != nil && u.account.IsOpenAI() {
		u.c.Set(openAIOriginalRequestReplaySafeKey, openaiws.OpenAIWSHTTPReplaySafeBody(trimmed))
	}

	normalized := normalizeCodexBootstrapForOpenAIWS(u.account.ID, turn, trimmed)
	if u.service.IsDistillationGroupRequest(u.c, u.account) {
		normalized = stripDistillationCacheFields(normalized)
	}
	normalized = u.service.normalizeOpenAIRequestTimezone(u.ctx, nil, u.account, normalized, "ws")
	if u.account.Platform == domain.PlatformOpenAI {
		if sanitized, changed, sanitizeErr := sanitizeOpenAIResponsesAccessPrograms(normalized); sanitizeErr != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", sanitizeErr)
		} else if changed {
			normalized = sanitized
		}
	}
	values := gjson.GetManyBytes(normalized, "type", "model", "prompt_cache_key", "previous_response_id")
	eventType := strings.TrimSpace(values[0].String())
	switch eventType {
	case "":
		eventType = "response.create"
		next, setErr := applyOpenAIWSIngressPayloadMutation(normalized, "type", eventType)
		if setErr != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", setErr)
		}
		normalized = next
	case "response.create":
	case "response.append":
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(
			coderws.StatusPolicyViolation,
			"response.append is not supported in ws v2; use response.create with previous_response_id",
			nil,
		)
	default:
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(
			coderws.StatusPolicyViolation,
			fmt.Sprintf("unsupported websocket request type: %s", eventType),
			nil,
		)
	}
	if u.account.IsOpenAI() {
		sanitized, _, sanitizeErr := sanitizeOpenAIResponsesInputIDs(normalized, u.account.IsOpenAIOAuth())
		if sanitizeErr != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", sanitizeErr)
		}
		normalized, _, sanitizeErr = normalizeOpenAIWSInputHints(sanitized, u.account)
		if sanitizeErr != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", sanitizeErr)
		}
	}
	clientModel := strings.TrimSpace(values[1].String())
	originalModel := approuting.CompositeWSFrameModel(u.ctx, clientModel)
	modelRouted := originalModel != clientModel
	modelMissing := originalModel == ""
	if originalModel == "" {
		// 入站 WS 长会话里，部分客户端只在第一轮 response.create 上声明
		// model，后续 turn 复用同一 session-level model。为避免因省略
		// model 直接断开用户连接，这里回落到上一轮已通过校验的客户端模型，
		// 并在下方写回上游 payload，保证账号模型映射/fast policy/图片权限
		// 仍按同一模型执行。
		originalModel = u.originalModel
		if originalModel == "" {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(
				coderws.StatusPolicyViolation,
				"model is required in response.create payload",
				nil,
			)
		}
	}
	// Model-scoped reasoning mappings need the inherited session model; the
	// model field is rewritten to the upstream model further below anyway.
	policyPayload := normalized
	if modelMissing || modelRouted {
		withModel, setErr := applyOpenAIWSIngressPayloadMutation(normalized, "model", originalModel)
		if setErr != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", setErr)
		}
		policyPayload = withModel
	}
	next, requestedReasoningEffort, policyErr := applyOpenAIWSReasoningEffortPolicy(policyPayload, u.hooks)
	if policyErr != nil {
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, policyErr.Error(), policyErr)
	}
	normalized = next
	promptCacheKey := strings.TrimSpace(values[2].String())
	previousResponseID := strings.TrimSpace(values[3].String())
	previousResponseIDKind := ClassifyOpenAIPreviousResponseIDKind(previousResponseID)
	if previousResponseID != "" && previousResponseIDKind == OpenAIPreviousResponseIDKindMessageID {
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(
			coderws.StatusPolicyViolation,
			"previous_response_id must be a response.id (resp_*), not a message id",
			nil,
		)
	}
	frameTurnMetadata := strings.TrimSpace(gjson.GetBytes(normalized, "client_metadata."+openaiws.OpenAIWSTurnMetadataHeader).String())
	frameWindowID := strings.TrimSpace(gjson.GetBytes(normalized, "client_metadata.x-codex-window-id").String())
	if frameTurnMetadata != "" {
		u.activeTurnMetadata = frameTurnMetadata
		if window := strings.TrimSpace(gjson.Get(frameTurnMetadata, "window_id").String()); window != "" {
			u.activeWindowID = window
		}
	} else if frameWindowID != "" {
		u.activeWindowID = frameWindowID
		if u.activeTurnMetadata != "" && strings.TrimSpace(gjson.Get(u.activeTurnMetadata, "window_id").String()) != frameWindowID {
			u.activeTurnMetadata = ""
		}
	} else {
		path, value := "client_metadata."+openaiws.OpenAIWSTurnMetadataHeader, u.activeTurnMetadata
		if value == "" {
			path, value = "client_metadata.x-codex-window-id", u.activeWindowID
		}
		if value != "" {
			next, err := applyOpenAIWSIngressPayloadMutation(normalized, path, value)
			if err != nil {
				return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", err)
			}
			normalized = next
		}
	}

	if isOpenAIResponsesLiteWebSocketPayload(normalized) {
		litePayload, _, liteErr := normalizeOpenAIResponsesLitePayloadForAccount(normalized, u.account)
		if liteErr != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(
				coderws.StatusPolicyViolation,
				liteErr.Error(),
				liteErr,
			)
		}
		normalized = litePayload
	}
	responsesLite := isOpenAIResponsesLiteHeader(u.c.GetHeader(gatewayprotocol.ResponsesLiteHeader)) || isOpenAIResponsesLiteWebSocketPayload(normalized)
	replayPayload, _, replayErr := normalizeOAuthReplay(normalized, u.account, false, responsesLite, true)
	if replayErr != nil {
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", replayErr)
	}
	normalized = replayPayload
	apiKey := gatewayprotocol.GetAPIKeyFromContext(u.c)
	imageGenerationAllowed := gatewayprotocol.GroupAllowsImageGeneration(gatewayprotocol.ApiKeyGroup(apiKey))
	codexImageGenerationExplicitToolPolicy := domain.CodexImageGenerationExplicitToolPolicyAllow
	if u.codexCLI {
		codexImageGenerationExplicitToolPolicy = u.account.CodexImageGenerationExplicitToolPolicy()
	}
	codexBridgeEnabled := u.codexCLI &&
		!isOpenAIResponsesLiteWebSocketPayload(normalized) &&
		imageGenerationAllowed &&
		codexImageGenerationExplicitToolPolicy != domain.CodexImageGenerationExplicitToolPolicyStrip &&
		u.service.isCodexImageGenerationBridgeEnabled(u.ctx, u.account, apiKey)
	if codexBridgeEnabled {
		payloadMap := make(map[string]any)
		if err := gatewayprotocol.DecodeOpenAIRequestObject(normalized, &payloadMap); err != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", err)
		}
		bridgeModified := false
		if ensureOpenAIResponsesImageGenerationTool(payloadMap) {
			bridgeModified = true
			openaiws.LogOpenAIWSModeInfo("ingress_ws_codex_image_tool_injected account_id=%d", u.account.ID)
		}
		if ensureOpenAIResponsesImageGenerationToolChoiceAuto(payloadMap) {
			bridgeModified = true
			openaiws.LogOpenAIWSModeInfo("ingress_ws_codex_image_tool_choice_auto account_id=%d", u.account.ID)
		}
		if normalizeOpenAIResponsesImageGenerationTools(payloadMap) {
			bridgeModified = true
		}
		if applyCodexImageGenerationBridgeInstructions(payloadMap) {
			bridgeModified = true
			openaiws.LogOpenAIWSModeInfo("ingress_ws_codex_image_bridge_instructions_added account_id=%d", u.account.ID)
		}
		if bridgeModified {
			rebuilt, marshalErr := json.Marshal(payloadMap)
			if marshalErr != nil {
				return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", marshalErr)
			}
			normalized = rebuilt
		}
	}
	requestModel := originalModel
	if u.hooks != nil && u.hooks.MapRequestModel != nil {
		mappedModel, mapErr := u.hooks.MapRequestModel(turn, originalModel)
		if mapErr != nil {
			return openAIWSClientPayload{}, mapErr
		}
		if mappedModel = strings.TrimSpace(mappedModel); mappedModel != "" {
			requestModel = mappedModel
		}
	}
	upstreamModel := domain.NormalizeOpenAIModelForUpstream(u.account, u.account.GetMappedModel(requestModel))
	requestedReasoningEffort = resolvedWSRequestedEffort(policyPayload, upstreamModel, requestedReasoningEffort)
	normalized, policyErr = u.service.prepareGPT63WS(u.account, normalized, upstreamModel, u.hooks)
	if policyErr != nil {
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, policyErr.Error(), policyErr)
	}
	if modelMissing || modelRouted || upstreamModel != originalModel {
		next, setErr := applyOpenAIWSIngressPayloadMutation(normalized, "model", upstreamModel)
		if setErr != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", setErr)
		}
		normalized = next
	}
	if u.codexCLI && codexImageGenerationExplicitToolPolicy == domain.CodexImageGenerationExplicitToolPolicyStrip {
		if stripped, changed, stripErr := stripOpenAIImageGenerationToolsFromRawPayload(normalized); stripErr != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", stripErr)
		} else if changed {
			normalized = stripped
			openaiws.LogOpenAIWSModeInfo("ingress_ws_codex_image_tool_stripped_by_policy account_id=%d", u.account.ID)
		}
	}
	if stripped, changed, stripErr := stripCodexSparkImageGenerationToolFromRawPayload(normalized, upstreamModel); stripErr != nil {
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", stripErr)
	} else if changed {
		normalized = stripped
		openaiws.LogOpenAIWSModeInfo("ingress_ws_codex_spark_image_tool_stripped account_id=%d", u.account.ID)
	}
	imageIntent := IsImageGenerationIntentForPlatform(gatewayprotocol.OpenAIResponsesEndpoint, originalModel, normalized, u.account.Platform)
	if imageIntent && !imageGenerationAllowed {
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, gatewayprotocol.ImageGenerationPermissionMessage(), nil)
	}
	imageBillingModel := ""
	imageSizeTier := ""
	imageInputSize := ""
	if imageIntent {
		var imageCfgErr error
		imageCfg, imageCfgErr := resolveOpenAIResponsesImageBillingConfigDetailedFromBody(normalized, originalModel)
		if imageCfgErr != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, imageCfgErr.Error(), imageCfgErr)
		}
		imageBillingModel = imageCfg.Model
		imageSizeTier = imageCfg.SizeTier
		imageInputSize = imageCfg.InputSize
	}

	// Apply OpenAI Fast Policy on the response.create frame using the same
	// evaluator/normalize/scope rules as the HTTP entrypoints. This is the
	// single integration point for all WS ingress turns (first + follow-up
	// frames flow through here).
	//
	// Model fallback: first turn still requires model at the handler layer；
	// follow-up response.create frames may omit it and then reuse
	// ingressSessionOriginalModel. We always write a concrete upstream model
	// before evaluating policy, so whitelist / filter behavior remains stable.
	policyApplied, blocked, policyErr := u.service.ApplyOpenAIFastPolicyToWSResponseCreate(u.ctx, u.account, upstreamModel, normalized)
	if policyErr != nil {
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", policyErr)
	}
	if blocked != nil {
		ops.MarkOpsClientBusinessLimited(u.c, domain.OpsClientBusinessLimitedReasonLocalPolicyDenied)
		// Send a Realtime-style error event to the client first, then
		// signal the handler to close the connection with PolicyViolation.
		// We intentionally do NOT forward this frame upstream.
		//
		// coder/websocket@v1.8.14 Conn.Write is synchronous and flushes
		// the underlying bufio writer before returning (write.go:42 →
		// 307-311), and the subsequent close handshake re-acquires the
		// same writeFrameMu, so the error event is guaranteed to reach
		// the kernel send buffer before any close frame is queued.
		eventBytes := buildOpenAIFastPolicyBlockedWSEvent(blocked)
		if eventBytes != nil {
			writeCtx, cancel := openaiws.NewOpenAIWSDownstreamWriteContext(u.ctx, u.hooks, u.service.openAIWSWriteTimeout())
			_ = u.clientConn.Write(writeCtx, coderws.MessageText, eventBytes)
			cancel()
		}
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(
			coderws.StatusPolicyViolation,
			blocked.Message,
			blocked,
		)
	}
	normalized = policyApplied
	if u.account.IsOpenAIOAuth() && u.service.ensureCodexSimulationRequest(u.c, normalized) != nil {
		prepared, prepareErr := u.service.prepareCodexSimulationAttemptForTurn(u.ctx, u.c, u.account, normalized, turn)
		if prepareErr != nil {
			return openAIWSClientPayload{}, wrapCodexContinuationIngressError(prepareErr)
		}
		normalized = prepared
	}
	turnFingerprintIDs := u.fingerprintIDs
	if attempt, ok := codexSimulationAttemptFromGin(u.c); ok && attempt.fingerprint != nil {
		turnFingerprintIDs = attempt.fingerprint
	} else if turn > 1 {
		turnFingerprintIDs = nextCodexFingerprintTurn(u.fingerprintIDs)
	}
	fingerprinted, changed, fingerprintErr := applyCodexFingerprintClientMetadataToBody(normalized, turnFingerprintIDs, u.c)
	if fingerprintErr != nil {
		return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", fingerprintErr)
	}
	if changed {
		normalized = fingerprinted
	}
	if u.account.IsOpenAIOAuth() && (turnFingerprintIDs == nil || turnFingerprintIDs.mode == domain.CodexFingerprintOff) {
		ids := resolveCodexOutboundSessionIDs(u.c, u.account, normalized, promptCacheKey)
		rewritten, rewriteErr := rewriteCodexOutboundSessionMetadata(normalized, u.account, ids, u.c)
		if rewriteErr != nil {
			return openAIWSClientPayload{}, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", rewriteErr)
		}
		normalized = rewritten
	}
	if _, simulationActive := codexSimulationAttemptFromGin(u.c); simulationActive {
		finalContinuationValues := gjson.GetManyBytes(normalized, "prompt_cache_key", "previous_response_id")
		promptCacheKey = strings.TrimSpace(finalContinuationValues[0].String())
		previousResponseID = strings.TrimSpace(finalContinuationValues[1].String())
	}
	prepared, compressionResult := u.service.prepareOpenAIWSImagePayloadForAccount(u.account, normalized)
	if compressionResult.Changed {
		normalized = prepared
		openaiws.LogOpenAIWSModeInfo(
			"ingress_ws_image_compression account_id=%d original_bytes=%d prepared_bytes=%d compressed_images=%d skipped_images=%d shadow=%v timed_out=%v",
			u.account.ID,
			compressionResult.OriginalBytes,
			compressionResult.PreparedBytes,
			compressionResult.CompressedImages,
			compressionResult.SkippedImages,
			compressionResult.ShadowOnly,
			compressionResult.TimedOut,
		)
	}
	u.service.observeOpenAIRequestIntegrity(u.ctx, u.c, u.account, trimmed, normalized, "websocket")
	u.originalModel = originalModel

	return openAIWSClientPayload{
		payloadRaw:         normalized,
		rawForHash:         trimmed,
		clientWindowID:     openaiws.OpenAIWSPayloadCodexWindowID(normalized),
		fingerprintIDs:     turnFingerprintIDs,
		promptCacheKey:     promptCacheKey,
		previousResponseID: previousResponseID,
		originalModel:      originalModel,
		imageBillingModel:  imageBillingModel,
		imageSizeTier:      imageSizeTier,
		imageInputSize:     imageInputSize,
		payloadBytes:       len(normalized),

		requestedReasoningEffort: requestedReasoningEffort,
	}, nil
}

func normalizeCodexBootstrapForOpenAIWS(accountID int64, turn int, payload []byte) []byte {
	normalized, bootstrapKind, changed := apicompat.NormalizeCodexCallOutputBootstrap(payload)
	if !changed {
		return payload
	}
	openaiws.LogOpenAIWSModeInfo(
		"ingress_ws_codex_bootstrap_normalized account_id=%d turn=%d kind=%s normalization=call_output_to_user_message",
		accountID,
		turn,
		openaiws.NormalizeOpenAIWSLogValue(bootstrapKind),
	)
	return normalized
}

// stripCodexSparkImageGenerationToolFromRawPayload removes the image_generation
// tool from a raw /responses payload when the upstream model is gpt-5.3-codex-spark.
// Spark rejects that tool upstream with HTTP 400 (invalid_request_error, param=tools);
// Codex clients advertise it by default. Returns the (possibly unchanged) payload,
// whether it changed, and any JSON decode error.
func stripCodexSparkImageGenerationToolFromRawPayload(payload []byte, model string) ([]byte, bool, error) {
	if !isCodexSparkModel(model) {
		return payload, false, nil
	}
	return stripOpenAIImageGenerationToolsFromRawPayload(payload)
}
