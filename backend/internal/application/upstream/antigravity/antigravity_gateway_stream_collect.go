package antigravity

import (
	"bufio"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"

	"github.com/gin-gonic/gin"
)

// collectClaudeStreamResponse collects a Gemini stream for a non-streaming
// Claude-compatible client while keeping accumulated payload and tool state bounded.
func (s *AntigravityGatewayService) collectClaudeStreamResponse(
	c *gin.Context,
	resp *http.Response,
	startTime time.Time,
	originalModel string,
) ([]byte, *gatewayprotocol.AntigravityStreamResult, error) {
	body, result, err := s.collectClaudeStreamResponseWithLimitsAndObserver(c, resp, startTime, originalModel, defaultAntigravityStreamLimits())
	if err == nil && result != nil && gatewayprotocol.IsClaudeModelName(originalModel) {
		gatewayprotocol.MarkClaudeRefusalPayload(c, domain.PlatformAntigravity, body, result.Usage)
	}
	return body, result, err
}

func (s *AntigravityGatewayService) collectClaudeStreamResponseWithLimits(
	resp *http.Response,
	startTime time.Time,
	originalModel string,
	limits antigravityStreamLimits,
) ([]byte, *gatewayprotocol.AntigravityStreamResult, error) {
	return s.collectClaudeStreamResponseWithLimitsAndObserver(nil, resp, startTime, originalModel, limits)
}

func (s *AntigravityGatewayService) collectClaudeStreamResponseWithLimitsAndObserver(
	c *gin.Context,
	resp *http.Response,
	startTime time.Time,
	originalModel string,
	limits antigravityStreamLimits,
) ([]byte, *gatewayprotocol.AntigravityStreamResult, error) {
	var observer *gatewayprotocol.UpstreamResponseModelObserver
	if c != nil {
		observer = gatewayprotocol.UpstreamResponseModelObserverFromContext(c)
		if observer == nil {
			observer = gatewayprotocol.BeginUpstreamResponseModelObservation(c)
		}
	}
	maxLineSize := appbilling.DefaultMaxLineSize
	if s.settingService != nil && s.settingService.RuntimeConfig() != nil && s.settingService.RuntimeConfig().Gateway.MaxLineSize > 0 {
		maxLineSize = s.settingService.RuntimeConfig().Gateway.MaxLineSize
	}
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(resp.Body, maxLineSize)

	var firstTokenMs *int
	var last map[string]any
	var lastWithParts map[string]any
	var collectedParts []map[string]any
	var meaningfulResponse bool
	var usageCounters gatewayprotocol.GeminiUsageCounters
	var cumulativeUsage *domain.ClaudeUsage
	budget := newAntigravityStreamBudget(limits)

	streamInterval := time.Duration(0)
	if s.settingService != nil && s.settingService.RuntimeConfig() != nil && s.settingService.RuntimeConfig().Gateway.StreamDataIntervalTimeout > 0 {
		streamInterval = time.Duration(s.settingService.RuntimeConfig().Gateway.StreamDataIntervalTimeout) * time.Second
	}
	pump := gatewayprotocol.StartSSELinePump(scanner, scanBuf, streamInterval > 0)
	defer pump.Stop()
	events := pump.Events()

	var intervalTicker *time.Ticker
	if streamInterval > 0 {
		intervalTicker = time.NewTicker(streamInterval)
		defer intervalTicker.Stop()
	}
	var intervalCh <-chan time.Time
	if intervalTicker != nil {
		intervalCh = intervalTicker.C
	}

	for {
		select {
		case event, open := <-events:
			if !open {
				return s.finishCollectedClaudeStream(last, lastWithParts, collectedParts, meaningfulResponse, firstTokenMs, originalModel, cumulativeUsage)
			}
			if event.Err != nil {
				if errors.Is(event.Err, bufio.ErrTooLong) {
					logger.LegacyPrintf("service.antigravity_gateway", "SSE line too long (antigravity claude non-stream): max_size=%d error=%v", maxLineSize, event.Err)
				}
				return nil, nil, event.Err
			}

			trimmed := strings.TrimRight(event.Line, "\r\n")
			if !strings.HasPrefix(trimmed, "data:") {
				continue
			}
			payload := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
			if payload == "" || payload == "[DONE]" {
				continue
			}
			inner, parseErr := s.unwrapV1InternalResponse([]byte(payload))
			if parseErr != nil {
				continue
			}
			observer.ObserveGemini(inner)
			if observed := usageCounters.Observe(inner); observed != nil {
				cumulativeUsage = observed
			}

			var parsed map[string]any
			if err := jsonx.Unmarshal(inner, &parsed); err != nil {
				continue
			}
			// A terminal error can have no parts or be followed by usage-only frames.
			if gatewayprotocol.ExtractGeminiFinishReason(parsed) == "MALFORMED_FUNCTION_CALL" {
				return nil, nil, antigravity.ErrMalformedFunctionCall
			}
			parts := gatewayprotocol.ExtractGeminiParts(parsed)
			eventMeaningful := len(parts) > 0 || strings.TrimSpace(gatewayprotocol.ExtractGeminiFinishReason(parsed)) != ""
			if err := budget.observeEvent(
				len(inner),
				antigravityGeminiToolArgumentBytes(parts),
				!meaningfulResponse && !eventMeaningful,
			); err != nil {
				return nil, nil, antigravityStreamLimitFailoverError(err)
			}

			last = parsed
			if len(parts) > 0 {
				lastWithParts = parsed
				collectedParts = append(collectedParts, parts...)
			}
			if eventMeaningful {
				meaningfulResponse = true
				budget.releasePending()
				if firstTokenMs == nil {
					ms := int(time.Since(startTime).Milliseconds())
					firstTokenMs = &ms
				}
			}

		case <-intervalCh:
			lastRead := time.Unix(0, pump.LastReadAt())
			if time.Since(lastRead) < streamInterval {
				continue
			}
			logger.LegacyPrintf("service.antigravity_gateway", "Stream data interval timeout (antigravity claude non-stream)")
			return nil, nil, fmt.Errorf("stream data interval timeout")
		}
	}
}

