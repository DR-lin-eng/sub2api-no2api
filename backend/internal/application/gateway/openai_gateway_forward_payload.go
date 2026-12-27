package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type openAIResponsesForwardPayload struct {
	openAIResponsesPayload
	requestModel           string
	billingModel           string
	upstreamModel          string
	promptCacheKey         string
	fingerprintIDs         *codexFingerprintIDs
	canonicalTransportBody []byte
	lineageOriginalBody    []byte
	imageBillingModel      string
	imageSizeTier          string
	imageInputSize         string
}

func (s *OpenAIGatewayService) prepareOpenAIResponsesPayload(ctx context.Context, c *gin.Context, account *domain.Account, route *openAIResponsesRoute, protocol openAIResponsesProtocol) (openAIResponsesForwardPayload, error) {
	// Resolve once before any request mutation, including OAuth prompt insertion.
	billingModel := account.GetMappedModel(route.clientModel)
	upstreamModel := billingModel
	if route.compact {
		if target := s.resolveOpenAICompactFallbackModel(account, route.clientModel); target != "" {
			upstreamModel = target
		}
	}
	checked, err := s.prepareGPT63HTTP(ctx, c, account, route.body, upstreamModel, gpt63Responses, nil)
	if err != nil {
		return openAIResponsesForwardPayload{}, err
	}
	p := openAIResponsesPayload{body: checked, view: route.view}
	if len(checked) > 0 && &checked[0] != &route.body[0] {
		p.view = NewOpenAIRequestView(checked)
	}
	wsDecision := route.wsDecision
	reqModel, promptCacheKey := route.clientModel, route.promptCacheKey
	isCodexCLI, codexImageGenerationExplicitToolPolicy := protocol.codexCLI, protocol.imageToolPolicy
	compatMessagesBridge := protocol.compatMessagesBridge
	responsesLite := route.responsesLite
	var fingerprintIDs *codexFingerprintIDs
	apiKey := gatewayprotocol.GetAPIKeyFromContext(c)
	imageGenerationAllowed := gatewayprotocol.GroupAllowsImageGeneration(nil)
	if apiKey != nil {
		imageGenerationAllowed = gatewayprotocol.GroupAllowsImageGeneration(apiKey.Group)
	}
	codexImageGenerationBridgeEnabled := isCodexCLI &&
		!isOpenAIResponsesLiteHeader(c.GetHeader(gatewayprotocol.ResponsesLiteHeader)) &&
		imageGenerationAllowed &&
		codexImageGenerationExplicitToolPolicy != domain.CodexImageGenerationExplicitToolPolicyStrip &&
		s.isCodexImageGenerationBridgeEnabled(ctx, account, apiKey)
	var imageIntent bool
	canonicalImageIntent := resolveOpenAIImageIntentHint(c, reqModel, route.canonicalImageIntentBody, IsImageGenerationIntent)
	if isCodexCLI && codexImageGenerationExplicitToolPolicy == domain.CodexImageGenerationExplicitToolPolicyStrip {
		decoded, decodeErr := p.decode(c)
		if decodeErr != nil {
			return openAIResponsesForwardPayload{}, decodeErr
		}
		if stripOpenAIImageGenerationTools(decoded) {
			p.markDecodedModified()
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Stripped /responses image_generation tool for Codex client by account policy")
		}
		imageIntent = IsImageGenerationIntentMap(gatewayprotocol.OpenAIResponsesEndpoint, reqModel, decoded)
	} else {
		imageIntent = canonicalImageIntent
	}
	if imageIntent && !imageGenerationAllowed {
		ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"type": "permission_error", "message": gatewayprotocol.ImageGenerationPermissionMessage()}})
		return openAIResponsesForwardPayload{}, errors.New("image generation disabled for group")
	}

	if billingModel != reqModel {
		logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Model mapping applied: %s -> %s (account: %s, isCodexCLI: %v)", reqModel, billingModel, account.Name, isCodexCLI)
		reqModel = billingModel
		p.setPatch("model", billingModel)
	}
	isCompactRequest := route.compact
	compactMapped := upstreamModel != billingModel
	if compactMapped {
		reqModel = upstreamModel
		p.setPatch("model", upstreamModel)
	}
	if !compactMapped {
		modelForNormalize := reqModel
		if modelForNormalize == "" {
			modelForNormalize = p.view.Model
		}
		upstreamModel = domain.NormalizeOpenAIModelForUpstream(account, modelForNormalize)
		if upstreamModel != "" && upstreamModel != modelForNormalize {
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Upstream model resolved: %s -> %s (account: %s, type: %s, isCodexCLI: %v)", modelForNormalize, upstreamModel, account.Name, account.Type, isCodexCLI)
			reqModel = upstreamModel
			p.setPatch("model", upstreamModel)
		}
	}
	// Select the Codex base prompt only after the final upstream model is
	// known. This matters for aliases such as gpt-5.6, which normalize to Sol.
	preserveCodexPrefix := false
	if account.IsOpenAIOAuth() && !compatMessagesBridge {
		decoded, decodeErr := p.decode(c)
		if decodeErr != nil {
			return openAIResponsesForwardPayload{}, decodeErr
		}
		if _, provided := decoded["prompt_cache_key"]; !provided {
			if key := responsesHeaderPromptCacheKey(c, account, gatewayprotocol.GetAPIKeyIDFromContext(c)); key != "" {
				decoded["prompt_cache_key"] = key
				p.markDecodedModified()
			}
		}
		existing, _ := decoded["instructions"].(string)
		trimmed := strings.TrimSpace(existing)
		// Codex sends its base instructions as the leading developer message
		// and omits the top-level field; synthesizing one would duplicate it.
		preserveCodexPrefix = trimmed == "" && isCodexCLI && !isCompactRequest &&
			!usesCacheableCodexDeveloperPrefix(upstreamModel) &&
			GetOpenAIClientTransport(c) == OpenAIClientTransportHTTP &&
			codexInstructionsFieldAbsentOrString(decoded) && hasCodexDeveloperPrefix(decoded["input"])
		cacheableDeveloperPrefix := !isCompactRequest && codexInstructionsFieldAbsentOrString(decoded) && usesCacheableCodexDeveloperPrefix(upstreamModel)
		if !preserveCodexPrefix && !cacheableDeveloperPrefix && (trimmed == "" || trimmed == strings.TrimSpace(openai.DefaultInstructions)) {
			decoded["instructions"] = DefaultCodexSynthInstructions(upstreamModel)
			p.markDecodedModified()
		}
	}
	patchGPT62ResponsesParameters(p.body, upstreamModel, p.setPatch, p.deletePatch)
	if rawEffort := gatewayprotocol.OpenAIRequestBodyField(c, p.body, "reasoning.effort").String(); rawEffort != "" {
		if normalizedEffort, changed := normalizeOpenAIReasoningEffortForUpstream(rawEffort, upstreamModel); changed {
			p.setPatch("reasoning.effort", normalizedEffort)
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Normalized reasoning.effort: %s -> %s (model: %s, account: %s)", rawEffort, normalizedEffort, upstreamModel, account.Name)
		}
	}

	upstreamModel, imageIntent, err = p.applyImageTools(c, account, upstreamModel, reqModel, billingModel, imageIntent, imageGenerationAllowed, isCompactRequest, codexImageGenerationBridgeEnabled)
	if err != nil {
		return openAIResponsesForwardPayload{}, err
	}
	if account.Type == domain.AccountTypeOAuth || account.UsesOpenAICodexProtocol() {
		decoded, decodeErr := p.decode(c)
		if decodeErr != nil {
			return openAIResponsesForwardPayload{}, decodeErr
		}
		opts := codexForwardOAuthOptions(isCodexCLI, isCompactRequest, responsesLite, compatMessagesBridge)
		opts.PreserveCallerInstructions = preserveCodexPrefix
		opts.KeepAdditionalToolsIDs = wsDecision.Transport == domain.OpenAIUpstreamTransportResponsesWebsocketV2
		codexResult, preparedIDs, prepareErr := s.prepareOpenAIForwardOAuthRequest(c, account, decoded, opts)
		if prepareErr != nil {
			return openAIResponsesForwardPayload{}, prepareErr
		}
		fingerprintIDs = preparedIDs
		if codexResult.Modified {
			p.markDecodedModified()
		}
		if codexResult.NormalizedModel != "" {
			upstreamModel = codexResult.NormalizedModel
		}
		if codexResult.PromptCacheKey != "" {
			promptCacheKey = codexResult.PromptCacheKey
		}
		if fingerprintIDs != nil && fingerprintIDs.fullSimulation {
			promptCacheKey = fingerprintIDs.promptCacheKey
		}
	}

	if err := s.normalizeOpenAIResponsesTransportFields(ctx, c, account, &p, upstreamModel, isCodexCLI, wsDecision.Transport); err != nil {
		return openAIResponsesForwardPayload{}, err
	}
	if err := p.commit(c); err != nil {
		return openAIResponsesForwardPayload{}, err
	}
	if account.IsCNProvider() {
		normalized, capErr := finalCNEffort(ctx, c, account, p.body, upstreamModel, false, writeResponsesError)
		if capErr != nil {
			return openAIResponsesForwardPayload{}, capErr
		}
		if len(normalized) > 0 && &normalized[0] != &p.body[0] {
			p.body = normalized
			p.view = NewOpenAIRequestView(normalized)
			p.decoded = nil
		}
	}
	canonicalTransportBody := p.body
	if wsDecision.Transport == domain.OpenAIUpstreamTransportResponsesWebsocketV2 {
		preparedBody, compressionResult := s.prepareOpenAIWSImagePayloadForAccount(account, p.body)
		if compressionResult.Changed {
			p.body = preparedBody
			canonicalTransportBody = preparedBody
			p.view = NewOpenAIRequestView(p.body)
			openaiws.LogOpenAIWSModeInfo(
				"image_compression account_id=%d original_bytes=%d prepared_bytes=%d compressed_images=%d skipped_images=%d shadow=%v timed_out=%v",
				account.ID,
				compressionResult.OriginalBytes,
				compressionResult.PreparedBytes,
				compressionResult.CompressedImages,
				compressionResult.SkippedImages,
				compressionResult.ShadowOnly,
				compressionResult.TimedOut,
			)
		}
	}
	s.observeOpenAIRequestIntegrity(ctx, c, account, route.integrityOriginalBody, p.body, "http")
	imageBillingModel := ""
	imageSizeTier := ""
	imageInputSize := ""
	if imageIntent {
		var imageCfg OpenAIResponsesImageBillingConfig
		var imageCfgErr error
		if p.decoded != nil {
			imageCfg, imageCfgErr = resolveOpenAIResponsesImageBillingConfigDetailed(p.decoded, billingModel)
		} else {
			imageCfg, imageCfgErr = resolveOpenAIResponsesImageBillingConfigDetailedFromBody(p.body, billingModel)
		}
		if imageCfgErr != nil {
			ops.InternalSetOpsUpstreamError(c, http.StatusBadRequest, imageCfgErr.Error(), "")
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "message": imageCfgErr.Error(), "param": "size"}})
			return openAIResponsesForwardPayload{}, imageCfgErr
		}
		imageBillingModel = imageCfg.Model
		imageSizeTier = imageCfg.SizeTier
		imageInputSize = imageCfg.InputSize
	}

	return openAIResponsesForwardPayload{
		openAIResponsesPayload: p,
		requestModel:           reqModel,
		billingModel:           billingModel,
		upstreamModel:          upstreamModel,
		promptCacheKey:         promptCacheKey,
		fingerprintIDs:         fingerprintIDs,
		canonicalTransportBody: canonicalTransportBody,
		lineageOriginalBody:    route.canonicalImageIntentBody,
		imageBillingModel:      imageBillingModel,
		imageSizeTier:          imageSizeTier,
		imageInputSize:         imageInputSize,
	}, nil
}

