package gemini

import (
	"bytes"
	"encoding/json"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/tidwall/gjson"
)

func claudeRequestEnablesThinking(claudeBody []byte) bool {
	switch gatewayprotocol.ParseClaudeThinkingIntent(claudeBody).ThinkingType {
	case "enabled", "adaptive":
		return true
	default:
		return false
	}
}

func extractGeminiReasoningEffortFromBody(body []byte) *string {
	if level := strings.TrimSpace(gjson.GetBytes(body, "generationConfig.thinkingConfig.thinkingLevel").String()); level != "" {
		return &level
	}
	if budget := gjson.GetBytes(body, "generationConfig.thinkingConfig.thinkingBudget"); budget.Exists() {
		value := "high"
		switch {
		case budget.Int() <= 0:
			value = "none"
		case budget.Int() <= 1024:
			value = "low"
		case budget.Int() <= 8192:
			value = "medium"
		}
		return &value
	}
	return nil
}

func isGeminiThoughtPart(part map[string]any) bool {
	thought, _ := part["thought"].(bool)
	return thought
}

func dropClaudeHistoryThinkingBlocks(claudeBody []byte) []byte {
	var req map[string]any
	if err := jsonx.Unmarshal(claudeBody, &req); err != nil {
		return claudeBody
	}
	messages, ok := req["messages"].([]any)
	if !ok {
		return claudeBody
	}
	changed := false
	kept := make([]any, 0, len(messages))
	for _, message := range messages {
		mm, ok := message.(map[string]any)
		if !ok {
			kept = append(kept, message)
			continue
		}
		blocks, ok := mm["content"].([]any)
		if !ok {
			kept = append(kept, message)
			continue
		}
		filtered := make([]any, 0, len(blocks))
		for _, block := range blocks {
			if bm, ok := block.(map[string]any); ok {
				if kind, _ := bm["type"].(string); kind == "thinking" || kind == "redacted_thinking" {
					continue
				}
			}
			filtered = append(filtered, block)
		}
		if len(filtered) == len(blocks) {
			kept = append(kept, message)
			continue
		}
		nonBlank := filtered[:0]
		for _, block := range filtered {
			if bm, ok := block.(map[string]any); ok {
				if kind, _ := bm["type"].(string); kind == "text" {
					if text, _ := bm["text"].(string); strings.TrimSpace(text) == "" {
						continue
					}
				}
			}
			nonBlank = append(nonBlank, block)
		}
		changed = true
		if len(nonBlank) == 0 {
			continue
		}
		mm["content"] = nonBlank
		kept = append(kept, mm)
	}
	if !changed {
		return claudeBody
	}
	req["messages"] = kept
	out, err := jsonx.Marshal(req)
	if err != nil {
		return claudeBody
	}
	return out
}

func dropChatReasoningContentParts(content json.RawMessage) json.RawMessage {
	if !bytes.HasPrefix(bytes.TrimSpace(content), []byte("[")) {
		return content
	}
	var parts []json.RawMessage
	if err := jsonx.Unmarshal(content, &parts); err != nil {
		return content
	}
	kept := make([]json.RawMessage, 0, len(parts))
	for _, part := range parts {
		kind := gjson.GetBytes(part, "type").String()
		if kind == "thinking" || kind == "reasoning" {
			continue
		}
		kept = append(kept, part)
	}
	if len(kept) == len(parts) {
		return content
	}
	out, err := jsonx.Marshal(kept)
	if err != nil {
		return content
	}
	return out
}
