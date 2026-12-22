package apicompat

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAnthropicPairing_ReordersResultsAndKeepsOtherContent(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"role":"user","content":"start"},
		{"type":"function_call","call_id":"call_A","name":"a","arguments":"{}"},
		{"role":"assistant","content":"working"},
		{"type":"function_call","call_id":"call_B","name":"b","arguments":{"n":2}},
		{"type":"function_call_output","call_id":"call_B","output":"old"},
		{"role":"user","content":"extra"},
		{"type":"function_call_output","call_id":"fc_call_A","output":"first"},
		{"type":"function_call_output","call_id":"call_B","output":"last"},
		{"type":"function_call","call_id":"call_missing","name":"skip","arguments":"{}"},
		{"role":"user","content":"end"}
	]`)

	require.Len(t, msgs, 3)
	require.Equal(t, `"start"`, string(msgs[0].Content))
	require.JSONEq(t, `[
		{"type":"text","text":"working"},
		{"type":"tool_use","id":"call_A","name":"a","input":{}},
		{"type":"tool_use","id":"call_B","name":"b","input":{"n":2}}
	]`, string(msgs[1].Content))
	require.JSONEq(t, `[
		{"type":"tool_result","tool_use_id":"call_A","content":"first"},
		{"type":"tool_result","tool_use_id":"call_B","content":"last"},
		{"type":"text","text":"extra"},
		{"type":"text","text":"end"}
	]`, string(msgs[2].Content))
}

func TestAnthropicPairing_InvalidArgumentDoesNotDiscardSiblings(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"type":"function_call","call_id":"call_bad","name":"incomplete","arguments":"{"},
		{"type":"function_call","call_id":"call_ok","name":"valid","arguments":"{}"},
		{"type":"function_call_output","call_id":"call_bad","output":"ignored"},
		{"type":"function_call_output","call_id":"call_ok","output":"kept"}
	]`)
	require.Len(t, msgs, 2)
	require.JSONEq(t, `[{"type":"tool_use","id":"call_ok","name":"valid","input":{}}]`, string(msgs[0].Content))
	require.JSONEq(t, `[{"type":"tool_result","tool_use_id":"call_ok","content":"kept"}]`, string(msgs[1].Content))
}

