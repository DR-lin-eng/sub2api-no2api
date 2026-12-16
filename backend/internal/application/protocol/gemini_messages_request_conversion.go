package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/gemini"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

// Gemini tool calling now requires `thoughtSignature` in parts that include `functionCall`.
// Many clients don't send it; we inject a known dummy signature to satisfy the validator.
// Ref: https://ai.google.dev/gemini-api/docs/thought-signatures
const GeminiDummyThoughtSignature = "skip_thought_signature_validator"

// geminiVertexThinkingSignatureMarker 标记 Vertex 账号回给客户端的 thinking 块签名。
// /v1/messages 的请求历史里，任何 Gemini 账号都只回传带这个标记的思考签名：其它账号类型的兼容渲染
// 不输出思考签名，会话中途从 Claude 切过来时历史里的思考签名来自 Anthropic，发给 Gemini 只会换来签名校验失败。
const GeminiVertexThinkingSignatureMarker = "vertex-thought-v1:"

func EnsureGeminiFunctionCallThoughtSignatures(body []byte) []byte {
	// Fast path: only run when functionCall is present.
	if !bytes.Contains(body, []byte(`"functionCall"`)) {
		return body
	}

	var payload map[string]any
	if err := jsonx.Unmarshal(body, &payload); err != nil {
		return body
	}

	contentsAny, ok := payload["contents"].([]any)
	if !ok || len(contentsAny) == 0 {
		return body
	}

	modified := false
	for _, c := range contentsAny {
		cm, ok := c.(map[string]any)
		if !ok {
			continue
		}
		partsAny, ok := cm["parts"].([]any)
		if !ok || len(partsAny) == 0 {
			continue
		}
		for _, p := range partsAny {
			pm, ok := p.(map[string]any)
			if !ok || pm == nil {
				continue
			}
			if fc, ok := pm["functionCall"].(map[string]any); !ok || fc == nil {
				continue
			}
			ts, _ := pm["thoughtSignature"].(string)
			if strings.TrimSpace(ts) == "" {
				pm["thoughtSignature"] = GeminiDummyThoughtSignature
				modified = true
			}
		}
	}

	if !modified {
		return body
	}
	b, err := jsonx.Marshal(payload)
	if err != nil {
		return body
	}
	return b
}

func ConvertClaudeMessagesToGeminiGenerateContent(body []byte, models ...string) ([]byte, error) {
	return ConvertClaudeMessagesToGeminiGenerateContentForTarget(body, FirstOptionalString(models), false)
}

func ConvertClaudeMessagesToGeminiGenerateContentForTarget(body []byte, model string, vertex bool) ([]byte, error) {
	return ConvertClaudeMessagesToGeminiMessagesRequest(body, model, vertex, false)
}

func ConvertClaudeMessagesToGeminiMessagesRequest(body []byte, model string, vertex, markedThinkingSignatures bool) ([]byte, error) {
	return BuildGeminiGenerateContent(body, model, vertex, markedThinkingSignatures, stripClaudeBillingHeaderLine)
}

// BuildGeminiGenerateContent applies the caller-selected system text filter.
func BuildGeminiGenerateContent(body []byte, model string, vertex, markedThinkingSignatures bool, filterSystemText func(string) string) ([]byte, error) {
	var req map[string]any
	if err := jsonx.Unmarshal(body, &req); err != nil {
		return nil, err
	}

	toolUseIDToName := make(map[string]string)

	systemText := extractClaudeSystemText(req["system"], filterSystemText)
	contents, err := ConvertClaudeMessagesToGeminiContents(req["messages"], toolUseIDToName, gemini.SupportsMultimodalFunctionResponses(model), markedThinkingSignatures)
	if err != nil {
		return nil, err
	}

	out := make(map[string]any)
	if systemText != "" {
		out["systemInstruction"] = map[string]any{
			"parts": []any{map[string]any{"text": systemText}},
		}
	}
	out["contents"] = contents

	if tools := ConvertClaudeToolsToGeminiToolsForTarget(req["tools"], vertex); tools != nil {
		out["tools"] = tools
	}

	generationConfig := convertClaudeGenerationConfig(req)
	if generationConfig != nil {
		out["generationConfig"] = generationConfig
	}

	stripGeminiFunctionIDs(out)
	return jsonx.Marshal(out)
}

