package apicompat

import (
	"encoding/json"
	"sort"
	"strings"
)

// ChatReasoningDetail is one OpenRouter-style reasoning_details entry. Chat
// messages and deltas keep the field as raw JSON so a malformed value from a
// client or upstream is ignored; this type is for entries this package writes
// and for the lenient per-entry decode on replay.
type ChatReasoningDetail struct {
	Type   string `json:"type"`
	Data   string `json:"data,omitempty"`
	Format string `json:"format,omitempty"`
	Index  int    `json:"index"`
}

// anthropicReasoningDetailsToResponsesItems turns the anthropic-claude-v1
// reasoning.encrypted entries this bridge wrote back into the reasoning items
// that ResponsesToAnthropicRequest decodes into thinking blocks. The field is
// decoded entry by entry: a value or entry that does not decode is ignored.
func anthropicReasoningDetailsToResponsesItems(raw json.RawMessage) []ResponsesInputItem {
	var entries []json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &entries) != nil {
		return nil
	}
	var kept []ChatReasoningDetail
	for _, entry := range entries {
		var d ChatReasoningDetail
		if json.Unmarshal(entry, &d) != nil || d.Format != anthropicReasoningDetailFormat || d.Type != "reasoning.encrypted" {
			continue
		}
		if !strings.HasPrefix(d.Data, anthropicThinkingEnvelopePrefix) {
			continue
		}
		if _, matched, err := decodeAnthropicThinking(d.Data); !matched || err != nil {
			continue
		}
		kept = append(kept, d)
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Index < kept[j].Index })

	var items []ResponsesInputItem
	for _, d := range kept {
		items = append(items, ResponsesInputItem{Type: "reasoning", EncryptedContent: d.Data})
	}
	return items
}

const anthropicReasoningDetailFormat = "anthropic-claude-v1"

// anthropicThinkingReasoningDetail exposes a bridged Anthropic thinking block
// as a reasoning_details entry. The block travels as its opaque envelope: the
// signature covers the thinking text, and a client-visible copy of that text can
// be rewritten on its way out, which would invalidate the signature on replay.
func anthropicThinkingReasoningDetail(encrypted string, index int) (ChatReasoningDetail, bool) {
	if !strings.HasPrefix(encrypted, anthropicThinkingEnvelopePrefix) {
		return ChatReasoningDetail{}, false
	}
	if _, matched, err := decodeAnthropicThinking(encrypted); !matched || err != nil {
		return ChatReasoningDetail{}, false
	}
	return ChatReasoningDetail{Type: "reasoning.encrypted", Data: encrypted, Format: anthropicReasoningDetailFormat, Index: index}, true
}

// resToChatHandleOutputItemDone emits a reasoning item only once it is done,
// because the signature is complete only then.
func resToChatHandleOutputItemDone(evt *ResponsesStreamEvent, state *ResponsesEventToChatState) []ChatCompletionsChunk {
	if !state.AnthropicReasoningDetails || evt.Item == nil || evt.Item.Type != "reasoning" {
		return nil
	}
	detail, ok := anthropicThinkingReasoningDetail(evt.Item.EncryptedContent, state.NextReasoningIndex)
	if !ok {
		return nil
	}
	state.NextReasoningIndex++
	raw, err := json.Marshal([]ChatReasoningDetail{detail})
	if err != nil {
		return nil
	}
	return []ChatCompletionsChunk{makeChatDeltaChunk(state, ChatDelta{ReasoningDetails: raw})}
}
