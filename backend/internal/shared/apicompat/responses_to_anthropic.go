package apicompat

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

// ---------------------------------------------------------------------------
// Non-streaming: ResponsesResponse → AnthropicResponse
// ---------------------------------------------------------------------------

// ResponsesToAnthropic converts a Responses API response directly into an
// Anthropic Messages response. Reasoning output items are mapped to thinking
// blocks; function_call items become tool_use blocks.
func ResponsesToAnthropic(resp *ResponsesResponse, model string) *AnthropicResponse {
	out := &AnthropicResponse{
		ID:    resp.ID,
		Type:  "message",
		Role:  "assistant",
		Model: model,
		Usage: anthropicUsageFromResponsesUsage(nil),
	}

	var blocks []AnthropicContentBlock
	var refused bool

	for _, item := range resp.Output {
		switch item.Type {
		case "reasoning":
			var joiner ReasoningJoiner
			reasoningText := responsesReasoningText(&joiner, 0, item)
			// Always surface encrypted_content as thinking.signature so Claude
			// Code / multi-turn clients can send it back. Signature-only
			// thinking blocks are valid when the model omits a visible summary.
			if reasoningText != "" || strings.TrimSpace(item.EncryptedContent) != "" {
				blocks = append(blocks, AnthropicContentBlock{
					Type:      "thinking",
					Thinking:  reasoningText,
					Signature: item.EncryptedContent,
				})
			}
		case "message":
			for _, part := range item.Content {
				refused = refused || part.Type == "refusal"
				if text := anthropicMessageText(part); text != "" {
					blocks = append(blocks, AnthropicContentBlock{Type: "text", Text: text})
				}
			}
		case "function_call":
			blocks = append(blocks, AnthropicContentBlock{
				Type:  "tool_use",
				ID:    fromResponsesCallID(item.CallID),
				Name:  item.Name,
				Input: sanitizeAnthropicToolUseInput(item.Name, item.Arguments),
			})
		case "web_search_call":
			if item.Status != "completed" {
				continue
			}
			toolUseID := "srvtoolu_" + item.ID
			query := ""
			if item.Action != nil {
				query = item.Action.Query
			}
			inputJSON, _ := jsonx.Marshal(map[string]string{"query": query})
			blocks = append(blocks, AnthropicContentBlock{
				Type:  "server_tool_use",
				ID:    toolUseID,
				Name:  "web_search",
				Input: inputJSON,
			})
			blocks = append(blocks, AnthropicContentBlock{
				Type:      "web_search_tool_result",
				ToolUseID: toolUseID,
				Content:   webSearchCallResults(&item),
			})
		}
	}

	if len(blocks) == 0 {
		blocks = append(blocks, AnthropicContentBlock{Type: "text", Text: ""})
	}
	out.Content = blocks

	out.StopReason = AnthropicStopReasonPtr(responsesStatusToAnthropicStopReason(resp, containsAnthropicToolUseBlock(blocks), refused))

	if resp.Usage != nil {
		out.Usage = anthropicUsageFromResponsesUsage(resp.Usage)
	}

	return out
}

func anthropicUsageFromResponsesUsage(usage *ResponsesUsage) AnthropicUsage {
	if usage == nil {
		return AnthropicUsage{CacheCreationInputTokensPresent: true, CacheReadInputTokensPresent: true}
	}

	cachedTokens := 0
	if usage.InputTokensDetails != nil {
		cachedTokens = usage.InputTokensDetails.CachedTokens
	}

	inputTokens := usage.InputTokens - cachedTokens - usage.CacheCreationInputTokens
	if inputTokens < 0 {
		inputTokens = 0
	}

	return AnthropicUsage{
		InputTokens:                     inputTokens,
		OutputTokens:                    usage.OutputTokens,
		CacheReadInputTokens:            cachedTokens,
		CacheCreationInputTokens:        usage.CacheCreationInputTokens,
		CacheCreationInputTokensPresent: true,
		CacheReadInputTokensPresent:     true,
	}
}