func stripGeminiFunctionIDs(req map[string]any) {
	// Defensive cleanup: some upstreams reject unexpected `id` fields in functionCall/functionResponse.
	contents, ok := req["contents"].([]any)
	if !ok {
		return
	}
	for _, c := range contents {
		cm, ok := c.(map[string]any)
		if !ok {
			continue
		}
		contentParts, ok := cm["parts"].([]any)
		if !ok {
			continue
		}
		for _, p := range contentParts {
			pm, ok := p.(map[string]any)
			if !ok {
				continue
			}
			if fc, ok := pm["functionCall"].(map[string]any); ok && fc != nil {
				delete(fc, "id")
			}
			if fr, ok := pm["functionResponse"].(map[string]any); ok && fr != nil {
				delete(fr, "id")
			}
		}
	}
}

func extractClaudeSystemText(system any, filter func(string) string) string {
	switch v := system.(type) {
	case string:
		if filter != nil {
			v = filter(v)
		}
		return strings.TrimSpace(v)
	case []any:
		var parts []string
		for _, p := range v {
			pm, ok := p.(map[string]any)
			if !ok {
				continue
			}
			if t, _ := pm["type"].(string); t != "text" {
				continue
			}
			text, _ := pm["text"].(string)
			if filter != nil {
				text = filter(text)
			}
			if strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
		return strings.TrimSpace(strings.Join(parts, "\n"))
	default:
		return ""
	}
}

// convertClaudeMessagesToGeminiContents 转换 Claude 历史。options[0] 为 multimodalToolResults；
// options[1] 为 markedThinkingSignatures：为 true 时思考块签名只有带 geminiVertexThinkingSignatureMarker
// 的才回传（去掉标记），tool_use 的签名不受影响。
func ConvertClaudeMessagesToGeminiContents(messages any, toolUseIDToName map[string]string, options ...bool) ([]any, error) {
	multimodalToolResults := len(options) > 0 && options[0]
	markedThinkingSignatures := len(options) > 1 && options[1]
	arr, ok := messages.([]any)
	if !ok {
		return nil, errors.New("messages must be an array")
	}

	out := make([]any, 0, len(arr))
	// prevCallIDs 是最近一条 assistant 消息里 tool_use 的 id，按调用顺序。
	var prevCallIDs []string
	for _, m := range arr {
		mm, ok := m.(map[string]any)
		if !ok {
			continue
		}
		role, _ := mm["role"].(string)
		role = strings.ToLower(strings.TrimSpace(role))
		gRole := "user"
		if role == "assistant" {
			gRole = "model"
		}

		parts := make([]any, 0)
		var callIDs []string
		switch content := mm["content"].(type) {
		case string:
			// 字符串形式的 content，保留所有内容（包括空白）
			parts = append(parts, map[string]any{"text": content})
		case []any:
			// 如果只有一个 block，不过滤空白（让上游 API 报错）
			singleBlock := len(content) == 1
			var toolImageParts []any
			droppedThinking := false
			// pendingSignature 是历史思考块携带的真实 thoughtSignature，只交给紧随其后的那个 part；
			// 该 part 自带签名时作废，并行的后续调用保留占位签名。carriedIndex 是收到它的文本 part。
			var pendingSignature string
			carriedIndex := -1
			var resultPositions []int
			var resultIDs []string

			for _, block := range content {
				bm, ok := block.(map[string]any)
				if !ok {
					continue
				}
				bt, _ := bm["type"].(string)
				// 历史思考块不回传给 Gemini：Gemini 的思考连续性由 thoughtSignature 承载。
				if bt == "thinking" || bt == "redacted_thinking" {
					droppedThinking = true
					if sig, ok := historyThinkingSignature(bm, markedThinkingSignatures); ok {
						// 只带签名的空思考块是 antigravity 为它前面的文本 part 补发的签名。
						if thinking, _ := bm["thinking"].(string); strings.TrimSpace(thinking) == "" && attachSignatureToTrailingText(parts, sig, carriedIndex) {
							continue
						}
						pendingSignature = sig
					}
					continue
				}
				switch bt {
				case "text":
					if text, ok := bm["text"].(string); ok {
						// 单个 block 时保留所有内容（包括空白）
						// 多个 blocks 时过滤掉空白
						if singleBlock || strings.TrimSpace(text) != "" {
							part := map[string]any{"text": text}
							if pendingSignature != "" {
								part["thoughtSignature"] = pendingSignature
								pendingSignature = ""
								carriedIndex = len(parts)
							}
							parts = append(parts, part)
						}
					}
				case "tool_use":
					id, _ := bm["id"].(string)
					name, _ := bm["name"].(string)
					if strings.TrimSpace(id) != "" && strings.TrimSpace(name) != "" {
						toolUseIDToName[id] = name
					}
					callIDs = append(callIDs, id)
					signature, _ := bm["signature"].(string)
					signature = strings.TrimSpace(signature)
					if signature == "" {
						signature = pendingSignature
					}
					pendingSignature = ""
					if signature == "" {
						signature = GeminiDummyThoughtSignature
					}
					parts = append(parts, map[string]any{
						"thoughtSignature": signature,
						"functionCall": map[string]any{
							"name": name,
							"args": bm["input"],
						},
					})
				case "tool_result":
					toolUseID, _ := bm["tool_use_id"].(string)
					name := toolUseIDToName[toolUseID]
					if name == "" {
						name = "tool"
					}
					text, images := extractClaudeToolResultContent(bm["content"])
					var inlineParts, trailingParts []any
					nonImage := false
					for _, part := range images {
						object, _ := part.(map[string]any)
						data, _ := object["inlineData"].(map[string]any)
						mime, _ := data["mimeType"].(string)
						image := strings.HasPrefix(strings.ToLower(strings.TrimSpace(mime)), "image/")
						if multimodalToolResults && image {
							inlineParts = append(inlineParts, part)
						} else {
							trailingParts = append(trailingParts, part)
							nonImage = nonImage || !image
						}
					}
					if text == "" && len(trailingParts) > 0 {
						text = "[image attached below]"
						if nonImage {
							text = "[document attached below]"
						}
					}

					result := map[string]any{"content": text}
					if isError, _ := bm["is_error"].(bool); isError {
						result = map[string]any{"error": text}
					}
					response := map[string]any{
						"name":     name,
						"response": result,
					}
					if len(inlineParts) > 0 {
						response["parts"] = inlineParts
					}
					toolImageParts = append(toolImageParts, trailingParts...)

					resultPositions = append(resultPositions, len(parts))
					resultIDs = append(resultIDs, toolUseID)
					parts = append(parts, map[string]any{"functionResponse": response})
				case "image":
					if src, ok := bm["source"].(map[string]any); ok {
						if srcType, _ := src["type"].(string); srcType == "base64" {
							mediaType, _ := src["media_type"].(string)
							data, _ := src["data"].(string)
							if mediaType != "" && data != "" {
								parts = append(parts, map[string]any{
									"inlineData": map[string]any{
										"mimeType": mediaType,
										"data":     data,
									},
								})
							}
						}
					}
				case "document":
					if part := claudeDocumentToGeminiPart(bm); part != nil {
						parts = append(parts, part)
					} else if b, err := json.Marshal(bm); err == nil {
						parts = append(parts, map[string]any{"text": string(b)})
					}
				default:
					// best-effort: preserve unknown blocks as text
					if b, err := jsonx.Marshal(bm); err == nil {
						parts = append(parts, map[string]any{"text": string(b)})
					}
				}
			}
			orderGeminiFunctionResponsesByCalls(parts, resultPositions, resultIDs, prevCallIDs)
			parts = append(parts, toolImageParts...)
			if gRole == "model" {
				prevCallIDs = callIDs
			}
			// 只含思考块的消息去掉思考后为空，整条跳过（Gemini 拒收空 parts）。
			if droppedThinking && len(parts) == 0 {
				continue
			}
		default:
			// ignore
		}

		out = append(out, map[string]any{
			"role":  gRole,
			"parts": parts,
		})
	}
	// Gemini/Vertex 拒收「以 functionResponse 开头、后面还跟着其它 part」的最后一个 turn，
	// 报错文案是误导性的 "Requests ending with a model turn are not supported."。
	// 客户端在工具结果后紧跟一条 user 文本时（例如 ACP nudge），CC→Claude 的
	// mergeConsecutiveMessages 会把它并进同一个 user 消息，这里再把尾部的非
	// functionResponse part 拆成独立的一轮 user，语义顺序不变。
	if n := len(out); n > 0 {
		if last, ok := out[n-1].(map[string]any); ok {
			if parts, ok := last["parts"].([]any); ok {
				lastFR := -1
				for i, p := range parts {
					pm, ok := p.(map[string]any)
					if !ok {
						continue
					}
					if _, isFR := pm["functionResponse"]; isFR {
						lastFR = i
					}
				}
				if lastFR >= 0 && lastFR < len(parts)-1 {
					last["parts"] = parts[:lastFR+1]
					out = append(out, map[string]any{
						"role":  "user",
						"parts": parts[lastFR+1:],
					})
				}
			}
		}
	}
	return out, nil
}

func extractClaudeContentText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var sb strings.Builder
		for _, part := range t {
			pm, ok := part.(map[string]any)
			if !ok {
				continue
			}
			if pm["type"] == "text" {
				if text, ok := pm["text"].(string); ok {
					_, _ = sb.WriteString(text)
				}
			}
		}
		return sb.String()
	default:
		b, _ := jsonx.Marshal(t)
		return string(b)
	}
}

