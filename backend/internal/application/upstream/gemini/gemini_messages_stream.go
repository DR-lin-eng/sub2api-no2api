package gemini

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/gin-gonic/gin"
)

func (s *GeminiMessagesCompatService) handleStreamingResponse(c *gin.Context, resp *http.Response, startTime time.Time, originalModel string) (*geminiStreamResult, error) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		return nil, errors.New("streaming not supported")
	}

	writer := &geminiStreamWriteTracker{Writer: c.Writer}
	messageID := generateAnthropicMsgID()
	messageStart := map[string]any{
		"type": "message_start",
		"message": map[string]any{
			"id":            messageID,
			"type":          "message",
			"role":          "assistant",
			"model":         originalModel,
			"content":       []any{},
			"stop_reason":   nil,
			"stop_sequence": nil,
			"usage": map[string]any{
				"input_tokens":  0,
				"output_tokens": 0,
			},
		},
	}
	writeSSE(writer, "message_start", messageStart)
	flusher.Flush()
	if writer.err != nil {
		return &geminiStreamResult{usage: &domain.ClaudeUsage{}, clientDisconnect: true}, nil
	}

	var firstTokenMs *int
	var usage domain.ClaudeUsage
	finishReason := ""
	finished := false
	sawToolUse := false

	nextBlockIndex := 0
	openBlockIndex := -1
	openBlockType := ""
	var seenText geminiTextDelta
	var seenThought geminiTextDelta
	openToolIndex := -1
	openToolID := ""
	openToolName := ""
	var toolBoundary geminiToolCallBoundary
	var seenToolJSON geminiTextDelta
	var grounding geminiGroundingAccumulator
	var counters gatewayprotocol.GeminiUsageCounters

	reader := newBoundedSSELineReader(resp.Body, s.cfg)
	for {
		line, err := reader.ReadLineString()
		if err != nil && !errors.Is(err, io.EOF) {
			if geminiStreamAbortedWithBillableOutput(c, err, &usage) {
				return &geminiStreamResult{usage: &usage, firstTokenMs: firstTokenMs, clientDisconnect: true, finished: finished}, nil
			}
			return nil, fmt.Errorf("stream read error: %w", err)
		}

		if !strings.HasPrefix(line, "data:") {
			if errors.Is(err, io.EOF) {
				break
			}
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			if errors.Is(err, io.EOF) {
				break
			}
			continue
		}

		unwrappedBytes, err := unwrapGeminiResponse([]byte(payload))
		if err != nil {
			continue
		}
		observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c)
		if observer == nil {
			observer = gatewayprotocol.BeginUpstreamResponseModelObservation(c)
		}
		observer.ObserveGemini(unwrappedBytes)
		observeGeminiImageOutputs(c, unwrappedBytes)

		var geminiResp map[string]any
		if err := json.Unmarshal(unwrappedBytes, &geminiResp); err != nil {
			continue
		}

		grounding.Observe(geminiResp)
		if fr := gatewayprotocol.ExtractGeminiFinishReason(geminiResp); fr != "" {
			finishReason = fr
		}

		if u := counters.Observe(unwrappedBytes); u != nil {
			usage = *u
		}

		parts := gatewayprotocol.ExtractGeminiParts(geminiResp)
		for _, part := range parts {
			if text, ok := part["text"].(string); ok && isGeminiThoughtPart(part) {
				delta := seenThought.next(text)
				if delta == "" {
					continue
				}
				if openToolIndex >= 0 {
					writeSSE(writer, "content_block_stop", map[string]any{"type": "content_block_stop", "index": openToolIndex})
					openToolIndex = -1
					openToolName = ""
					seenToolJSON.reset()
					toolBoundary = geminiToolCallBoundary{}
				}
				if openBlockType != "thinking" {
					if openBlockIndex >= 0 {
						writeSSE(writer, "content_block_stop", map[string]any{"type": "content_block_stop", "index": openBlockIndex})
					}
					openBlockType = "thinking"
					openBlockIndex = nextBlockIndex
					nextBlockIndex++
					writeSSE(writer, "content_block_start", map[string]any{
						"type": "content_block_start", "index": openBlockIndex,
						"content_block": map[string]any{"type": "thinking", "thinking": "", "signature": ""},
					})
				}
				if firstTokenMs == nil {
					ms := int(time.Since(startTime).Milliseconds())
					firstTokenMs = &ms
				}
				writeSSE(writer, "content_block_delta", map[string]any{
					"type": "content_block_delta", "index": openBlockIndex,
					"delta": map[string]any{"type": "thinking_delta", "thinking": delta},
				})
				flusher.Flush()
				continue
			}
			if text, ok := part["text"].(string); ok && text != "" {
				// Close an open tool_use block before starting text, mirroring
				// the functionCall branch (which closes open text blocks) and
				// the chat-completions sibling's closeOpenTool(). Otherwise a
				// tool→text sequence keeps the tool_use block open while the
				// text block starts, emitting overlapping Anthropic content
				// blocks that violate the SSE contract.
				if openToolIndex >= 0 {
					writeSSE(writer, "content_block_stop", map[string]any{
						"type":  "content_block_stop",
						"index": openToolIndex,
					})
					openToolIndex = -1
					openToolName = ""
					seenToolJSON.reset()
					toolBoundary = geminiToolCallBoundary{}
				}

				delta := seenText.next(text)
				if delta == "" {
					continue
				}

				if openBlockType != "text" {
					if openBlockIndex >= 0 {
						writeSSE(writer, "content_block_stop", map[string]any{
							"type":  "content_block_stop",
							"index": openBlockIndex,
						})
					}
					openBlockType = "text"
					openBlockIndex = nextBlockIndex
					nextBlockIndex++
					writeSSE(writer, "content_block_start", map[string]any{
						"type":  "content_block_start",
						"index": openBlockIndex,
						"content_block": map[string]any{
							"type": "text",
							"text": "",
						},
					})
				}

				if firstTokenMs == nil {
					ms := int(time.Since(startTime).Milliseconds())
					firstTokenMs = &ms
				}
				writeSSE(writer, "content_block_delta", map[string]any{
					"type":  "content_block_delta",
					"index": openBlockIndex,
					"delta": map[string]any{
						"type": "text_delta",
						"text": delta,
					},
				})
				flusher.Flush()
				continue
			}

			if fc, ok := part["functionCall"].(map[string]any); ok && fc != nil {
				name, _ := fc["name"].(string)
				if strings.TrimSpace(name) == "" {
					name = "tool"
				}

				// Close any open text block before tool_use.
				if openBlockIndex >= 0 {
					writeSSE(writer, "content_block_stop", map[string]any{
						"type":  "content_block_stop",
						"index": openBlockIndex,
					})
					openBlockIndex = -1
					openBlockType = ""
				}

				// If we receive streamed tool args in pieces, keep a single tool block open and emit deltas.
				argsJSONText := geminiToolCallArgsJSON(fc["args"])
				if openToolIndex >= 0 && toolBoundary.startsNewBlock(openToolName, seenToolJSON.seen.String(), argsJSONText, fc) {
					writeSSE(writer, "content_block_stop", map[string]any{
						"type":  "content_block_stop",
						"index": openToolIndex,
					})
					openToolIndex = -1
					openToolName = ""
					seenToolJSON.reset()
					toolBoundary = geminiToolCallBoundary{}
				}

				if openToolIndex < 0 {
					openToolID = "toolu_" + randomHex(8)
					openToolIndex = nextBlockIndex
					openToolName = name
					nextBlockIndex++
					sawToolUse = true

					writeSSE(writer, "content_block_start", map[string]any{
						"type":  "content_block_start",
						"index": openToolIndex,
						"content_block": map[string]any{
							"type":  "tool_use",
							"id":    openToolID,
							"name":  name,
							"input": map[string]any{},
						},
					})
				}

				delta := seenToolJSON.next(argsJSONText)
				toolBoundary.observe(fc)
				if delta != "" {
					writeSSE(writer, "content_block_delta", map[string]any{
						"type":  "content_block_delta",
						"index": openToolIndex,
						"delta": map[string]any{
							"type":         "input_json_delta",
							"partial_json": delta,
						},
					})
				}
				flusher.Flush()
			}
		}

		if writer.err != nil {
			return &geminiStreamResult{usage: &usage, firstTokenMs: firstTokenMs, clientDisconnect: true, finished: finished}, nil
		}
		finished = finishReason != ""

		// Process the final unterminated line at EOF as well.
		if errors.Is(err, io.EOF) {
			break
		}
	}

	groundingInfo := grounding.Build()
	if groundingInfo != nil && openBlockType == "text" && openBlockIndex >= 0 {
		for _, citation := range geminiGroundingToAnthropicCitations(groundingInfo) {
			writeSSE(c.Writer, "content_block_delta", map[string]any{
				"type":  "content_block_delta",
				"index": openBlockIndex,
				"delta": map[string]any{
					"type":     "citations_delta",
					"citation": citation,
				},
			})
		}
	}

	if openBlockIndex >= 0 {
		writeSSE(writer, "content_block_stop", map[string]any{
			"type":  "content_block_stop",
			"index": openBlockIndex,
		})
	}
	if openToolIndex >= 0 {
		writeSSE(writer, "content_block_stop", map[string]any{
			"type":  "content_block_stop",
			"index": openToolIndex,
		})
	}
	if groundingInfo != nil {
		for _, block := range geminiGroundingToAnthropicBlocks(groundingInfo) {
			idx := nextBlockIndex
			nextBlockIndex++
			writeSSE(c.Writer, "content_block_start", map[string]any{
				"type":          "content_block_start",
				"index":         idx,
				"content_block": block,
			})
			writeSSE(c.Writer, "content_block_stop", map[string]any{
				"type":  "content_block_stop",
				"index": idx,
			})
		}
	}

	stopReason := mapGeminiFinishReasonToClaudeStopReason(finishReason)
	if sawToolUse {
		stopReason = "tool_use"
	}

	usageObj := map[string]any{
		"output_tokens": usage.OutputTokens,
	}
	if usage.InputTokens > 0 || usage.CacheReadInputTokens > 0 {
		usageObj["input_tokens"] = usage.InputTokens
	}
	if usage.CacheReadInputTokens > 0 {
		usageObj["cache_read_input_tokens"] = usage.CacheReadInputTokens
	}
	writeSSE(writer, "message_delta", map[string]any{
		"type": "message_delta",
		"delta": map[string]any{
			"stop_reason":   stopReason,
			"stop_sequence": nil,
		},
		"usage": usageObj,
	})
	writeSSE(writer, "message_stop", map[string]any{
		"type": "message_stop",
	})
	flusher.Flush()

	return &geminiStreamResult{usage: &usage, firstTokenMs: firstTokenMs, clientDisconnect: writer.err != nil, finished: finished}, nil
}