func (p *openAIResponsesPayload) applyImageTools(c *gin.Context, account *domain.Account, upstreamModel, reqModel, billingModel string, imageIntent, imageGenerationAllowed, isCompactRequest, codexImageGenerationBridgeEnabled bool) (string, bool, error) {
	imageIntent = imageIntent || IsImageGenerationIntent(gatewayprotocol.OpenAIResponsesEndpoint, reqModel, nil) || domain.IsOpenAIImageGenerationModel(upstreamModel)
	if imageIntent && !imageGenerationAllowed {
		ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalFeatureGate)
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"type": "permission_error", "message": gatewayprotocol.ImageGenerationPermissionMessage()}})
		return "", false, errors.New("image generation disabled for group")
	}

	// /responses/compact 是会话压缩请求：上游不接受 tool_choice（400 unknown_parameter），
	// 注入 image_generation 工具也没有意义，整块豁免。
	if imageGenerationAllowed && !isCompactRequest && (codexImageGenerationBridgeEnabled || domain.IsOpenAIImageGenerationModel(p.view.Model) || openAIRequestBodyImageGenerationToolNeedsNormalization(p.body) || domain.IsOpenAIImageGenerationModel(upstreamModel)) {
		decoded, decodeErr := p.decode(c)
		if decodeErr != nil {
			return "", false, decodeErr
		}
		if codexImageGenerationBridgeEnabled && ensureOpenAIResponsesImageGenerationTool(decoded) {
			p.markDecodedModified()
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Injected /responses image_generation tool for Codex client")
		}
		if codexImageGenerationBridgeEnabled && ensureOpenAIResponsesImageGenerationToolChoiceAuto(decoded) {
			p.markDecodedModified()
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Set /responses image_generation tool_choice=auto for Codex client")
		}
		if normalizeOpenAIResponsesImageGenerationTools(decoded) {
			p.markDecodedModified()
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Normalized /responses image_generation tool payload")
		}
		if normalizeOpenAIResponsesImageOnlyModel(decoded) {
			p.markDecodedModified()
			if model, ok := decoded["model"].(string); ok {
				upstreamModel = strings.TrimSpace(model)
			}
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Normalized /responses image-only model request inbound_model=%s image_model=%s upstream_model=%s", p.view.Model, billingModel, upstreamModel)
		}
		if err := validateOpenAIResponsesImageModel(decoded, upstreamModel); err != nil {
			ops.InternalSetOpsUpstreamError(c, http.StatusBadRequest, err.Error(), "")
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "message": err.Error(), "param": "model"}})
			return "", false, err
		}
		if hasOpenAIImageGenerationTool(decoded) {
			imageIntent = true
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] /responses image_generation request inbound_model=%s mapped_model=%s account_type=%s", p.view.Model, upstreamModel, account.Type)
		}
		if codexImageGenerationBridgeEnabled && applyCodexImageGenerationBridgeInstructions(decoded) {
			p.markDecodedModified()
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI] Added Codex image_generation bridge instructions")
		}
	} else if imageGenerationAllowed && imageIntent && openAIRequestBodyHasImageGenerationDeclaration(p.body) {
		// 完整 image_generation tool 只做 raw 计费读取，校验/桥接/旧字段迁移命中时才展开大 input map。
		logger.LegacyPrintf("service.openai_gateway", "[OpenAI] /responses image_generation request inbound_model=%s mapped_model=%s account_type=%s", p.view.Model, upstreamModel, account.Type)
	}

	if isCodexSparkModel(upstreamModel) && openAIRequestBodyMayContainImageInput(p.body) {
		decoded, decodeErr := p.decode(c)
		if decodeErr != nil {
			return "", false, decodeErr
		}
		if err := validateCodexSparkInput(decoded, upstreamModel); err != nil {
			ops.InternalSetOpsUpstreamError(c, http.StatusBadRequest, err.Error(), "")
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "message": err.Error(), "param": "input"}})
			return "", false, err
		}
	}

	// gpt-5.3-codex-spark also rejects the image_generation tool (HTTP 400,
	// param=tools). Strip it here so both APIKey and OAuth /responses paths are
	// covered regardless of the image-generation feature gate.
	if isCodexSparkModel(upstreamModel) && openAIRequestBodyHasImageGenerationDeclaration(p.body) {
		decoded, decodeErr := p.decode(c)
		if decodeErr != nil {
			return "", false, decodeErr
		}
		if stripCodexSparkImageGenerationTools(decoded) {
			p.markDecodedModified()
		}
	}

	return upstreamModel, imageIntent, nil
}