// Read tool-result text and images in one pass; ordinary text-only results
// keep the existing allocation pattern and do not build an image slice.
func extractClaudeToolResultContent(v any) (string, []any) {
	arr, ok := v.([]any)
	if !ok {
		return extractClaudeContentText(v), nil
	}
	var text strings.Builder
	var images []any
	for _, part := range arr {
		pm, ok := part.(map[string]any)
		if !ok {
			continue
		}
		switch pm["type"] {
		case "text":
			if value, ok := pm["text"].(string); ok {
				_, _ = text.WriteString(value)
			}
		case "document":
			if source, _ := pm["source"].(map[string]any); source["type"] == "text" {
				if value, ok := source["data"].(string); ok && value != "" {
					if text.Len() > 0 {
						_ = text.WriteByte('\n')
					}
					_, _ = text.WriteString(value)
				}
			}
			if source, _ := pm["source"].(map[string]any); source["type"] == "base64" {
				if documentPart := claudeDocumentToGeminiPart(pm); documentPart != nil {
					images = append(images, documentPart)
				}
			}
		case "image":
			source, ok := pm["source"].(map[string]any)
			if !ok || source["type"] != "base64" {
				continue
			}
			mediaType, _ := source["media_type"].(string)
			data, _ := source["data"].(string)
			if mediaType == "" || data == "" {
				continue
			}
			images = append(images, map[string]any{"inlineData": map[string]any{"mimeType": mediaType, "data": data}})
		}
	}
	return text.String(), images
}

