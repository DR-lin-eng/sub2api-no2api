package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type geminiStreamResult struct {
	usage            *ClaudeUsage
	firstTokenMs     *int
	clientDisconnect bool
	finished         bool
	deliveredImages  int
}

// handleNonStreamingResponse 转换非流式响应。renderWithAntigravity 为 true 时响应体由 antigravity 的非流式处理器渲染，
// 计费用量仍取自上游 usageMetadata。
func (s *GeminiMessagesCompatService) handleNonStreamingResponse(c *gin.Context, resp *http.Response, originalModel string, renderWithAntigravity bool) (*ClaudeUsage, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, s.writeClaudeError(c, http.StatusBadGateway, "upstream_error", "Failed to read upstream response")
	}

	unwrappedBody, err := unwrapGeminiResponse(body)
	if err != nil {
		return nil, s.writeClaudeError(c, http.StatusBadGateway, "upstream_error", "Failed to parse upstream response")
	}
	observer := upstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = beginUpstreamResponseModelObservation(c)
	}
	observer.ObserveGemini(unwrappedBody)
	observeGeminiImageOutputs(c, unwrappedBody)

	if renderWithAntigravity {
		claudeResp, _, err := antigravity.TransformGeminiToClaudeWithOptions(unwrappedBody, originalModel, geminiVertexResponseOptions)
		if err != nil {
			return nil, s.writeClaudeError(c, http.StatusBadGateway, "upstream_error", "Failed to parse upstream response")
		}
		c.Data(http.StatusOK, "application/json", claudeResp)
		usage := extractGeminiUsage(unwrappedBody)
		if usage == nil {
			usage = &ClaudeUsage{}
		}
		return usage, nil
	}

	var geminiResp map[string]any
	if err := jsonx.Unmarshal(unwrappedBody, &geminiResp); err != nil {
		return nil, s.writeClaudeError(c, http.StatusBadGateway, "upstream_error", "Failed to parse upstream response")
	}

	claudeResp, usage := convertGeminiToClaudeMessage(geminiResp, originalModel, unwrappedBody, false)
	c.JSON(http.StatusOK, claudeResp)

	return usage, nil
}

// geminiVertexResponseOptions 是 Vertex 账号 /v1/messages 响应（流式与非流式）的渲染选项。
// text part 的签名不回给客户端：只为承载它而输出的空 thinking 块排在文本之后时，
// Claude Code 把最后一个块当作结果，得到空结果。Vertex 只强制校验 functionCall part 的签名。
var geminiVertexResponseOptions = antigravity.ResponseTransformOptions{
	ThinkingSignaturePrefix: geminiVertexThinkingSignatureMarker,
	DropTextSignatures:      true,
}

// handleStreamingResponseWithAntigravity 用 antigravity 的流式处理器把上游 SSE 渲染为 Claude SSE。
// 计费所需的用量（含图片输出 token）、图片张数与结束标记，按 handleStreamingResponse 的口径逐行取自上游。
func (s *GeminiMessagesCompatService) handleStreamingResponseWithAntigravity(c *gin.Context, resp *http.Response, startTime time.Time, originalModel string) (*geminiStreamResult, error) {
	var usage *ClaudeUsage
	finished := false
	observeLine := func(line string) {
		payload := strings.TrimSpace(line)
		if !strings.HasPrefix(payload, "data:") {
			return
		}
		payload = strings.TrimSpace(strings.TrimPrefix(payload, "data:"))
		if payload == "" || payload == "[DONE]" {
			return
		}
		unwrappedBytes, err := unwrapGeminiResponse([]byte(payload))
		if err != nil {
			return
		}
		observer := upstreamResponseModelObserverFromContext(c)
		if observer == nil {
			observer = beginUpstreamResponseModelObservation(c)
		}
		observer.ObserveGemini(unwrappedBytes)
		observeGeminiImageOutputs(c, unwrappedBytes)
		if u := extractGeminiUsage(unwrappedBytes); u != nil {
			usage = u
		}
		if gjson.GetBytes(unwrappedBytes, "candidates.0.finishReason").String() != "" {
			finished = true
		}
	}

	streamRes, err := streamGeminiSSEAsClaude(c, resp, startTime, originalModel, s.cfg, observeLine, geminiVertexResponseOptions)
	if err != nil {
		return nil, err
	}
	// 与 handleStreamingResponse 一致：客户端断开前没有可计费输出时按读取失败返回，不记零用量。
	if streamRes.clientDisconnect && !usage.hasObservedTokens() && observedGeminiImageOutputs(c) == 0 {
		return nil, fmt.Errorf("stream read error: %w", context.Canceled)
	}
	if usage == nil {
		usage = &ClaudeUsage{}
	}
	return &geminiStreamResult{
		usage:            usage,
		firstTokenMs:     streamRes.firstTokenMs,
		clientDisconnect: streamRes.clientDisconnect,
		finished:         finished,
	}, nil
}