func (s *OpenAIGatewayService) normalizeOpenAIResponsesTransportFields(ctx context.Context, c *gin.Context, account *domain.Account, p *openAIResponsesPayload, upstreamModel string, isCodexCLI bool, transport domain.OpenAIUpstreamTransport) error {
	if !SupportsVerbosity(upstreamModel) && gjson.GetBytes(p.body, "text.verbosity").Exists() {
		p.deletePatch("text.verbosity")
	}

	if !isCodexCLI {
		maxOutputTokens := gatewayprotocol.OpenAIRequestBodyField(c, p.body, "max_output_tokens")
		if maxOutputTokens.Exists() {
			switch account.Platform {
			case domain.PlatformOpenAI:
				// Preserve Responses-native output limits unless the selected upstream
				// explicitly rejects the field in the bounded HTTP retry loop below.
			case domain.PlatformAnthropic:
				decoded, decodeErr := p.decode(c)
				if decodeErr != nil {
					return decodeErr
				}
				delete(decoded, "max_output_tokens")
				if _, hasMaxTokens := decoded["max_tokens"]; !hasMaxTokens && maxOutputTokens.Type != gjson.Null {
					decoded["max_tokens"] = maxOutputTokens.Value()
				}
				p.markDecodedModified()
			case domain.PlatformGemini:
				p.deletePatch("max_output_tokens")
			default:
				p.deletePatch("max_output_tokens")
			}
		}
		// /v1/responses 的规范输出上限字段是 max_output_tokens；部分客户端仍按
		// Chat Completions 习惯发送 max_tokens，兼容 Responses 上游会拒绝该字段（#4417）。
		// 仅对 OpenAI 平台归一化：Anthropic 合法使用 max_tokens，其 max_output_tokens
		// 反向转换已在上方 switch 中处理。
		if account.Platform == domain.PlatformOpenAI {
			if maxTokens := gatewayprotocol.OpenAIRequestBodyField(c, p.body, "max_tokens"); maxTokens.Exists() {
				if (!maxOutputTokens.Exists() || maxOutputTokens.Type == gjson.Null) && maxTokens.Type != gjson.Null && !gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) {
					p.setPatch("max_output_tokens", maxTokens.Value())
				}
				p.deletePatch("max_tokens")
			}
		}
		if gatewayprotocol.OpenAIRequestBodyField(c, p.body, "max_completion_tokens").Exists() && (account.Type == domain.AccountTypeAPIKey || account.Platform != domain.PlatformOpenAI) {
			p.deletePatch("max_completion_tokens")
		}
		for _, unsupportedField := range []string{"prompt_cache_retention", "safety_identifier", "prompt_cache_options"} {
			if gatewayprotocol.OpenAIRequestBodyField(c, p.body, unsupportedField).Exists() {
				p.deletePatch(unsupportedField)
			}
		}
	}
	if codexContinuationRequiresExactConnection(c) && transport != domain.OpenAIUpstreamTransportResponsesWebsocketV2 {
		return newCodexContinuationTerminalError(
			"Codex incremental continuation requires its original upstream WebSocket connection",
			nil,
		)
	}
	if transport != domain.OpenAIUpstreamTransportResponsesWebsocketV2 &&
		gatewayprotocol.OpenAIRequestBodyField(c, p.body, "previous_response_id").Exists() && !codexContinuationRecoveryForbidden(c) {
		p.deletePatch("previous_response_id")
	}
	if openAIRequestBodyMayContainEmptyBase64InputImage(p.body) {
		decoded, decodeErr := p.decode(c)
		if decodeErr != nil {
			return decodeErr
		}
		if sanitizeEmptyBase64InputImagesInOpenAIRequestBodyMap(decoded) {
			p.markDecodedModified()
		}
	}

	rawTier := p.view.ServiceTier
	if forcedTier := OpenAIGroupForcedServiceTier(ctx, account, upstreamModel); forcedTier != "" {
		if rawTier != forcedTier {
			p.setPatch("service_tier", forcedTier)
		}
		rawTier = forcedTier
	}
	if rawTier != "" {
		if normTier := normalizedOpenAIServiceTierValue(rawTier); normTier != "" {
			action, errMsg := s.evaluateOpenAIFastPolicy(ctx, account, upstreamModel, normTier)
			switch action {
			case appsettings.BetaPolicyActionBlock:
				msg := errMsg
				if msg == "" {
					msg = fmt.Sprintf("openai service_tier=%s is not allowed for model %s", normTier, upstreamModel)
				}
				blocked := &OpenAIFastBlockedError{Message: msg}
				WriteOpenAIFastPolicyBlockedResponse(c, blocked)
				return blocked
			case appsettings.BetaPolicyActionFilter:
				p.deletePatch("service_tier")
			case appsettings.OpenAIFastPolicyActionForcePriority:
				if rawTier != appsettings.OpenAIFastTierPriority {
					p.setPatch("service_tier", appsettings.OpenAIFastTierPriority)
				}
			default:
				if normTier != rawTier {
					p.setPatch("service_tier", normTier)
				}
			}
		}
	}

	return nil
}