// historyThinkingSignature 返回历史思考块上能回传给 Gemini 的签名。marked 为 true 时只认带
// geminiVertexThinkingSignatureMarker 的签名，并去掉标记。
func historyThinkingSignature(block map[string]any, marked bool) (string, bool) {
	signature, _ := block["signature"].(string)
	signature = strings.TrimSpace(signature)
	if marked {
		unmarked, found := strings.CutPrefix(signature, GeminiVertexThinkingSignatureMarker)
		if !found {
			return "", false
		}
		signature = strings.TrimSpace(unmarked)
	}
	return signature, isRealGeminiThoughtSignature(signature)
}

// isRealGeminiThoughtSignature 判断历史块上的签名能否回传：空串与占位签名不算。
func isRealGeminiThoughtSignature(signature string) bool {
	signature = strings.TrimSpace(signature)
	return signature != "" && signature != GeminiDummyThoughtSignature
}

// attachSignatureToTrailingText 把签名挂到 parts 末尾的文本 part 上，成功时返回 true。该 part 已有签名时，
// 只有签名是从前面思考块转来的（下标为 carriedIndex）才被覆盖：紧随文本的签名块才是这段文本自己的签名。
func attachSignatureToTrailingText(parts []any, signature string, carriedIndex int) bool {
	if len(parts) == 0 {
		return false
	}
	last, ok := parts[len(parts)-1].(map[string]any)
	if !ok {
		return false
	}
	if _, isText := last["text"]; !isText || (last["thoughtSignature"] != nil && carriedIndex != len(parts)-1) {
		return false
	}
	last["thoughtSignature"] = signature
	return true
}