func writeSSE(w io.Writer, event string, data any) {
	if event != "" {
		_, _ = fmt.Fprintf(w, "event: %s\n", event)
	}
	b, _ := jsonx.Marshal(data)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", string(b))
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// generateAnthropicMsgID 生成 Anthropic 官方格式的 message ID：msg_01 + 22 位 Base62
func generateAnthropicMsgID() string {
	const charset = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	const idLen = 22
	randomBytes := make([]byte, idLen)
	if _, err := rand.Read(randomBytes); err != nil {
		return "msg_01" + randomHex(11)
	}
	b := make([]byte, idLen)
	for i := range b {
		b[i] = charset[int(randomBytes[i])%len(charset)]
	}
	return "msg_01" + string(b)
}

func unwrapIfNeeded(isOAuth bool, raw []byte) []byte {
	if !isOAuth {
		return raw
	}
	inner, err := unwrapGeminiResponse(raw)
	if err != nil {
		return raw
	}
	return inner
}

func collectGeminiSSE(body io.Reader, isOAuth bool, configs ...*config.Config) (map[string]any, *ClaudeUsage, error) {
	collected, usage, _, err := collectGeminiSSEObserved(body, isOAuth, nil, configs...)
	return collected, usage, err
}

type geminiSSECollectStats struct {
	dataEvents int
	fallback   *geminiSSEFallbackBody
}

// collectGeminiSSEObserved aggregates a stream while optionally inspecting
// each decoded event for in-band Gemini signals. The legacy wrapper above
// keeps other compatibility paths byte/behavior compatible.
func collectGeminiSSEObserved(body io.Reader, isOAuth bool, observe func([]byte), configs ...*config.Config) (map[string]any, *ClaudeUsage, geminiSSECollectStats, error) {
	var cfg *config.Config
	if len(configs) > 0 {
		cfg = configs[0]
	}
	reader := newBoundedSSELineReader(body, cfg)

	var last map[string]any
	var lastWithParts map[string]any
	var collectedTextParts []string // Collect all text parts for aggregation
	usage := &ClaudeUsage{}
	stats := geminiSSECollectStats{fallback: &geminiSSEFallbackBody{}}

	for {
		line, err := reader.ReadLineString()
		if len(line) > 0 {
			trimmed := strings.TrimRight(line, "\r\n")
			if !strings.HasPrefix(trimmed, "data:") {
				if stats.dataEvents == 0 {
					stats.fallback.AddLine(trimmed)
				}
			} else {
				payload := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
				switch payload {
				case "", "[DONE]":
					if payload == "[DONE]" {
						return mergeCollectedTextParts(pickGeminiCollectResult(last, lastWithParts), collectedTextParts), usage, stats, nil
					}
				default:
					// A non-empty data frame is evidence that the upstream emitted a
					// response even if its JSON wrapper is malformed or cannot be
					// unwrapped. Do not misclassify that case as EMPTY_RESPONSE.
					stats.dataEvents++
					var parsed map[string]any
					var rawBytes []byte
					if isOAuth {
						innerBytes, err := unwrapGeminiResponse([]byte(payload))
						if err == nil {
							rawBytes = innerBytes
							_ = jsonx.Unmarshal(innerBytes, &parsed)
						}
					} else {
						rawBytes = []byte(payload)
						_ = jsonx.Unmarshal(rawBytes, &parsed)
					}
					if len(rawBytes) > 0 {
						if observe != nil {
							observe(rawBytes)
						}
					}
					if parsed != nil {
						last = parsed
						if u := extractGeminiUsage(rawBytes); u != nil {
							usage = u
						}
						if parts := extractGeminiParts(parsed); len(parts) > 0 {
							lastWithParts = parsed
							// Collect text from each part for aggregation
							for _, part := range parts {
								if text, ok := part["text"].(string); ok && text != "" {
									collectedTextParts = append(collectedTextParts, text)
								}
							}
						}
					}
				}
			}
		}

		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, stats, err
		}
	}

	return mergeCollectedTextParts(pickGeminiCollectResult(last, lastWithParts), collectedTextParts), usage, stats, nil
}