func TestAnthropicPairing_ResultBeforeCallRetainsIndependentContent(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"role":"user","content":"before"},
		{"type":"function_call_output","call_id":"call_A","output":"answer"},
		{"role":"user","content":"after"},
		{"type":"function_call","call_id":"call_A","name":"lookup","arguments":"{}"}
	]`)
	require.Len(t, msgs, 3)
	require.JSONEq(t, `[{"type":"text","text":"before"},{"type":"text","text":"after"}]`, string(msgs[0].Content))
	require.JSONEq(t, `[{"type":"tool_result","tool_use_id":"call_A","content":"answer"}]`, string(msgs[2].Content))
}

func parallelAnthropicHistory(n int) json.RawMessage {
	var input strings.Builder
	_, _ = input.WriteString(`[{"role":"user","content":"start"}`)
	for i := range n {
		fmt.Fprintf(&input, `,{"type":"function_call","call_id":"call_%d","name":"lookup","arguments":{"i":%d}}`, i, i)
	}
	for i := n - 1; i >= 0; i-- {
		fmt.Fprintf(&input, `,{"type":"function_call_output","call_id":"call_%d","output":"value <%d>"}`, i, i)
	}
	_, _ = input.WriteString(`,{"role":"user","content":"continue"}]`)
	return json.RawMessage(input.String())
}

func TestAnthropicPairing_LongParallelHistory(t *testing.T) {
	const count = 128
	_, msgs, err := convertResponsesInputToAnthropic("", parallelAnthropicHistory(count))
	require.NoError(t, err)
	require.Len(t, msgs, 3)
	calls := parseContentBlocks(msgs[1].Content)
	results := parseContentBlocks(msgs[2].Content)
	require.Len(t, calls, count)
	require.Len(t, results, count+1)
	for i := range count {
		require.Equal(t, fmt.Sprintf("call_%d", i), calls[i].ID)
		require.Equal(t, calls[i].ID, results[i].ToolUseID)
		require.JSONEq(t, fmt.Sprintf(`"value <%d>"`, i), string(results[i].Content))
	}
	require.Equal(t, "continue", results[count].Text)
}

func BenchmarkResponsesToAnthropicParallelCalls(b *testing.B) {
	for _, count := range []int{1, 16, 64, 128} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			input := parallelAnthropicHistory(count)
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				_, msgs, err := convertResponsesInputToAnthropic("", input)
				if err != nil || len(msgs) != 3 {
					b.Fatalf("got %d messages, err=%v", len(msgs), err)
				}
			}
		})
	}
}

// assertAnthropicPairing enforces the Anthropic Messages tool-pairing invariants
// that, when violated, surface as upstream 400s.
func assertAnthropicPairing(t *testing.T, messages []AnthropicMessage) {
	t.Helper()
	for i, m := range messages {
		blocks := parseContentBlocks(m.Content)

		// No two consecutive same-role messages.
		if i > 0 {
			require.NotEqualf(t, messages[i-1].Role, m.Role, "consecutive %s messages at %d", m.Role, i)
		}

		for _, b := range blocks {
			switch b.Type {
			case "tool_result":
				// Must have a matching tool_use in the immediately previous message.
				require.Positivef(t, i, "tool_result %s has no previous message", b.ToolUseID)
				prev := parseContentBlocks(messages[i-1].Content)
				require.Truef(t, hasToolUse(prev, b.ToolUseID),
					"tool_result %s has no corresponding tool_use in previous message", b.ToolUseID)
			case "tool_use":
				// Must be answered by a tool_result in the immediately next message.
				require.Lessf(t, i+1, len(messages), "tool_use %s has no following message", b.ID)
				next := parseContentBlocks(messages[i+1].Content)
				require.Truef(t, hasToolResult(next, b.ID),
					"tool_use %s is not answered in the next message", b.ID)
			}
		}
	}
}

func hasToolUse(blocks []AnthropicContentBlock, id string) bool {
	for _, b := range blocks {
		if b.Type == "tool_use" && b.ID == id {
			return true
		}
	}
	return false
}

func hasToolResult(blocks []AnthropicContentBlock, toolUseID string) bool {
	for _, b := range blocks {
		if b.Type == "tool_result" && b.ToolUseID == toolUseID {
			return true
		}
	}
	return false
}

func convertAnthropic(t *testing.T, input string) []AnthropicMessage {
	t.Helper()
	_, messages, err := convertResponsesInputToAnthropic("", json.RawMessage(input))
	require.NoError(t, err)
	assertAnthropicPairing(t, messages)
	return messages
}

// Tests use call_-prefixed ids because fromResponsesCallIDToAnthropic passes
// those through unchanged (matching codex's real call_00_... ids); bare ids
// would be rewritten to toolu_<id>.

// A developer/approval message injected between a function_call and its output
// must be moved out of the tool_use→tool_result adjacency. This is the shape
// that produced the production 400 "tool_result ... must have a corresponding
// tool_use block in the previous message".
func TestAnthropicPairing_DeveloperMessageBetween(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"type":"message","role":"user","content":[{"type":"input_text","text":"do it"}]},
		{"type":"function_call","call_id":"call_A","name":"exec","arguments":"{}"},
		{"type":"message","role":"developer","content":[{"type":"input_text","text":"Approved command prefix saved"}]},
		{"type":"function_call_output","call_id":"call_A","output":"ok"}
	]`)
	// The assistant tool_use message is immediately followed by its tool_result.
	for i, m := range msgs {
		if hasToolUse(parseContentBlocks(m.Content), "call_A") {
			require.Equal(t, "user", msgs[i+1].Role)
			require.True(t, hasToolResult(parseContentBlocks(msgs[i+1].Content), "call_A"))
		}
	}
}

// Parallel tool calls where both outputs arrive stay grouped: one assistant
// message with both tool_use blocks, the next user message with both results.
func TestAnthropicPairing_ParallelBothAnswered(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"type":"message","role":"user","content":[{"type":"input_text","text":"features?"}]},
		{"type":"function_call","call_id":"call_c0","name":"exec","arguments":"{}"},
		{"type":"function_call","call_id":"call_c1","name":"exec","arguments":"{}"},
		{"type":"function_call_output","call_id":"call_c0","output":"log"},
		{"type":"function_call_output","call_id":"call_c1","output":"tags"}
	]`)
	var sawGrouped bool
	for _, m := range msgs {
		blocks := parseContentBlocks(m.Content)
		if hasToolUse(blocks, "call_c0") && hasToolUse(blocks, "call_c1") {
			sawGrouped = true
		}
	}
	require.True(t, sawGrouped, "parallel tool_use blocks should share one assistant message")
}

// A parallel call whose sibling output never arrived must be dropped so every
// remaining tool_use is answered.
func TestAnthropicPairing_ParallelOneUnanswered(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"type":"message","role":"user","content":[{"type":"input_text","text":"q"}]},
		{"type":"function_call","call_id":"call_A","name":"exec","arguments":"{}"},
		{"type":"function_call","call_id":"call_B","name":"exec","arguments":"{}"},
		{"type":"function_call_output","call_id":"call_A","output":"oa"}
	]`)
	for _, m := range msgs {
		require.Falsef(t, hasToolUse(parseContentBlocks(m.Content), "call_B"),
			"unanswered tool_use call_B should have been dropped")
	}
}