func (p *openAIResponsesPayload) commit(c *gin.Context) error {
	if p.modified {
		if p.view.HasPatches() {
			if patchedBody, patchErr := p.view.ApplyPatches(); patchErr == nil {
				p.body = patchedBody
				p.view = NewOpenAIRequestView(p.body)
				p.decoded = nil
				p.modified = false
			}
		}
		if p.modified {
			decoded, decodeErr := p.decode(c)
			if decodeErr != nil {
				return decodeErr
			}
			var marshalErr error
			p.body, marshalErr = gatewayprotocol.MarshalOpenAIUpstreamJSON(decoded)
			if marshalErr != nil {
				return fmt.Errorf("serialize request body: %w", marshalErr)
			}
			p.view = NewOpenAIRequestView(p.body)
		}
	}

	return nil
}

// openAIResponsesPayload keeps raw patches lazy until a stage needs a decoded map.
type openAIResponsesPayload struct {
	body     []byte
	view     openAIRequestView
	decoded  map[string]any
	modified bool
}

func (p *openAIResponsesPayload) decode(c *gin.Context) (map[string]any, error) {
	if p.view.HasPatches() {
		patchedBody, patchErr := p.view.ApplyPatches()
		if patchErr != nil {
			return nil, patchErr
		}
		p.body = patchedBody
		p.view = NewOpenAIRequestView(p.body)
		p.decoded = nil
		p.modified = false
	}
	if p.decoded != nil {
		return p.decoded, nil
	}
	decoded, decodeErr := p.view.Decode(c)
	if decodeErr != nil {
		return nil, decodeErr
	}
	p.decoded = decoded
	return p.decoded, nil
}

