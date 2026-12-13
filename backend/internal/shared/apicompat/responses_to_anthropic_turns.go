package apicompat

import (
	"encoding/json"
	"slices"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

// Keep blocks decoded until tool pairing and both same-role merges are done.
// A standalone string (or an unrecognized content shape) keeps its wire form.
type anthropicTurn struct {
	role   string
	blocks []AnthropicContentBlock
	raw    json.RawMessage
}

type anthropicTurns []anthropicTurn

func (turns *anthropicTurns) add(turn anthropicTurn) {
	n := len(*turns)
	if n == 0 || (*turns)[n-1].role != turn.role {
		*turns = append(*turns, turn)
		return
	}
	last := &(*turns)[n-1]
	last.blocks = append(last.blocks, turn.blocks...)
	last.raw = nil
	if last.blocks == nil {
		last.raw = json.RawMessage("null")
	}
}

// Pair parallel calls in call order, even when approvals or unrelated messages
// intervene. The last result for an ID wins. Orphans and unanswered calls
// disappear; removing a turn may bring two turns of the same role together.
func (turns anthropicTurns) pairTools() anthropicTurns {
	results := make(map[string]*AnthropicContentBlock)
	hasTools := false
	for _, turn := range turns {
		for i := range turn.blocks {
			block := &turn.blocks[i]
			switch {
			case turn.role == "user" && block.Type == "tool_result":
				hasTools = true
				if block.ToolUseID != "" {
					results[block.ToolUseID] = block
				}
			case turn.role == "assistant" && block.Type == "tool_use":
				hasTools = true
			}
		}
	}
	if !hasTools {
		return turns
	}

	out := make(anthropicTurns, 0, len(turns))
	for _, turn := range turns {
		if turn.role == "user" {
			out.addUserWithoutResults(turn)
		} else {
			out.addAssistantWithResults(turn, results)
		}
	}
	return out
}

func (out *anthropicTurns) addUserWithoutResults(turn anthropicTurn) {
	first := slices.IndexFunc(turn.blocks, func(b AnthropicContentBlock) bool { return b.Type == "tool_result" })
	if first < 0 {
		out.add(turn)
		return
	}
	// A later assistant can reference these results. Never overwrite the
	// indexed blocks while retaining ordinary user content.
	other := slices.Clone(turn.blocks[:first])
	for _, block := range turn.blocks[first+1:] {
		if block.Type != "tool_result" {
			other = append(other, block)
		}
	}
	if len(other) > 0 {
		out.add(anthropicTurn{role: "user", blocks: other})
	}
}

func (out *anthropicTurns) addAssistantWithResults(turn anthropicTurn, results map[string]*AnthropicContentBlock) {
	// Assistant text and signed thinking precede all surviving calls.
	var calls, replies []AnthropicContentBlock
	other := turn.blocks[:0]
	for _, block := range turn.blocks {
		if block.Type != "tool_use" {
			other = append(other, block)
		} else if result := results[block.ID]; result != nil {
			calls = append(calls, block)
			replies = append(replies, *result)
		}
	}
	if len(other) == len(turn.blocks) {
		out.add(turn)
		return
	}
	if len(other)+len(calls) > 0 {
		out.add(anthropicTurn{role: "assistant", blocks: append(other, calls...)})
	}
	if len(replies) > 0 {
		out.add(anthropicTurn{role: "user", blocks: replies})
	}
}

func (turns anthropicTurns) messages() ([]AnthropicMessage, error) {
	out := make([]AnthropicMessage, len(turns))
	for i, turn := range turns {
		content := turn.raw
		if content == nil && turn.blocks != nil {
			var err error
			content, err = jsonx.Marshal(turn.blocks)
			if err != nil {
				return nil, err
			}
		}
		out[i] = AnthropicMessage{Role: turn.role, Content: content}
	}
	return out, nil
}