// An orphan tool_result whose tool_use was never announced must be dropped.
func TestAnthropicPairing_OrphanToolResultDropped(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"type":"message","role":"user","content":[{"type":"input_text","text":"q"}]},
		{"type":"function_call_output","call_id":"call_ghost","output":"orphan"}
	]`)
	for _, m := range msgs {
		require.Falsef(t, hasToolResult(parseContentBlocks(m.Content), "call_ghost"),
			"orphan tool_result should have been dropped")
	}
}

// A dangling tool_call at the end of the history (no output yet) drops the
// assistant message holding only that call, leaving no tool_use behind.
func TestAnthropicPairing_DanglingCallDropped(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"type":"message","role":"user","content":[{"type":"input_text","text":"q"}]},
		{"type":"function_call","call_id":"call_A","name":"exec","arguments":"{}"}
	]`)
	for _, m := range msgs {
		require.Falsef(t, hasToolUse(parseContentBlocks(m.Content), "call_A"),
			"dangling tool_use call_A should have been dropped")
	}
}

// Baseline: a single answered call pairs correctly and preserves the surrounding
// turns.
func TestAnthropicPairing_SingleCall(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"type":"message","role":"user","content":[{"type":"input_text","text":"latest sha?"}]},
		{"type":"function_call","call_id":"call_A","name":"exec","arguments":"{\"cmd\":\"git rev-parse HEAD\"}"},
		{"type":"function_call_output","call_id":"call_A","output":"deadbeef"},
		{"type":"message","role":"assistant","content":[{"type":"output_text","text":"It is deadbeef."}]}
	]`)
	// user, assistant(tool_use), user(tool_result), assistant(text)
	require.GreaterOrEqual(t, len(msgs), 4)
	require.Equal(t, "user", msgs[0].Role)
	require.True(t, hasToolUse(parseContentBlocks(msgs[1].Content), "call_A"))
	require.True(t, hasToolResult(parseContentBlocks(msgs[2].Content), "call_A"))
}

func TestResponsesToAnthropic_FunctionOutputContentArray(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"type":"function_call","call_id":"call_A","name":"view_image","arguments":"{}"},
		{"type":"function_call_output","call_id":"call_A","output":[
			{"type":"input_text","text":"image loaded"},
			{"type":"input_image","image_url":"data:image/png;base64,YQ=="}
		]}
	]`)

	require.Len(t, msgs, 2)
	resultBlocks := parseContentBlocks(msgs[1].Content)
	require.Len(t, resultBlocks, 1)
	require.Equal(t, "tool_result", resultBlocks[0].Type)

	var content []AnthropicContentBlock
	require.NoError(t, json.Unmarshal(resultBlocks[0].Content, &content))
	require.Len(t, content, 2)
	require.Equal(t, "text", content[0].Type)
	require.Equal(t, "image loaded", content[0].Text)
	require.Equal(t, "image", content[1].Type)
	require.NotNil(t, content[1].Source)
	require.Equal(t, "image/png", content[1].Source.MediaType)
	require.Equal(t, "YQ==", content[1].Source.Data)
}

func TestResponsesToAnthropicPreservesImageURLs(t *testing.T) {
	msgs := convertAnthropic(t, `[
		{"type":"message","role":"user","content":[
			{"type":"input_text","text":"describe"},
			{"type":"input_image","image_url":"https://example.test/scan.png?x=1&y=2"},
			{"type":"input_image","image_url":"data:image/png;base64,YQ=="}
		]},
		{"type":"function_call","call_id":"call_A","name":"view_image","arguments":"{}"},
		{"type":"function_call_output","call_id":"call_A","output":[
			{"type":"input_image","image_url":"https://example.test/result.jpg"}
		]}
	]`)
	require.Len(t, msgs, 3)
	require.JSONEq(t, `[
		{"type":"text","text":"describe"},
		{"type":"image","source":{"type":"url","url":"https://example.test/scan.png?x=1&y=2"}},
		{"type":"image","source":{"type":"base64","media_type":"image/png","data":"YQ=="}}
	]`, string(msgs[0].Content))
	blocks := parseContentBlocks(msgs[2].Content)
	require.Len(t, blocks, 1)
	require.JSONEq(t, `[{"type":"image","source":{"type":"url","url":"https://example.test/result.jpg"}}]`, string(blocks[0].Content))
	for _, invalid := range []string{"", "file:///tmp/file", "/local.png", "https://", "https://user:pw@example.test/a", "not an image", "data:image/png,broken"} {
		require.Nil(t, responsesImageSource(invalid))
	}
	require.Nil(t, dataURIToAnthropicFileSource("https://example.test/document.pdf"))
}