func pickGeminiCollectResult(last map[string]any, lastWithParts map[string]any) map[string]any {
	if lastWithParts != nil {
		return lastWithParts
	}
	if last != nil {
		return last
	}
	return map[string]any{}
}

// mergeCollectedTextParts merges all collected text chunks into the final response.
// This fixes the issue where non-streaming responses only returned the last chunk
// instead of the complete aggregated text.
func mergeCollectedTextParts(response map[string]any, textParts []string) map[string]any {
	if len(textParts) == 0 {
		return response
	}

	// Join all text parts
	mergedText := strings.Join(textParts, "")

	// Deep copy response
	result := make(map[string]any)
	for k, v := range response {
		result[k] = v
	}

	// Get or create candidates
	candidates, ok := result["candidates"].([]any)
	if !ok || len(candidates) == 0 {
		candidates = []any{map[string]any{}}
	}

	// Get first candidate
	candidate, ok := candidates[0].(map[string]any)
	if !ok {
		candidate = make(map[string]any)
		candidates[0] = candidate
	}

	// Get or create content
	content, ok := candidate["content"].(map[string]any)
	if !ok {
		content = map[string]any{"role": "model"}
		candidate["content"] = content
	}

	// Get existing parts
	existingParts, ok := content["parts"].([]any)
	if !ok {
		existingParts = []any{}
	}

	// Find and update first text part, or create new one
	newParts := make([]any, 0, len(existingParts)+1)
	textUpdated := false

	for _, p := range existingParts {
		pm, ok := p.(map[string]any)
		if !ok {
			newParts = append(newParts, p)
			continue
		}
		if _, hasText := pm["text"]; hasText && !textUpdated {
			// Replace with merged text
			newPart := make(map[string]any)
			for k, v := range pm {
				newPart[k] = v
			}
			newPart["text"] = mergedText
			newParts = append(newParts, newPart)
			textUpdated = true
		} else {
			newParts = append(newParts, pm)
		}
	}

	if !textUpdated {
		newParts = append([]any{map[string]any{"text": mergedText}}, newParts...)
	}

	content["parts"] = newParts
	result["candidates"] = candidates

	return result
}

type geminiNativeStreamResult struct {
	usage            *ClaudeUsage
	firstTokenMs     *int
	clientDisconnect bool
	finished         bool
}

type UpstreamHTTPResult struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
}

// handleNativeNonStreamingResponse preserves the legacy internal helper
// signature used by compatibility tests and callers that do not need signal
// attribution metadata.
func (s *GeminiMessagesCompatService) handleNativeNonStreamingResponse(c *gin.Context, resp *http.Response, isOAuth bool) (*ClaudeUsage, error) {
	return s.handleNativeNonStreamingResponseObserved(c, resp, isOAuth, nil, "")
}