// orderGeminiFunctionResponsesByCalls 把 user 消息里的 functionResponse 按上一条 model 消息的
// functionCall 顺序重排（按 tool_use_id 匹配），未知 id 的结果排在其后；其它 part 位置不变。
// 发往 Vertex v1 的 functionCall/functionResponse 不带 id，同名并行调用只能按位置对应。
func orderGeminiFunctionResponsesByCalls(parts []any, positions []int, resultIDs []string, callIDs []string) {
	if len(positions) < 2 || len(callIDs) == 0 {
		return
	}
	callOrder := make(map[string]int, len(callIDs))
	for i, id := range callIDs {
		if _, seen := callOrder[id]; !seen && id != "" {
			callOrder[id] = i
		}
	}
	order := make([]int, len(positions))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		rankA, knownA := callOrder[resultIDs[order[a]]]
		rankB, knownB := callOrder[resultIDs[order[b]]]
		if knownA != knownB {
			return knownA
		}
		return knownA && rankA < rankB
	})
	results := make([]any, len(positions))
	for i, pos := range positions {
		results[i] = parts[pos]
	}
	for i, pos := range positions {
		parts[pos] = results[order[i]]
	}
}

// claudeDocumentToGeminiPart 转换 document 块：base64 来源转为 inlineData，纯文本来源转为 text part；
// 其它来源返回 nil。
func claudeDocumentToGeminiPart(block map[string]any) map[string]any {
	source, ok := block["source"].(map[string]any)
	if !ok {
		return nil
	}
	data, _ := source["data"].(string)
	switch sourceType, _ := source["type"].(string); sourceType {
	case "base64":
		mediaType, _ := source["media_type"].(string)
		if mediaType == "" || data == "" {
			return nil
		}
		return map[string]any{"inlineData": map[string]any{"mimeType": mediaType, "data": data}}
	case "text":
		if data == "" {
			return nil
		}
		return map[string]any{"text": data}
	default:
		return nil
	}
}