func (s *AntigravityGatewayService) finishCollectedClaudeStream(
	last map[string]any,
	lastWithParts map[string]any,
	collectedParts []map[string]any,
	meaningfulResponse bool,
	firstTokenMs *int,
	originalModel string,
	cumulativeUsage *domain.ClaudeUsage,
) ([]byte, *gatewayprotocol.AntigravityStreamResult, error) {
	if !meaningfulResponse {
		logger.LegacyPrintf("service.antigravity_gateway", "[antigravity-Forward] warning: empty stream response (claude non-stream), triggering failover")
		return nil, nil, &domain.UpstreamFailoverError{
			StatusCode:             http.StatusBadGateway,
			ResponseBody:           []byte(`{"error":"empty stream response from upstream"}`),
			RetryableOnSameAccount: true,
		}
	}

	finalResponse := gatewayprotocol.PickGeminiCollectResult(last, lastWithParts)
	if len(collectedParts) > 0 {
		finalResponse = MergeCollectedPartsToResponse(finalResponse, collectedParts)
	}
	geminiBody, err := jsonx.Marshal(finalResponse)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to marshal gemini response: %w", err)
	}
	claudeResp, antigravityUsage, err := antigravity.TransformGeminiToClaude(geminiBody, originalModel)
	if err != nil {
		logger.LegacyPrintf("service.antigravity_gateway", "[antigravity-Forward] transform_error error=%v body=%s", err, string(geminiBody))
		return nil, nil, fmt.Errorf("failed to parse upstream response: %w", err)
	}
	usage := &domain.ClaudeUsage{
		InputTokens:              antigravityUsage.InputTokens,
		OutputTokens:             antigravityUsage.OutputTokens,
		ReasoningTokens:          antigravityUsage.ReasoningTokens,
		CacheCreationInputTokens: antigravityUsage.CacheCreationInputTokens,
		CacheReadInputTokens:     antigravityUsage.CacheReadInputTokens,
		ImageOutputTokens:        antigravityUsage.ImageOutputTokens,
	}
	if cumulativeUsage != nil {
		usage = cumulativeUsage
	}

	return claudeResp, &gatewayprotocol.AntigravityStreamResult{Usage: usage, FirstTokenMs: firstTokenMs}, nil
}
