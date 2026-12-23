package protocol

import (
	"bytes"
	"encoding/json"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/tidwall/gjson"
)

// DropChatHistoryReasoning removes visible reasoning replay for providers whose
// continuity is carried by signed thinking, while retaining text and tool calls.
// It mutates only the request-local decoded messages.
func DropChatHistoryReasoning(messages []apicompat.ChatMessage) {
	for i := range messages {
		messages[i].ReasoningContent = ""
		messages[i].Reasoning = ""
		if messages[i].Role == "assistant" {
			messages[i].Content = DropChatReasoningContentParts(messages[i].Content)
		}
	}
}

func DropChatReasoningContentParts(content json.RawMessage) json.RawMessage {
	if !bytes.HasPrefix(bytes.TrimSpace(content), []byte("[")) {
		return content
	}
	var parts []json.RawMessage
	if err := jsonx.Unmarshal(content, &parts); err != nil {
		return content
	}
	kept := parts[:0]
	for _, part := range parts {
		kind := gjson.GetBytes(part, "type").String()
		if kind != "thinking" && kind != "reasoning" {
			kept = append(kept, part)
		}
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