func ConvertClaudeToolsToGeminiToolsForTarget(tools any, vertex bool) []any {
	arr, ok := tools.([]any)
	if !ok || len(arr) == 0 {
		return nil
	}

	hasWebSearch := false
	funcDecls := make([]any, 0, len(arr))
	for _, t := range arr {
		tm, ok := t.(map[string]any)
		if !ok {
			continue
		}
		if isClaudeWebSearchToolMap(tm) {
			hasWebSearch = true
			continue
		}

		var name, desc string
		var params any

		// 检查是否为 custom 类型工具 (MCP)
		toolType, _ := tm["type"].(string)
		if toolType == "custom" {
			// Custom 格式: 从 custom 字段获取 description 和 input_schema
			custom, ok := tm["custom"].(map[string]any)
			if !ok {
				continue
			}
			name, _ = tm["name"].(string)
			desc, _ = custom["description"].(string)
			params = custom["input_schema"]
		} else {
			// 标准格式: 从顶层字段获取
			name, _ = tm["name"].(string)
			desc, _ = tm["description"].(string)
			params = tm["input_schema"]
		}

		if name == "" {
			continue
		}

		// 为 nil params 提供默认值
		if params == nil {
			params = map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			}
		}
		// 清理 JSON Schema
		cleanedParams := CleanToolSchemaNodeForTarget(params, true, vertex)

		funcDecls = append(funcDecls, map[string]any{
			"name":        name,
			"description": desc,
			"parameters":  cleanedParams,
		})
	}

	out := make([]any, 0, 2)
	if len(funcDecls) > 0 {
		out = append(out, map[string]any{
			"functionDeclarations": funcDecls,
		})
	}
	if hasWebSearch {
		out = append(out, map[string]any{
			"googleSearch": map[string]any{},
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func isClaudeWebSearchToolMap(tool map[string]any) bool {
	toolType, _ := tool["type"].(string)
	// A function named web_search is still a client-side function. This is
	// especially important for Chat Completions clients such as Hermes, whose
	// built-in runtime tools are represented as ordinary function tools.
	// Promote only explicitly typed server-side search tools to Gemini's
	// built-in googleSearch tool.
	return strings.HasPrefix(toolType, "web_search") || toolType == "google_search"
}

// Gemini function declarations accept scalar enum values only as strings.
// Normalize JSON scalar values once at the protocol boundary and drop an enum
// containing objects/arrays rather than forwarding a schema the provider will
// reject. The work is proportional to the bounded tool schema size and adds no
// upstream I/O.
func normalizeGeminiEnum(values []any) ([]any, bool) {
	normalized := make([]any, len(values))
	for i, value := range values {
		if stringValue, ok := value.(string); ok {
			normalized[i] = stringValue
			continue
		}
		switch value.(type) {
		case nil, bool, float32, float64, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, json.Number:
			encoded, err := jsonx.Marshal(value)
			if err != nil {
				return nil, false
			}
			normalized[i] = string(encoded)
		default:
			return nil, false
		}
	}
	return normalized, true
}

func incrementIntegralSchemaBound(value any) (any, bool) {
	switch v := value.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || v != math.Trunc(v) || v+1 <= v {
			return nil, false
		}
		return v + 1, true
	case int:
		if v == math.MaxInt {
			return nil, false
		}
		return v + 1, true
	case int64:
		if v == math.MaxInt64 {
			return nil, false
		}
		return v + 1, true
	case json.Number:
		i, err := v.Int64()
		if err != nil || i == math.MaxInt64 {
			return nil, false
		}
		return json.Number(fmt.Sprintf("%d", i+1)), true
	default:
		return nil, false
	}
}

func schemaNumberLess(left, right any) bool {
	leftNumber, leftOK := schemaNumberFloat64(left)
	rightNumber, rightOK := schemaNumberFloat64(right)
	return leftOK && rightOK && leftNumber < rightNumber
}

func schemaNumberFloat64(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, !math.IsNaN(v) && !math.IsInf(v, 0)
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		n, err := v.Float64()
		return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
	default:
		return 0, false
	}
}

func convertClaudeGenerationConfig(req map[string]any) map[string]any {
	out := make(map[string]any)
	if mt, ok := asInt(req["max_tokens"]); ok && mt > 0 {
		out["maxOutputTokens"] = mt
	}
	if temp, ok := req["temperature"].(float64); ok {
		out["temperature"] = temp
	}
	if topP, ok := req["top_p"].(float64); ok {
		out["topP"] = topP
	}
	if stopSeq, ok := req["stop_sequences"].([]any); ok && len(stopSeq) > 0 {
		out["stopSequences"] = stopSeq
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func stripClaudeBillingHeaderLine(text string) string {
	if !strings.HasPrefix(text, "x-anthropic-billing-header"+": ") {
		return text
	}
	end := strings.IndexAny(text, "\r\n")
	if end < 0 {
		return ""
	}
	if strings.HasPrefix(text[end:], "\r\n") {
		end++
	}
	return text[end+1:]
}
