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
	var err error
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
	if u.account.Platform == domain.PlatformGrok {
		grokCacheSeedPayload = firstPayload.payloadRaw
	}
	var historyBudget openAIWSBridgeHistoryBudget
	defer historyBudget.reset()
	historyUnavailable := false
	failoverHistoryUnavailable := false
	var bridgeReplayInput []json.RawMessage
	bridgeReplayInputExists := false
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
				turnAccountFailoverInput, turnAccountFailoverInputExists = openaiws.MergeOpenAIWSReplayInput(
					bridgeAccountFailoverInput, bridgeAccountFailoverInputExists, items, exists, needsBridgeReplay,
				)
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
			grokCacheIdentity, err = openaiws.ResolveGrokWSCacheIdentity(
				u.c,
				u.account,
				grokCacheSeedPayload,
				currentBridgePayload.payloadRaw,
				currentBridgePayload.originalModel,
			)
			if err != nil {
				return fmt.Errorf("resolve Grok websocket cache identity: %w", err)
			}
		}
		stopBridgeKeepalive := openaiws.StartOpenAIWSIngressClientPing(
			u.ctx,
			u.clientConn,
			u.service.openAIWSHTTPBridgeKeepaliveInterval(currentBridgePayload.imageBillingModel != ""),
		)
		replayCollector := &openAIWSToolCallReplayCollector{
			budget: &historyBudget, disabled: historyUnavailable, allTruncated: failoverHistoryUnavailable,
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
				if !retrySafe {
					retryPayload = nil
				}
				return openaiws.NewOpenAIWSCurrentTurnFailoverError(bridgeErr, retryPayload)
			}
			return bridgeErr
		}
		if result == nil {
			return errors.New("websocket http bridge turn result is nil")
		}
		if result.SucceededForScheduling() {
			u.service.completeCodexSimulationSuccess(u.ctx, u.c, u.account, strings.TrimSpace(result.RequestID), "")
		}
		if replayCollector.toolOverflow {
			historyUnavailable = true
			bridgeReplayInput, bridgeAccountFailoverInput = nil, nil
			bridgeReplayInputExists, bridgeAccountFailoverInputExists = false, false
			historyBudget.reset()
		} else if !historyUnavailable {
			bridgeReplayInput = append(turnReplayInput, result.WsReplayInput...)
			bridgeReplayInputExists = turnReplayInputExists || result.WsReplayInputExists
			failoverHistoryUnavailable = failoverHistoryUnavailable || replayCollector.allTruncated
			if failoverHistoryUnavailable {
				bridgeAccountFailoverInput, bridgeAccountFailoverInputExists = nil, false
			} else {
				bridgeAccountFailoverInput = append(turnAccountFailoverInput, result.WsAccountFailoverReplayInput...)
				bridgeAccountFailoverInputExists = turnAccountFailoverInputExists || len(result.WsAccountFailoverReplayInput) > 0
			}
		}
		if bridgeTurnState := strings.TrimSpace(result.ResponseHeaders.Get(openaiws.OpenAIWSTurnStateHeader)); bridgeTurnState != "" {
			// Keep this connection's state local, while account affinity remains shared.
			u.turnState = bridgeTurnState
		}
		responseID := strings.TrimSpace(result.RequestID)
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