func (p *openAIResponsesPayload) setPatch(path string, value any) {
	p.modified = true
	if p.view.patchesDisabled {
		if p.decoded != nil {
			setOpenAIRequestMapPath(p.decoded, path, value)
		}
		return
	}
	p.view.MarkPatchSet(path, value)
}

func (p *openAIResponsesPayload) deletePatch(path string) {
	p.modified = true
	if p.view.patchesDisabled {
		if p.decoded != nil {
			deleteOpenAIRequestMapPath(p.decoded, path)
		}
		return
	}
	p.view.MarkPatchDelete(path)
}

func (p *openAIResponsesPayload) markDecodedModified() {
	p.modified = true
	p.view.DisablePatches()
}

// Only explicit conversation headers can seed an absent key. Use the
// credential owner's namespace as well as the inbound API key.
func responsesHeaderPromptCacheKey(c *gin.Context, account *domain.Account, apiKeyID int64) string {
	if apiKeyID <= 0 || c == nil || GetOpenAIClientTransport(c) != OpenAIClientTransportHTTP || c.Request == nil || c.Request.URL == nil ||
		!strings.HasSuffix(strings.TrimRight(c.Request.URL.Path, "/"), "/responses") {
		return ""
	}
	session := SanitizeSessionID(gatewayprotocol.ExplicitOpenAIHeaderSessionID(c))
	if session == "" {
		return ""
	}
	return deriveCodexStableUUID(fmt.Sprintf("sub2api:responses-cache:v1:%d:%q:%s", apiKeyID, account.CodexVirtualClientKey(), session))
}