// Messages represents the explanation as visible text and the refusal as stop_reason.
func anthropicMessageText(part ResponsesContentPart) string {
	switch part.Type {
	case "output_text":
		return part.Text
	case "refusal":
		return part.Refusal
	default:
		return ""
	}
}

func responsesStatusToAnthropicStopReason(resp *ResponsesResponse, hasToolCall, refused bool) string {
	if resp != nil && resp.Status == "incomplete" && resp.IncompleteDetails != nil {
		switch resp.IncompleteDetails.Reason {
		case "max_output_tokens":
			return "max_tokens"
		case "content_filter":
			return "refusal"
		}
	}
	if refused {
		return "refusal"
	}
	if resp != nil && resp.Status == "completed" && hasToolCall {
		return "tool_use"
	}
	return "end_turn"
}

func containsAnthropicToolUseBlock(blocks []AnthropicContentBlock) bool {
	for _, block := range blocks {
		if block.Type == "tool_use" {
			return true
		}
	}
	return false
}

func sanitizeAnthropicToolUseInput(name string, raw string) json.RawMessage {
	if name != "Read" || raw == "" {
		return json.RawMessage(raw)
	}

	var input map[string]json.RawMessage
	if err := jsonx.Unmarshal([]byte(raw), &input); err != nil {
		return json.RawMessage(raw)
	}

	changed := false
	if pages, ok := input["pages"]; ok && string(pages) == `""` {
		delete(input, "pages")
		changed = true
	}

	// Claude Code treats offset as a line number. Some GPT-5.5/5.6 Responses
	// streams have emitted a model-hallucinated, multi-quadrillion offset (for
	// example 5180581636390513). The gateway has no file length to derive a
	// replacement, so omit only values that are plainly outside a practical
	// line-number range; Read then uses its documented default offset.
	if claudeReadOffsetIsAbsurd(input["offset"]) {
		delete(input, "offset")
		changed = true
	}
	if !changed {
		return json.RawMessage(raw)
	}

	sanitized, err := jsonx.Marshal(input)
	if err != nil {
		return json.RawMessage(raw)
	}
	return sanitized
}

// A trillion lines is beyond any practical local file while leaving ordinary
// generated repositories far below the compatibility guard.
const maxPracticalClaudeReadOffset uint64 = 1_000_000_000_000