func (s *GeminiMessagesCompatService) handleNativeNonStreamingResponseObserved(c *gin.Context, resp *http.Response, isOAuth bool, account *Account, upstreamRequestID string) (*ClaudeUsage, error) {
	if s.cfg != nil && s.cfg.Gateway.GeminiDebugResponseHeaders {
		logger.LegacyPrintf("service.gemini_messages_compat", "[GeminiAPI] ========== Response Headers ==========")
		for key, values := range resp.Header {
			if strings.HasPrefix(strings.ToLower(key), "x-ratelimit") {
				logger.LegacyPrintf("service.gemini_messages_compat", "[GeminiAPI] %s: %v", key, values)
			}
		}
		logger.LegacyPrintf("service.gemini_messages_compat", "[GeminiAPI] ========================================")
	}

	respBody, err := ReadUpstreamResponseBody(resp.Body, s.cfg, c, openAITooLargeError)
	if err != nil {
		return nil, err
	}

	if isOAuth {
		unwrappedBody, uwErr := unwrapGeminiResponse(respBody)
		if uwErr == nil {
			respBody = unwrappedBody
		}
	}
	observer := upstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = beginUpstreamResponseModelObservation(c)
	}
	observer.ObserveGemini(respBody)
	observeGeminiImageOutputs(c, respBody)
	if sig, ok := detectGeminiResponseSignalInBody(respBody); ok {
		s.markGeminiResponseSignal(c, account, sig, false, upstreamRequestID)
	} else if isGeminiEmptyResponseBody(respBody) {
		s.markGeminiEmptyResponse(c, account, false, upstreamRequestID)
	}

	responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	c.Data(resp.StatusCode, contentType, respBody)

	if u := extractGeminiUsage(respBody); u != nil {
		return u, nil
	}
	return &ClaudeUsage{}, nil
}

// unwrapGeminiResponse 解包 Gemini OAuth 响应中的 response 字段
// 使用 gjson 零拷贝提取，避免完整 Unmarshal+Marshal
func unwrapGeminiResponse(raw []byte) ([]byte, error) {
	result := gjson.GetBytes(raw, "response")
	if result.Exists() && result.Type == gjson.JSON {
		return []byte(result.Raw), nil
	}
	return raw, nil
}

func convertGeminiToClaudeMessage(geminiResp map[string]any, originalModel string, rawData []byte, includeInlineData bool) (map[string]any, *ClaudeUsage) {
	usage := extractGeminiUsage(rawData)
	if usage == nil {
		usage = &ClaudeUsage{}
	}

	contentBlocks := make([]any, 0)
	sawToolUse := false
	if candidates, ok := geminiResp["candidates"].([]any); ok && len(candidates) > 0 {
		if cand, ok := candidates[0].(map[string]any); ok {
			if content, ok := cand["content"].(map[string]any); ok {
				if parts, ok := content["parts"].([]any); ok {
					for _, part := range parts {
						pm, ok := part.(map[string]any)
						if !ok {
							continue
						}
						if text, ok := pm["text"].(string); ok && text != "" && !isGeminiThoughtPart(pm) {
							contentBlocks = append(contentBlocks, map[string]any{
								"type": "text",
								"text": text,
							})
						}
						if inlineData, ok := pm["inlineData"].(map[string]any); includeInlineData && ok {
							if markdown, valid := geminiInlineImageMarkdown(inlineData); valid {
								contentBlocks = append(contentBlocks, map[string]any{
									"type": "text",
									"text": markdown,
								})
							}
						}
						if fc, ok := pm["functionCall"].(map[string]any); ok {
							name, _ := fc["name"].(string)
							if strings.TrimSpace(name) == "" {
								name = "tool"
							}
							args := fc["args"]
							sawToolUse = true
							contentBlocks = append(contentBlocks, map[string]any{
								"type":  "tool_use",
								"id":    "toolu_" + randomHex(8),
								"name":  name,
								"input": args,
							})
						}
					}
				}
			}
		}
	}

	stopReason := mapGeminiFinishReasonToClaudeStopReason(extractGeminiFinishReason(geminiResp))
	if sawToolUse {
		stopReason = "tool_use"
	}

	resp := map[string]any{
		"id":            generateAnthropicMsgID(),
		"type":          "message",
		"role":          "assistant",
		"model":         originalModel,
		"content":       contentBlocks,
		"stop_reason":   stopReason,
		"stop_sequence": nil,
		"usage": map[string]any{
			"input_tokens":  usage.InputTokens,
			"output_tokens": usage.OutputTokens,
		},
	}

	return resp, usage
}

func isGeminiInlineImageMIMEType(mimeType string) bool {
	switch mimeType {
	case "image/gif", "image/jpeg", "image/png", "image/webp":
		return true
	default:
		return false
	}
}

func geminiInlineImageMarkdown(inlineData map[string]any) (string, bool) {
	mimeType, _ := inlineData["mimeType"].(string)
	data, _ := inlineData["data"].(string)
	if !isGeminiInlineImageMIMEType(mimeType) || !isValidBase64(data) {
		return "", false
	}
	return fmt.Sprintf("![image](data:%s;base64,%s)", mimeType, data), true
}

