package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	coderws "github.com/coder/websocket"
)

func (s *OpenAIGatewayService) openAIWSHTTPBridgeKeepaliveInterval(imageIntent bool) time.Duration {
	if s == nil || s.cfg == nil {
		return 0
	}
	seconds := s.cfg.Gateway.StreamKeepaliveInterval
	if imageIntent && s.cfg.Gateway.ImageStreamKeepaliveInterval > 0 {
		seconds = s.cfg.Gateway.ImageStreamKeepaliveInterval
	}
	if seconds <= 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

func (u *openAIWSIngressSession) relayHTTP(firstPayload openAIWSClientPayload) error {
	bridgeThreshold, bridgeThresholdSource := u.service.openAIWSHTTPBridgeThreshold(u.account)
	openaiws.LogOpenAIWSModeInfo(
		"ingress_ws_http_bridge_start account_id=%d account_type=%s payload_bytes=%d threshold_bytes=%d threshold_source=%s has_session_hash=%v store_disabled=%v",
		u.account.ID,
		u.account.Type,
		firstPayload.payloadBytes,
		bridgeThreshold,
		bridgeThresholdSource,
		u.sessionHash != "",
		u.storeDisabled,
	)
	currentBridgePayload := firstPayload
	// Keep the first turn as the stable conversation seed. The mapped model
	// is resolved again for each turn below so an in-connection model switch
	// cannot reuse another model's upstream cache identity.
	var grokCacheSeedPayload []byte
	var cachedModel, cachedIdentity string
	var seedReady bool
	if u.account.Platform == domain.PlatformGrok {
		grokCacheSeedPayload = firstPayload.payloadRaw
	}
	var historyBudget openAIWSBridgeHistoryBudget
	defer historyBudget.reset()
	historyUnavailable := false
	failoverHistoryUnavailable := false
	var bridgeReplayInput []json.RawMessage
	bridgeReplayInputExists := false
	bridgeLastResponseID := ""
	lastBridgeWindowID := ""
	var bridgeAccountFailoverInput []json.RawMessage
	bridgeAccountFailoverInputExists := false
	for turn := 1; ; turn++ {
		if turn > 1 && u.hooks != nil && u.hooks.BeforeRequest != nil {
			if err := u.hooks.BeforeRequest(turn, currentBridgePayload.payloadRaw, currentBridgePayload.originalModel); err != nil {
				return err
			}
		}
		if u.hooks != nil && u.hooks.BeforeTurn != nil {
			if err := u.hooks.BeforeTurn(turn); err != nil {
				return err
			}
		}
		if u.turnState != "" && u.c != nil && u.c.Request != nil {
			u.c.Request.Header.Set(openaiws.OpenAIWSTurnStateHeader, u.turnState)
		}
		boundaryPayload, boundary, err := openaiws.NormalizeOpenAIWSContextWindowBoundary(currentBridgePayload.payloadRaw, currentBridgePayload.clientWindowID, lastBridgeWindowID)
		if err != nil {
			return fmt.Errorf("normalize bridge context window: %w", err)
		}
		if boundary.Changed {
			if boundary.PreviousResponseIDRemoved {
				requestedEffort := currentBridgePayload.requestedReasoningEffort
				parsed, err := u.parseClientPayload(turn, boundaryPayload)
				if err != nil {
					return err
				}
				currentBridgePayload = parsed
				if requestedEffort != nil {
					currentBridgePayload.requestedReasoningEffort = requestedEffort
				}
				boundaryPayload = parsed.payloadRaw
			}
			currentBridgePayload.payloadRaw, currentBridgePayload.payloadBytes = boundaryPayload, len(boundaryPayload)
			currentBridgePayload.previousResponseID = ""
			bridgeReplayInput, bridgeAccountFailoverInput = nil, nil
			bridgeReplayInputExists, bridgeAccountFailoverInputExists = false, false
			historyUnavailable, failoverHistoryUnavailable = false, false
			bridgeLastResponseID = ""
			historyBudget.reset()
		}
		bridgePayloadRaw := currentBridgePayload.payloadRaw
		bridgePayloadBytes := currentBridgePayload.payloadBytes
		toolOutputCoverage := gatewayprotocol.AnalyzeToolCallOutputContextCoverageBytes(currentBridgePayload.payloadRaw)
		needsBridgeReplay := currentBridgePayload.previousResponseID != "" ||
			(toolOutputCoverage.HasFunctionCallOutput && !toolOutputCoverage.ContextCoversAllCallIDs)
		if !needsBridgeReplay {
			bridgeReplayInput, bridgeAccountFailoverInput = nil, nil
			bridgeReplayInputExists, bridgeAccountFailoverInputExists = false, false
			historyUnavailable, failoverHistoryUnavailable = false, false
			historyBudget.reset()
		}
		if !historyUnavailable && !historyBudget.reserveInput(bridgePayloadRaw) {
			historyUnavailable = true
		}
		if needsBridgeReplay && historyUnavailable {
			return openAIWSBridgeHistoryCloseError()
		}
		if parent := currentBridgePayload.previousResponseID; parent != "" {
			local := parent == bridgeLastResponseID && bridgeReplayInputExists && len(bridgeReplayInput) > 0
			bound := false
			if turn == 1 && u.account.IsOpenAIApiKey() && !u.service.isOpenAIWSStoreDisabledInRequestRaw(currentBridgePayload.payloadRaw, u.account) && u.stateStore != nil {
				id, err := u.stateStore.GetResponseAccount(u.ctx, u.groupID, parent)
				bound = err == nil && id == u.account.ID
			}
			if !local && !bound && !u.account.IsGrok() {
				return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "previous_response_id cannot be resolved on this connection; resend full input without previous_response_id", nil)
			}
		}
		var turnReplayInput, turnAccountFailoverInput []json.RawMessage
		var turnReplayInputExists, turnAccountFailoverInputExists bool
		if !historyUnavailable {
			items, exists, inputErr := openaiws.OpenAIWSExtractNormalizedInputSequence(bridgePayloadRaw)
			if inputErr != nil {
				return fmt.Errorf("build websocket http bridge replay input: %w", inputErr)
			}
			turnReplayInput, turnReplayInputExists = openaiws.MergeOpenAIWSReplayInput(
				bridgeReplayInput, bridgeReplayInputExists, items, exists, needsBridgeReplay,
			)
			if !failoverHistoryUnavailable {
				if u.account.IsOpenAI() && needsBridgeReplay && toolOutputCoverage.HasFunctionCallOutput {
					turnAccountFailoverInput = openaiws.MergeOpenAIWSFailoverInput(bridgeAccountFailoverInput, items)
					turnAccountFailoverInputExists = bridgeAccountFailoverInputExists || exists
				} else {
					turnAccountFailoverInput, turnAccountFailoverInputExists = openaiws.MergeOpenAIWSReplayInput(
						bridgeAccountFailoverInput, bridgeAccountFailoverInputExists, items, exists, needsBridgeReplay,
					)
				}
			}
		}
		if needsBridgeReplay && turnReplayInputExists {
			updatedPayload, setInputErr := openaiws.SetOpenAIWSPayloadInputSequence(
				currentBridgePayload.payloadRaw,
				turnReplayInput,
				true,
			)
			if setInputErr != nil {
				return fmt.Errorf("set websocket http bridge replay input: %w", setInputErr)
			}
			bridgePayloadRaw = updatedPayload
			bridgePayloadBytes = len(updatedPayload)
			openaiws.LogOpenAIWSModeInfo(
				"ingress_ws_http_bridge_replay_input account_id=%d turn=%d input_items=%d previous_response_id_present=%v has_tool_output=%v",
				u.account.ID,
				turn,
				len(turnReplayInput),
				currentBridgePayload.previousResponseID != "",
				openaiws.OpenAIWSRawPayloadHasToolCallOutput(currentBridgePayload.payloadRaw),
			)
		}
		grokCacheIdentity := ""
		if u.account.Platform == domain.PlatformGrok {
			model := openaiws.ResolveGrokWSUpstreamModel(u.account, currentBridgePayload.payloadRaw, currentBridgePayload.originalModel)
			if !seedReady || model != cachedModel {
				cachedIdentity, err = openaiws.ResolveGrokWSCacheIdentity(
					u.c,
					u.account,
					grokCacheSeedPayload,
					currentBridgePayload.payloadRaw,
					currentBridgePayload.originalModel,
				)
				if err != nil {
					return fmt.Errorf("resolve Grok websocket cache identity: %w", err)
				}
				cachedModel, seedReady = model, true
			}
			grokCacheIdentity = cachedIdentity
		}
		stopBridgeKeepalive := openaiws.StartOpenAIWSIngressClientPing(
			u.ctx,
			u.clientConn,
			u.service.openAIWSHTTPBridgeKeepaliveInterval(currentBridgePayload.imageBillingModel != ""),
		)
		replayCollector := &openAIWSToolCallReplayCollector{
			budget: &historyBudget, disabled: historyUnavailable, allTruncated: failoverHistoryUnavailable,
			// Stateless persistent continuations need the original deadline,
			// clock events and encrypted reasoning, in output order.
			allOnly: u.account.IsOpenAIApiKey() && usesGPT63PersistentReasoning(bridgePayloadRaw, ""),
		}
		result, bridgeErr := u.service.proxyOpenAIWSHTTPBridgeTurnWithFingerprint(
			u.ctx,
			u.c,
			u.account,
			u.token,
			bridgePayloadRaw,
			bridgePayloadBytes,
			currentBridgePayload.originalModel,
			currentBridgePayload.imageBillingModel,
			currentBridgePayload.imageSizeTier,
			currentBridgePayload.imageInputSize,
			grokCacheIdentity,
			turn,
			currentBridgePayload.fingerprintIDs,
			replayCollector,
			u.writeClientMessage,
		)
		stopBridgeKeepalive()
		if result != nil {
			result.RequestedReasoningEffort = currentBridgePayload.requestedReasoningEffort
		}
		if u.hooks != nil && u.hooks.AfterTurn != nil {
			u.hooks.AfterTurn(turn, result, bridgeErr)
		}
		if bridgeErr != nil {
			var failoverErr *domain.UpstreamFailoverError
			if turn > 1 && errors.As(bridgeErr, &failoverErr) && failoverErr != nil {
				retryPayload, retrySafe, retryPayloadErr := openaiws.BuildOpenAIWSCurrentTurnRetryPayload(
					bridgePayloadRaw,
					turnAccountFailoverInput,
					turnAccountFailoverInputExists,
					currentBridgePayload.originalModel,
				)
				if retryPayloadErr != nil {
					return fmt.Errorf("build websocket current-turn failover payload: %w", retryPayloadErr)
				}
				if !retrySafe || (failoverErr.Reason == domain.OpenAICapacityShedReason && !openaiws.OpenAIWSHTTPReplaySafeBody(retryPayload)) {
					retryPayload = nil
				}
				if failoverErr.Reason == domain.OpenAICapacityShedReason && toolOutputCoverage.HasFunctionCallOutput &&
					(!openAIToolResultRetryAllowed(u.c, u.account) || !openAIToolResultTransientFailure(failoverErr.ResponseBody) ||
						!openAICompleteToolResultRequest(retryPayload)) {
					retryPayload = nil
				}
				return openaiws.NewOpenAIWSCurrentTurnFailoverError(bridgeErr, retryPayload)
			}
			return bridgeErr
		}
		if result == nil {
			return errors.New("websocket http bridge turn result is nil")
		}
		responseID := strings.TrimSpace(result.RequestID)
		if u.account.IsOpenAIOAuth() {
			responseID = result.ResponseID
		}
		if result.SucceededForScheduling() && responseID != "" {
			u.service.completeCodexSimulationSuccess(u.ctx, u.c, u.account, responseID, "")
		}
		if replayCollector.toolOverflow || (replayCollector.allOnly && replayCollector.allTruncated) || (u.account.IsOpenAIOAuth() && responseID == "") {
			historyUnavailable = true
			bridgeReplayInput, bridgeAccountFailoverInput = nil, nil
			bridgeReplayInputExists, bridgeAccountFailoverInputExists = false, false
			historyBudget.reset()
		} else if !historyUnavailable {
			output := result.WsReplayInput
			if replayCollector.allOnly {
				output = result.WsAccountFailoverReplayInput
			}
			alternateOutput := result.WsAccountFailoverReplayInput
			if u.account.IsOpenAI() && (result.UpstreamTerminalEvent == "response.completed" || result.UpstreamTerminalEvent == "response.done") {
				var compacted bool
				turnReplayInput, turnAccountFailoverInput, compacted = historyBudget.compact(turnReplayInput, turnAccountFailoverInput, alternateOutput)
				if compacted {
					output, alternateOutput = nil, nil
				}
			}
			bridgeReplayInput = append(turnReplayInput, output...)
			bridgeReplayInputExists = turnReplayInputExists || result.WsReplayInputExists || len(output) > 0
			failoverHistoryUnavailable = failoverHistoryUnavailable || replayCollector.allTruncated
			if failoverHistoryUnavailable {
				bridgeAccountFailoverInput, bridgeAccountFailoverInputExists = nil, false
			} else {
				bridgeAccountFailoverInput = append(turnAccountFailoverInput, alternateOutput...)
				bridgeAccountFailoverInputExists = turnAccountFailoverInputExists || len(result.WsAccountFailoverReplayInput) > 0
			}
		}
		if bridgeTurnState := strings.TrimSpace(result.ResponseHeaders.Get(openaiws.OpenAIWSTurnStateHeader)); bridgeTurnState != "" {
			// Keep this connection's state local, while account affinity remains shared.
			u.turnState = bridgeTurnState
		}
		if boundary.WindowID != "" {
			lastBridgeWindowID = boundary.WindowID
		}
		bridgeLastResponseID = ""
		if result.UpstreamTerminalEvent == "response.completed" || result.UpstreamTerminalEvent == "response.done" {
			bridgeLastResponseID = responseID
		}
		if responseID != "" && u.stateStore != nil {
			ttl := u.service.openAIWSResponseStickyTTL()
			openaiws.LogOpenAIWSBindResponseAccountWarn(u.groupID, u.account.ID, responseID, u.stateStore.BindResponseAccount(u.ctx, u.groupID, responseID, u.account.ID, ttl))
		}
		nextClientMessage, readErr := u.readClientMessage()
		if readErr != nil {
			if openaiws.IsOpenAIWSClientDisconnectError(readErr) {
				closeStatus, closeReason := openaiws.SummarizeOpenAIWSReadCloseError(readErr)
				openaiws.LogOpenAIWSModeInfo(
					"ingress_ws_http_bridge_client_closed account_id=%d close_status=%s close_reason=%s",
					u.account.ID,
					closeStatus,
					openaiws.TruncateOpenAIWSLogValue(closeReason, openaiws.OpenAIWSHeaderValueMaxLen),
				)
				return nil
			}
			return fmt.Errorf("read client websocket request: %w", readErr)
		}
		nextPayload, parseErr := u.parseClientPayload(turn+1, nextClientMessage)
		if parseErr != nil {
			return parseErr
		}
		currentBridgePayload = nextPayload
	}
}