func claudeReadOffsetIsAbsurd(raw json.RawMessage) bool {
	value := strings.TrimSpace(string(raw))
	if value == "" {
		return false
	}
	if strings.HasPrefix(value, "-") {
		return false
	}
	if strings.ContainsAny(value, ".eE") {
		parsed, err := strconv.ParseFloat(value, 64)
		return err != nil || math.IsInf(parsed, 0) || parsed > float64(maxPracticalClaudeReadOffset)
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	return err != nil || parsed > maxPracticalClaudeReadOffset
}

// ---------------------------------------------------------------------------
// Streaming: ResponsesStreamEvent → []AnthropicStreamEvent (stateful converter)
// ---------------------------------------------------------------------------

type responsesTextPart struct {
	OutputIndex  int
	ContentIndex int
	Refusal      bool
}

// ResponsesEventToAnthropicState tracks state for converting a sequence of
// Responses SSE events directly into Anthropic SSE events.
type ResponsesEventToAnthropicState struct {
	MessageStartSent bool
	MessageStopSent  bool

	ContentBlockIndex         int
	ContentBlockOpen          bool
	CurrentBlockType          string // "text" | "thinking" | "tool_use"
	CurrentToolName           string
	CurrentToolArgs           string
	CurrentToolHadDelta       bool
	currentToolArgsBuffer     *strings.Builder
	currentToolArgsValidation *streamStringBytes
	// PendingThinkingSignature is filled from reasoning.encrypted_content and
	// emitted as signature_delta before the thinking block is closed.
	PendingThinkingSignature string
	HasToolCall              bool
	// xAI executes xs_/as_ custom calls itself; other providers keep client tools.
	XAIServerSideSearch bool

	// OutputIndexToBlockIdx maps Responses output_index → Anthropic content block index.
	OutputIndexToBlockIdx map[int]int
	// textByPart retains delivered text across content-block boundaries so done
	// events can supply a missing tail without duplicating streamed output.
	textByPart       map[responsesTextPart]*strings.Builder
	textDelivered    bool
	refusalDelivered bool
	refused          bool
	thinkingJoiner   ReasoningJoiner

	InputTokens              int
	OutputTokens             int
	CacheReadInputTokens     int
	CacheCreationInputTokens int

	ResponseID string
	Model      string
	Created    int64
}

// NewResponsesEventToAnthropicState returns an initialised stream state.
func NewResponsesEventToAnthropicState() *ResponsesEventToAnthropicState {
	return &ResponsesEventToAnthropicState{
		OutputIndexToBlockIdx: make(map[int]int),
		textByPart:            make(map[responsesTextPart]*strings.Builder),
		Created:               time.Now().Unix(),
	}
}

// ResponsesEventToAnthropicEvents converts a single Responses SSE event into
// zero or more Anthropic SSE events, updating state as it goes.
func ResponsesEventToAnthropicEvents(
	evt *ResponsesStreamEvent,
	state *ResponsesEventToAnthropicState,
) []AnthropicStreamEvent {
	switch evt.Type {
	case "response.created":
		return resToAnthHandleCreated(evt, state)
	case "response.output_item.added":
		return resToAnthHandleOutputItemAdded(evt, state)
	case "response.output_text.delta", "response.refusal.delta":
		return resToAnthHandleTextDelta(evt, state)
	case "response.output_text.done", "response.refusal.done":
		// Only close when the open block is text. Late/spurious .done events
		// (e.g. Finalize after text→thinking→tool) must not close a tool_use /
		// thinking block — that drifts indices and Claude Code errors with
		// "Content block not found".
		return resToAnthHandleTextDone(evt, state)
	case "response.function_call_arguments.delta",
		// custom/freeform 工具的输入增量与 function_call 参数增量同形。
		"response.custom_tool_call_input.delta":
		return resToAnthHandleFuncArgsDelta(evt, state)
	case "response.function_call_arguments.done":
		return resToAnthHandleFuncArgsDone(evt, state)
	case "response.output_item.done":
		return resToAnthHandleOutputItemDone(evt, state)
	case "response.reasoning_summary_text.delta",
		// 原始推理文本增量，与 reasoning summary 一样映射为 thinking。
		"response.reasoning_text.delta":
		return resToAnthHandleReasoningDelta(evt, state)
	case "response.reasoning_summary_text.done":
		// Keep the thinking block open until response.output_item.done.
		// Grok/Codex attach encrypted_content on the finished reasoning item;
		// closing early would drop signature_delta and break multi-turn cache.
		return nil
	// response.done 是 Realtime/WS 与项目透传路径使用的终止别名；
	// 普通 Responses HTTP SSE 的公开终止事件仍以 response.completed 为主。
	case "response.completed", "response.done", "response.incomplete", "response.failed":
		return resToAnthHandleCompleted(evt, state)
	default:
		return nil
	}
}

// FinalizeResponsesAnthropicStream emits synthetic termination events if the
// stream ended without a proper completion event.
func FinalizeResponsesAnthropicStream(state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if !state.MessageStartSent || state.MessageStopSent {
		return nil
	}

	var events []AnthropicStreamEvent
	events = append(events, closeCurrentBlock(state)...)

	stopReason := "end_turn"
	if state.refused {
		stopReason = "refusal"
	} else if state.HasToolCall {
		stopReason = "tool_use"
	}

	events = append(events,
		AnthropicStreamEvent{
			Type: "message_delta",
			Delta: &AnthropicDelta{
				StopReason: stopReason,
			},
			Usage: &AnthropicUsage{
				InputTokens:                     state.InputTokens,
				OutputTokens:                    state.OutputTokens,
				CacheReadInputTokens:            state.CacheReadInputTokens,
				CacheCreationInputTokens:        state.CacheCreationInputTokens,
				CacheCreationInputTokensPresent: true,
				CacheReadInputTokensPresent:     true,
			},
		},
		AnthropicStreamEvent{Type: "message_stop"},
	)
	state.MessageStopSent = true
	return events
}

// ResponsesAnthropicEventToSSE formats an AnthropicStreamEvent as an SSE line pair.
func ResponsesAnthropicEventToSSE(evt AnthropicStreamEvent) (string, error) {
	data, err := jsonx.Marshal(evt)
	if err != nil {
		return "", err
	}
	return "event: " + evt.Type + "\ndata: " + string(data) + "\n\n", nil
}

// --- internal handlers ---

func resToAnthHandleCreated(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if evt.Response != nil {
		state.ResponseID = evt.Response.ID
		// Only use upstream model if no override was set (e.g. originalModel)
		if state.Model == "" {
			state.Model = evt.Response.Model
		}
	}

	if state.MessageStartSent {
		return nil
	}
	state.MessageStartSent = true

	// Official Anthropic message_start uses stop_reason: null and usage with
	// input_tokens when known. We leave StopReason nil (JSON null) and usage
	// zeros until response.completed; never emit stop_reason:"" which breaks
	// strict clients' turn-finalization / session usage accounting.
	return []AnthropicStreamEvent{{
		Type: "message_start",
		Message: &AnthropicResponse{
			ID:         state.ResponseID,
			Type:       "message",
			Role:       "assistant",
			Content:    []AnthropicContentBlock{},
			Model:      state.Model,
			StopReason: nil,
			Usage: AnthropicUsage{
				InputTokens:                     state.InputTokens,
				OutputTokens:                    0,
				CacheCreationInputTokensPresent: true,
				CacheReadInputTokensPresent:     true,
			},
		},
	}}
}

func resToAnthHandleOutputItemAdded(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if evt.Item == nil {
		return nil
	}

	switch evt.Item.Type {
	// function_call 与 custom_tool_call（custom/freeform 工具，如新版 apply_patch）
	// 同样映射为 Anthropic 的 tool_use 块。
	case "function_call", "custom_tool_call":
		if state.XAIServerSideSearch && IsServerSideSearchCall(evt.Item.Type, evt.Item.CallID) {
			return nil
		}
		var events []AnthropicStreamEvent
		events = append(events, closeCurrentBlock(state)...)

		idx := state.ContentBlockIndex
		state.OutputIndexToBlockIdx[evt.OutputIndex] = idx
		state.ContentBlockOpen = true
		state.CurrentBlockType = "tool_use"
		state.CurrentToolName = evt.Item.Name
		state.CurrentToolArgs = ""
		state.currentToolArgsBuffer = nil
		state.currentToolArgsValidation = nil
		state.CurrentToolHadDelta = false
		state.HasToolCall = true

		events = append(events, AnthropicStreamEvent{
			Type:  "content_block_start",
			Index: &idx,
			ContentBlock: &AnthropicContentBlock{
				Type:  "tool_use",
				ID:    fromResponsesCallID(evt.Item.CallID),
				Name:  evt.Item.Name,
				Input: json.RawMessage("{}"),
			},
		})
		return events

	case "reasoning":
		var events []AnthropicStreamEvent
		events = append(events, closeCurrentBlock(state)...)

		idx := state.ContentBlockIndex
		state.OutputIndexToBlockIdx[evt.OutputIndex] = idx
		state.ContentBlockOpen = true
		state.CurrentBlockType = "thinking"
		state.thinkingJoiner = ReasoningJoiner{}
		state.PendingThinkingSignature = strings.TrimSpace(evt.Item.EncryptedContent)

		events = append(events, AnthropicStreamEvent{
			Type:  "content_block_start",
			Index: &idx,
			ContentBlock: &AnthropicContentBlock{
				Type:     "thinking",
				Thinking: "",
			},
		})
		return events

	case "message":
		return nil
	}

	return nil
}

func resToAnthHandleTextDelta(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	return resToAnthEmitText(evt.Delta, resToAnthTextPartOf(evt), state)
}

func resToAnthTextPartOf(evt *ResponsesStreamEvent) responsesTextPart {
	return responsesTextPart{
		OutputIndex:  evt.OutputIndex,
		ContentIndex: evt.ContentIndex,
		Refusal:      evt.Type == "response.refusal.delta" || evt.Type == "response.refusal.done",
	}
}

func resToAnthEmitText(text string, part responsesTextPart, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if state.MessageStopSent {
		return nil
	}
	state.refused = state.refused || part.Refusal
	if text == "" {
		return nil
	}

	var events []AnthropicStreamEvent

	if !state.ContentBlockOpen || state.CurrentBlockType != "text" {
		events = append(events, closeCurrentBlock(state)...)

		idx := state.ContentBlockIndex
		state.OutputIndexToBlockIdx[part.OutputIndex] = idx
		state.ContentBlockOpen = true
		state.CurrentBlockType = "text"

		events = append(events, AnthropicStreamEvent{
			Type:  "content_block_start",
			Index: &idx,
			ContentBlock: &AnthropicContentBlock{
				Type: "text",
				Text: "",
			},
		})
	}

	idx := state.ContentBlockIndex
	delivered, ok := state.textByPart[part]
	if !ok {
		delivered = &strings.Builder{}
		state.textByPart[part] = delivered
	}
	_, _ = delivered.WriteString(text)
	if part.Refusal {
		state.refusalDelivered = true
	} else {
		state.textDelivered = true
	}
	events = append(events, AnthropicStreamEvent{
		Type:  "content_block_delta",
		Index: &idx,
		Delta: &AnthropicDelta{
			Type: "text_delta",
			Text: text,
		},
	})
	return events
}

func resToAnthRecoverText(text string, part responsesTextPart, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	builder, known := state.textByPart[part]
	alreadyDelivered := state.textDelivered
	if part.Refusal {
		alreadyDelivered = state.refusalDelivered
	}
	if !known && alreadyDelivered {
		return nil
	}
	delivered := ""
	if known {
		delivered = builder.String()
	}
	if text == delivered || !strings.HasPrefix(text, delivered) {
		return nil
	}
	return resToAnthEmitText(text[len(delivered):], part, state)
}

func resToAnthHandleTextDone(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if state.MessageStopSent {
		return resToAnthHandleBlockDoneIfType(evt, state, "text")
	}
	if state.ContentBlockOpen && state.CurrentBlockType != "text" {
		return nil
	}
	part := resToAnthTextPartOf(evt)
	text := evt.Text
	if part.Refusal {
		state.refused = true
		text = evt.Refusal
	}
	events := resToAnthRecoverText(text, part, state)
	return append(events, resToAnthHandleBlockDoneIfType(evt, state, "text")...)
}

func resToAnthHandleFuncArgsDelta(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if evt.Delta == "" {
		return nil
	}

	blockIdx, ok := state.OutputIndexToBlockIdx[evt.OutputIndex]
	if !ok || !state.ContentBlockOpen || state.CurrentBlockType != "tool_use" || blockIdx != state.ContentBlockIndex {
		return nil
	}

	if state.CurrentToolName == "Read" {
		previousArgs := state.CurrentToolArgs
		state.CurrentToolArgs = appendStreamString(&state.currentToolArgsBuffer, state.CurrentToolArgs, evt.Delta)
		if state.CurrentToolHadDelta || !streamJSONMayBeComplete(state.CurrentToolArgs) {
			return nil
		}
		if !jsonx.Valid(appendStreamStringBytes(&state.currentToolArgsValidation, previousArgs, state.CurrentToolArgs, evt.Delta)) {
			return nil
		}

		state.CurrentToolHadDelta = true
		sanitized := sanitizeAnthropicToolUseInput(state.CurrentToolName, state.CurrentToolArgs)
		return []AnthropicStreamEvent{{
			Type:  "content_block_delta",
			Index: &blockIdx,
			Delta: &AnthropicDelta{
				Type:        "input_json_delta",
				PartialJSON: string(sanitized),
			},
		}}
	}

	state.CurrentToolHadDelta = true

	return []AnthropicStreamEvent{{
		Type:  "content_block_delta",
		Index: &blockIdx,
		Delta: &AnthropicDelta{
			Type:        "input_json_delta",
			PartialJSON: evt.Delta,
		},
	}}
}

func resToAnthHandleFuncArgsDone(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if !state.ContentBlockOpen || state.CurrentBlockType != "tool_use" {
		return nil
	}
	blockIdx, ok := state.OutputIndexToBlockIdx[evt.OutputIndex]
	if !ok || blockIdx != state.ContentBlockIndex {
		return nil
	}

	raw := evt.Arguments
	if raw == "" {
		raw = state.CurrentToolArgs
	}
	if raw == "" || state.CurrentToolHadDelta {
		return closeCurrentBlock(state)
	}
	if state.CurrentToolName == "Read" {
		sanitized := sanitizeAnthropicToolUseInput(state.CurrentToolName, raw)
		if len(sanitized) == 0 {
			return closeCurrentBlock(state)
		}
		raw = string(sanitized)
	}

	events := []AnthropicStreamEvent{{
		Type:  "content_block_delta",
		Index: &blockIdx,
		Delta: &AnthropicDelta{
			Type:        "input_json_delta",
			PartialJSON: raw,
		},
	}}
	events = append(events, closeCurrentBlock(state)...)
	return events
}

func resToAnthHandleReasoningDelta(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if evt.Delta == "" {
		return nil
	}

	blockIdx, ok := state.OutputIndexToBlockIdx[evt.OutputIndex]
	if !ok {
		return nil
	}
	// Stale mapping after the thinking block was closed (or never opened).
	if !state.ContentBlockOpen || state.CurrentBlockType != "thinking" || state.ContentBlockIndex != blockIdx {
		return nil
	}

	return []AnthropicStreamEvent{{
		Type:  "content_block_delta",
		Index: &blockIdx,
		Delta: &AnthropicDelta{
			Type:     "thinking_delta",
			Thinking: state.thinkingJoiner.Join(evt.OutputIndex, evt.SummaryIndex, evt.Delta),
		},
	}}
}

func resToAnthHandleBlockDoneIfType(
	evt *ResponsesStreamEvent,
	state *ResponsesEventToAnthropicState,
	blockType string,
) []AnthropicStreamEvent {
	if !state.ContentBlockOpen || state.CurrentBlockType != blockType {
		return nil
	}
	blockIdx, ok := state.OutputIndexToBlockIdx[evt.OutputIndex]
	if !ok || blockIdx != state.ContentBlockIndex {
		return nil
	}
	return closeCurrentBlock(state)
}

func resToAnthHandleOutputItemDone(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if evt.Item == nil {
		return nil
	}

	// Handle web_search_call → synthesize server_tool_use + web_search_tool_result blocks.
	if evt.Item.Type == "web_search_call" && evt.Item.Status == "completed" {
		return resToAnthHandleWebSearchDone(evt, state)
	}

	// Only close the Anthropic block when the done item matches the open block.
	// Message output_item.done must not close an open thinking/tool_use block.
	if !state.ContentBlockOpen {
		return nil
	}
	switch evt.Item.Type {
	case "message":
		if state.CurrentBlockType != "text" {
			return nil
		}
	case "reasoning":
		if state.CurrentBlockType != "thinking" {
			return nil
		}
	case "function_call", "custom_tool_call":
		if state.CurrentBlockType != "tool_use" {
			return nil
		}
	default:
		return nil
	}
	blockIdx, ok := state.OutputIndexToBlockIdx[evt.OutputIndex]
	if !ok || blockIdx != state.ContentBlockIndex {
		return nil
	}
	if evt.Item.Type == "reasoning" {
		if sig := strings.TrimSpace(evt.Item.EncryptedContent); sig != "" {
			state.PendingThinkingSignature = sig
		}
	}
	return closeCurrentBlock(state)
}

// resToAnthHandleWebSearchDone converts an OpenAI web_search_call output item
// into Anthropic server_tool_use + web_search_tool_result content block pairs.
// This allows Claude Code to count the searches performed.
func resToAnthHandleWebSearchDone(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	var events []AnthropicStreamEvent
	events = append(events, closeCurrentBlock(state)...)

	toolUseID := "srvtoolu_" + evt.Item.ID
	query := ""
	if evt.Item.Action != nil {
		query = evt.Item.Action.Query
	}
	inputJSON, _ := jsonx.Marshal(map[string]string{"query": query})

	// Emit server_tool_use block (start + stop).
	idx1 := state.ContentBlockIndex
	events = append(events, AnthropicStreamEvent{
		Type:  "content_block_start",
		Index: &idx1,
		ContentBlock: &AnthropicContentBlock{
			Type:  "server_tool_use",
			ID:    toolUseID,
			Name:  "web_search",
			Input: inputJSON,
		},
	})
	events = append(events, AnthropicStreamEvent{
		Type:  "content_block_stop",
		Index: &idx1,
	})
	state.ContentBlockIndex++

	// Emit web_search_tool_result block (start + stop).
	idx2 := state.ContentBlockIndex
	events = append(events, AnthropicStreamEvent{
		Type:  "content_block_start",
		Index: &idx2,
		ContentBlock: &AnthropicContentBlock{
			Type:      "web_search_tool_result",
			ToolUseID: toolUseID,
			Content:   webSearchCallResults(evt.Item),
		},
	})
	events = append(events, AnthropicStreamEvent{
		Type:  "content_block_stop",
		Index: &idx2,
	})
	state.ContentBlockIndex++

	return events
}

func resToAnthRecoverTerminalText(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if evt.Response == nil {
		return nil
	}
	textDelivered, refusalDelivered := state.textDelivered, state.refusalDelivered
	var events []AnthropicStreamEvent
	for outputIndex, item := range evt.Response.Output {
		if item.Type != "message" {
			continue
		}
		for contentIndex, content := range item.Content {
			refusal := content.Type == "refusal"
			if (refusal && refusalDelivered) || (!refusal && textDelivered) {
				continue
			}
			part := responsesTextPart{OutputIndex: outputIndex, ContentIndex: contentIndex, Refusal: refusal}
			events = append(events, resToAnthEmitText(anthropicMessageText(content), part, state)...)
		}
	}
	if len(events) > 0 {
		events = append(events, closeCurrentBlock(state)...)
	}
	return events
}

func resToAnthHandleCompleted(evt *ResponsesStreamEvent, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if state.MessageStopSent {
		return nil
	}

	var events []AnthropicStreamEvent
	events = append(events, closeCurrentBlock(state)...)
	// The broad terminal fallback below owns the all-terminal case. This narrow
	// recovery fills text only when another streamed block made that fallback
	// ineligible.
	if state.ContentBlockIndex > 0 {
		events = append(events, resToAnthRecoverTerminalText(evt, state)...)
	}

	if evt.Usage != nil {
		usage := anthropicUsageFromResponsesUsage(evt.Usage)
		state.InputTokens = usage.InputTokens
		state.OutputTokens = usage.OutputTokens
		state.CacheReadInputTokens = usage.CacheReadInputTokens
		state.CacheCreationInputTokens = usage.CacheCreationInputTokens
	}
	if evt.Response != nil {
		if evt.Response.ID != "" {
			state.ResponseID = evt.Response.ID
		}
		if state.Model == "" {
			state.Model = evt.Response.Model
		}
		if evt.Response.Usage != nil {
			usage := anthropicUsageFromResponsesUsage(evt.Response.Usage)
			state.InputTokens = usage.InputTokens
			state.OutputTokens = usage.OutputTokens
			state.CacheReadInputTokens = usage.CacheReadInputTokens
			state.CacheCreationInputTokens = usage.CacheCreationInputTokens
		}
		events = append(events, resToAnthHandleTerminalOutput(evt.Response, state)...)
	}

	stopReason := responsesStatusToAnthropicStopReason(evt.Response, state.HasToolCall, state.refused)
	state.refused = stopReason == "refusal"

	events = append(events,
		AnthropicStreamEvent{
			Type: "message_delta",
			Delta: &AnthropicDelta{
				StopReason: stopReason,
			},
			Usage: &AnthropicUsage{
				InputTokens:                     state.InputTokens,
				OutputTokens:                    state.OutputTokens,
				CacheReadInputTokens:            state.CacheReadInputTokens,
				CacheCreationInputTokens:        state.CacheCreationInputTokens,
				CacheCreationInputTokensPresent: true,
				CacheReadInputTokensPresent:     true,
			},
		},
		AnthropicStreamEvent{Type: "message_stop"},
	)
	state.MessageStopSent = true
	return events
}

func resToAnthHandleTerminalOutput(resp *ResponsesResponse, state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if resp == nil || state.ContentBlockOpen || state.ContentBlockIndex > 0 {
		return nil
	}
	anthropicResp := ResponsesToAnthropic(resp, state.Model)
	state.refused = state.refused || AnthropicStopReasonString(anthropicResp.StopReason) == "refusal"
	var blocks []AnthropicContentBlock
	for _, block := range anthropicResp.Content {
		switch block.Type {
		case "text":
			if block.Text != "" {
				blocks = append(blocks, block)
			}
		case "thinking":
			if block.Thinking != "" {
				blocks = append(blocks, block)
			}
		case "tool_use", "server_tool_use", "web_search_tool_result":
			blocks = append(blocks, block)
		}
	}
	if len(blocks) == 0 {
		return nil
	}

	var events []AnthropicStreamEvent
	if !state.MessageStartSent {
		state.MessageStartSent = true
		events = append(events, AnthropicStreamEvent{
			Type: "message_start",
			Message: &AnthropicResponse{
				ID:      state.ResponseID,
				Type:    "message",
				Role:    "assistant",
				Content: []AnthropicContentBlock{},
				Model:   state.Model,
				Usage: AnthropicUsage{
					InputTokens:  state.InputTokens,
					OutputTokens: 0,
				},
			},
		})
	}

	for _, block := range blocks {
		idx := state.ContentBlockIndex
		startBlock := block
		switch block.Type {
		case "text":
			startBlock.Text = ""
		case "thinking":
			startBlock.Thinking = ""
		case "tool_use", "server_tool_use":
			state.HasToolCall = true
		}
		events = append(events, AnthropicStreamEvent{
			Type:         "content_block_start",
			Index:        &idx,
			ContentBlock: &startBlock,
		})
		switch block.Type {
		case "text":
			events = append(events, AnthropicStreamEvent{
				Type:  "content_block_delta",
				Index: &idx,
				Delta: &AnthropicDelta{
					Type: "text_delta",
					Text: block.Text,
				},
			})
		case "thinking":
			events = append(events, AnthropicStreamEvent{
				Type:  "content_block_delta",
				Index: &idx,
				Delta: &AnthropicDelta{
					Type:     "thinking_delta",
					Thinking: block.Thinking,
				},
			})
		}
		events = append(events, AnthropicStreamEvent{
			Type:  "content_block_stop",
			Index: &idx,
		})
		state.ContentBlockIndex++
	}
	return events
}

func closeCurrentBlock(state *ResponsesEventToAnthropicState) []AnthropicStreamEvent {
	if !state.ContentBlockOpen {
		return nil
	}
	idx := state.ContentBlockIndex
	var events []AnthropicStreamEvent
	// Emit signature_delta before stop so Claude clients retain encrypted
	// reasoning for the next turn (required for Grok multi-turn cache).
	if state.CurrentBlockType == "thinking" {
		if sig := strings.TrimSpace(state.PendingThinkingSignature); sig != "" {
			events = append(events, AnthropicStreamEvent{
				Type:  "content_block_delta",
				Index: &idx,
				Delta: &AnthropicDelta{
					Type:      "signature_delta",
					Signature: sig,
				},
			})
		}
		state.PendingThinkingSignature = ""
	}
	state.ContentBlockOpen = false
	state.ContentBlockIndex++
	state.CurrentBlockType = ""
	state.CurrentToolName = ""
	state.CurrentToolArgs = ""
	state.currentToolArgsBuffer = nil
	state.currentToolArgsValidation = nil
	state.CurrentToolHadDelta = false
	events = append(events, AnthropicStreamEvent{
		Type:  "content_block_stop",
		Index: &idx,
	})
	return events
}

// Refused reports a structured terminal refusal even when it has no visible explanation.
func (s *ResponsesEventToAnthropicState) Refused() bool { return s.refused }