func isValidBase64(data string) bool {
	if data == "" || len(data)%4 != 0 {
		return false
	}
	padding := 0
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c == '=' {
			padding++
			if padding > 2 || i < len(data)-2 {
				return false
			}
			continue
		}
		if padding > 0 || !isGeminiBase64Alphabet(c) {
			return false
		}
	}
	return true
}

func isGeminiBase64Alphabet(c byte) bool {
	switch {
	case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '+', c == '/':
		return true
	default:
		return false
	}
}

func extractGeminiUsage(data []byte) *ClaudeUsage {
	usage := gjson.GetBytes(data, "usageMetadata")
	if !usage.IsObject() {
		return nil
	}
	promptField := usage.Get("promptTokenCount")
	candField := usage.Get("candidatesTokenCount")
	cachedField := usage.Get("cachedContentTokenCount")
	thoughtsField := usage.Get("thoughtsTokenCount")
	hasCounter := (promptField.Exists() && promptField.Type != gjson.Null) ||
		(candField.Exists() && candField.Type != gjson.Null) ||
		(cachedField.Exists() && cachedField.Type != gjson.Null) ||
		(thoughtsField.Exists() && thoughtsField.Type != gjson.Null)

	prompt := int(promptField.Int())
	cand := int(candField.Int())
	cached := int(cachedField.Int())
	thoughts := int(thoughtsField.Int())

	// 从 candidatesTokensDetails 提取 IMAGE 模态 token 数
	imageTokens := 0
	candidateDetails := usage.Get("candidatesTokensDetails")
	if candidateDetails.Exists() {
		candidateDetails.ForEach(func(_, detail gjson.Result) bool {
			if detail.Get("modality").String() == "IMAGE" {
				tokenCountField := detail.Get("tokenCount")
				if tokenCountField.Exists() && tokenCountField.Type != gjson.Null {
					hasCounter = true
					imageTokens = int(tokenCountField.Int())
				}
				return false
			}
			return true
		})
	}

	reasoningTokens := apicompat.ReasoningTokensFromUsage(usage)
	if !hasCounter && reasoningTokens == nil {
		return nil
	}

	// 注意：Gemini 的 promptTokenCount 包含 cachedContentTokenCount，
	// 但 Claude 的 input_tokens 不包含 cache_read_input_tokens，需要减去
	return &ClaudeUsage{
		InputTokens:          max(prompt-cached, 0),
		OutputTokens:         cand + thoughts,
		ReasoningTokens:      reasoningTokens,
		CacheReadInputTokens: cached,
		ImageOutputTokens:    imageTokens,
	}
}

func asInt(v any) (int, bool) {
	switch t := v.(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	case int64:
		return int(t), true
	case json.Number:
		i, err := t.Int64()
		if err != nil {
			return 0, false
		}
		return int(i), true
	default:
		return 0, false
	}
}

func extractGeminiFinishReason(geminiResp map[string]any) string {
	if candidates, ok := geminiResp["candidates"].([]any); ok && len(candidates) > 0 {
		if cand, ok := candidates[0].(map[string]any); ok {
			if fr, ok := cand["finishReason"].(string); ok {
				return fr
			}
		}
	}
	return ""
}

func extractGeminiParts(geminiResp map[string]any) []map[string]any {
	if candidates, ok := geminiResp["candidates"].([]any); ok && len(candidates) > 0 {
		if cand, ok := candidates[0].(map[string]any); ok {
			if content, ok := cand["content"].(map[string]any); ok {
				if partsAny, ok := content["parts"].([]any); ok && len(partsAny) > 0 {
					out := make([]map[string]any, 0, len(partsAny))
					for _, p := range partsAny {
						pm, ok := p.(map[string]any)
						if !ok {
							continue
						}
						out = append(out, pm)
					}
					return out
				}
			}
		}
	}
	return nil
}

func mapGeminiFinishReasonToClaudeStopReason(finishReason string) string {
	switch strings.ToUpper(strings.TrimSpace(finishReason)) {
	case "MAX_TOKENS":
		return "max_tokens"
	case "STOP":
		return "end_turn"
	default:
		return "end_turn"
	}
}
