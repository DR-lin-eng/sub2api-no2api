package apicompat

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
)

// ---------------------------------------------------------------------------
// Non-streaming: AnthropicResponse → ResponsesResponse
// ---------------------------------------------------------------------------

// AnthropicToResponsesResponse converts an Anthropic Messages response into a
// Responses API response. This is the reverse of ResponsesToAnthropic and
// enables Anthropic upstream responses to be returned in OpenAI Responses format.
func AnthropicToResponsesResponse(resp *AnthropicResponse) *ResponsesResponse {
	id := resp.ID
	if id == "" {
		id = generateResponsesID()
	}

	out := &ResponsesResponse{
		ID:        id,
		Object:    "response",
		CreatedAt: time.Now().Unix(),
		Model:     resp.Model,
	}

	var outputs []ResponsesOutput
	var msgParts []ResponsesContentPart

	for _, block := range resp.Content {
		switch block.Type {
		case "thinking", "redacted_thinking":
			if isAnthropicSignedThinkingModel(resp.Model) && (block.Signature != "" || block.Data != "") {
				item := ResponsesOutput{Type: "reasoning", ID: generateItemID(), EncryptedContent: encodeAnthropicThinking(block)}
				if item.EncryptedContent == "" {
					out.Error = &ResponsesError{Code: "thinking_replay_limit", Message: "Signed thinking exceeds the replay limit"}
				}
				if block.Thinking != "" {
					item.Summary = []ResponsesSummary{{Type: "summary_text", Text: block.Thinking}}
				}
				outputs = append(outputs, item)
				continue
			}
			if block.Thinking != "" {
				outputs = append(outputs, ResponsesOutput{
					Type: "reasoning",
					ID:   generateItemID(),
					Summary: []ResponsesSummary{{
						Type: "summary_text",
						Text: block.Thinking,
					}},
				})
			}
		case "text":
			if isAnthropicSignedThinkingModel(resp.Model) && block.Text != "" {
				outputs = append(outputs, ResponsesOutput{Type: "message", ID: generateItemID(), Role: "assistant", Status: "completed", Content: []ResponsesContentPart{{Type: "output_text", Text: block.Text}}})
				continue
			}
			if block.Text != "" {
				msgParts = append(msgParts, ResponsesContentPart{
					Type: "output_text",
					Text: block.Text,
				})
			}
		case "tool_use":
			args := "{}"
			if len(block.Input) > 0 {
				args = string(block.Input)
			}
			outputs = append(outputs, ResponsesOutput{
				Type:      "function_call",
				ID:        generateItemID(),
				CallID:    toResponsesCallID(block.ID),
				Name:      block.Name,
				Arguments: args,
				Status:    "completed",
			})
		}
	}

	// Assemble message output item from text parts
	if len(msgParts) > 0 {
		outputs = append(outputs, ResponsesOutput{
			Type:    "message",
			ID:      generateItemID(),
			Role:    "assistant",
			Content: msgParts,
			Status:  "completed",
		})
	}

	stopReason := AnthropicStopReasonString(resp.StopReason)
	out.Status, out.IncompleteDetails = anthropicResponsesStreamTerminalState(stopReason)
	if len(outputs) == 0 && stopReason == "refusal" {
		outputs = []ResponsesOutput{}
	} else if len(outputs) == 0 {
		outputs = append(outputs, ResponsesOutput{
			Type:    "message",
			ID:      generateItemID(),
			Role:    "assistant",
			Content: []ResponsesContentPart{{Type: "output_text", Text: ""}},
			Status:  "completed",
		})
	}
	out.Output = outputs

	// Map stop_reason → status
	if out.Error != nil {
		out.Status = "failed"
	}

	// Usage
	// Anthropic's input_tokens excludes cache_read/cache_creation, while OpenAI
	// Responses' input_tokens is the total including cached tokens. Add them back
	// when converting so downstream consumers see OpenAI semantics.
	cacheCreationTokens := anthropicCacheCreationInputTokens(resp.Usage)
	totalInputTokens := resp.Usage.InputTokens +
		resp.Usage.CacheReadInputTokens +
		cacheCreationTokens
	out.Usage = &ResponsesUsage{
		InputTokens:              totalInputTokens,
		OutputTokens:             resp.Usage.OutputTokens,
		TotalTokens:              totalInputTokens + resp.Usage.OutputTokens,
		CacheCreationInputTokens: cacheCreationTokens,
	}
	if resp.Usage.CacheReadInputTokens > 0 {
		out.Usage.InputTokensDetails = &ResponsesInputTokensDetails{
			CachedTokens: resp.Usage.CacheReadInputTokens,
		}
	}

	if details := resp.Usage.OutputTokensDetails; details != nil && details.ThinkingTokens != nil {
		out.Usage.OutputTokensDetails = anthropicReasoningDetails(*details.ThinkingTokens, resp.Usage.OutputTokens)
	}
	return out
}

func anthropicReasoningDetails(thinking, total int) *ResponsesOutputTokensDetails {
	if bounded := min(thinking, total); bounded > 0 {
		return &ResponsesOutputTokensDetails{ReasoningTokens: bounded}
	}
	return nil
}

// anthropicStopReasonToResponsesStatus maps Anthropic stop_reason to Responses status.
func anthropicStopReasonToResponsesStatus(stopReason string, blocks []AnthropicContentBlock) string {
	switch stopReason {
	case "max_tokens":
		return "incomplete"
	case "end_turn", "tool_use", "stop_sequence":
		return "completed"
	default:
		return "completed"
	}
}

// ---------------------------------------------------------------------------
// Streaming: AnthropicStreamEvent → []ResponsesStreamEvent (stateful converter)
// ---------------------------------------------------------------------------

// AnthropicEventToResponsesState tracks state for converting a sequence of
// Anthropic SSE events into Responses SSE events.
type AnthropicEventToResponsesState struct {
	CurrentAnnotations []ResponsesAnnotation
	textPartOpen       bool
	ResponseID         string
	Model              string
	Created            int64
	SequenceNumber     int

	// CreatedSent tracks whether response.created has been emitted.
	CreatedSent bool
	// CompletedSent tracks whether the terminal event has been emitted.
	CompletedSent bool

	// Current output tracking
	OutputIndex     int
	CurrentItemID   string
	CurrentItemType string // "message" | "function_call" | "reasoning"

	// For message output: accumulate text parts
	ContentIndex int
	// TextAccum accumulates the current text part so that output_text.done and
	// content_part.done can carry the full text (deltas carry increments only).
	TextAccum  string
	textBuffer strings.Builder

	// For function_call: track per-output info
	CurrentCallID string
	CurrentName   string

	// Content of the currently open item, folded into Outputs when it closes.
	CurrentContent             []ResponsesContentPart // message
	CurrentArgs                string                 // function_call
	PendingToolInput           string                 // Inline arguments, used only when no delta arrives.
	CurrentSummary             string                 // reasoning
	argsBuffer                 strings.Builder
	summaryBuffer              strings.Builder
	CurrentThinking            AnthropicContentBlock
	PreserveThinkingSignatures bool
	thinkingSignature          strings.Builder
	thinkingText               strings.Builder
	thinkingOverflow           bool
	ThinkingReplayError        string

	// Outputs accumulates every closed output item so that response.completed
	// can carry the full output list. The OpenAI SDK's get_final_response()
	// parses the terminal event's response directly; without this, clients see
	// an empty output_text.
	Outputs []ResponsesOutput

	// Usage from message_start / message_delta. InputTokens here follows
	// Anthropic semantics (excludes cached tokens); they are added back when
	// emitting the OpenAI Responses usage.
	InputTokens              int
	OutputTokens             int
	ReasoningTokens          int
	CacheReadInputTokens     int
	CacheCreationInputTokens int
	CacheCreation            AnthropicCacheCreation

	cacheCreationInputTokensPresent     bool
	cacheCreationInputTokensFromDetails bool

	StopReason string
}

// NewAnthropicEventToResponsesState returns an initialised stream state.
func NewAnthropicEventToResponsesState() *AnthropicEventToResponsesState {
	return &AnthropicEventToResponsesState{
		Created: time.Now().Unix(),
	}
}

func (state *AnthropicEventToResponsesState) mergeCacheCreationUsage(usage AnthropicUsage) {
	if usage.HasCacheCreationInputTokens() && (usage.CacheCreationInputTokens > 0 || state.CacheCreationInputTokens <= 0) {
		state.CacheCreationInputTokens = max(usage.CacheCreationInputTokens, 0)
		state.cacheCreationInputTokensPresent = true
		state.cacheCreationInputTokensFromDetails = false
	}
	if usage.CacheCreation != nil {
		if usage.CacheCreation.Ephemeral5mInputTokens != nil {
			tokens := max(*usage.CacheCreation.Ephemeral5mInputTokens, 0)
			state.CacheCreation.Ephemeral5mInputTokens = &tokens
		}
		if usage.CacheCreation.Ephemeral1hInputTokens != nil {
			tokens := max(*usage.CacheCreation.Ephemeral1hInputTokens, 0)
			state.CacheCreation.Ephemeral1hInputTokens = &tokens
		}
	}
	if (!state.cacheCreationInputTokensPresent || state.cacheCreationInputTokensFromDetails || state.CacheCreationInputTokens <= 0) && (state.CacheCreation.Ephemeral5mInputTokens != nil || state.CacheCreation.Ephemeral1hInputTokens != nil) {
		state.CacheCreationInputTokens = anthropicCacheCreationInputTokens(AnthropicUsage{CacheCreation: &state.CacheCreation})
		state.cacheCreationInputTokensFromDetails = true
	}
}

// AnthropicEventToResponsesEvents converts a single Anthropic SSE event into
// zero or more Responses SSE events, updating state as it goes.
func AnthropicEventToResponsesEvents(
	evt *AnthropicStreamEvent,
	state *AnthropicEventToResponsesState,
) []ResponsesStreamEvent {
	switch evt.Type {
	case "message_start":
		return anthToResHandleMessageStart(evt, state)
	case "content_block_start":
		return anthToResHandleContentBlockStart(evt, state)
	case "content_block_delta":
		return anthToResHandleContentBlockDelta(evt, state)
	case "content_block_stop":
		return anthToResHandleContentBlockStop(evt, state)
	case "message_delta":
		return anthToResHandleMessageDelta(evt, state)
	case "message_stop":
		return anthToResHandleMessageStop(state)
	default:
		return nil
	}
}

// AppendTextAnnotations attaches URL citations / annotations to the active or
// most recent assistant message text part and emits response.output_text.annotation.added
// events for streaming clients.
func (state *AnthropicEventToResponsesState) AppendTextAnnotations(annotations []ResponsesAnnotation) []ResponsesStreamEvent {
	if state == nil || len(annotations) == 0 {
		return nil
	}

	var events []ResponsesStreamEvent
	if state.CurrentItemType == "message" && state.textPartOpen {
		baseIdx := len(state.CurrentAnnotations)
		for i, ann := range annotations {
			annCopy := ann
			state.CurrentAnnotations = append(state.CurrentAnnotations, annCopy)
			events = append(events, makeResponsesEvent(state, "response.output_text.annotation.added", &ResponsesStreamEvent{
				OutputIndex:     state.OutputIndex,
				ContentIndex:    state.ContentIndex,
				ItemID:          state.CurrentItemID,
				AnnotationIndex: baseIdx + i,
				Annotation:      &annCopy,
			}))
		}
		return events
	}

	if state.CurrentItemType == "message" {
		for j := len(state.CurrentContent) - 1; j >= 0; j-- {
			if state.CurrentContent[j].Type != "output_text" {
				continue
			}
			baseIdx := len(state.CurrentContent[j].Annotations)
			state.CurrentContent[j].Annotations = append(state.CurrentContent[j].Annotations, annotations...)
			for i, ann := range annotations {
				annCopy := ann
				events = append(events, makeResponsesEvent(state, "response.output_text.annotation.added", &ResponsesStreamEvent{
					OutputIndex:     state.OutputIndex,
					ContentIndex:    j,
					ItemID:          state.CurrentItemID,
					AnnotationIndex: baseIdx + i,
					Annotation:      &annCopy,
				}))
			}
			return events
		}
	}

	// Message item was already closed (e.g. a function_call followed text): attach
	// to the last assistant message's last output_text part so response.completed
	// carries the annotations, and still emit annotation.added events.
	targetOutputIdx := -1
	targetContentIdx := -1
	targetItemID := ""
	baseIdx := 0
	for i := len(state.Outputs) - 1; i >= 0; i-- {
		if state.Outputs[i].Type != "message" {
			continue
		}
		for j := len(state.Outputs[i].Content) - 1; j >= 0; j-- {
			if state.Outputs[i].Content[j].Type == "output_text" {
				targetOutputIdx = i
				targetContentIdx = j
				targetItemID = state.Outputs[i].ID
				baseIdx = len(state.Outputs[i].Content[j].Annotations)
				state.Outputs[i].Content[j].Annotations = append(state.Outputs[i].Content[j].Annotations, annotations...)
				break
			}
		}
		if targetOutputIdx >= 0 {
			break
		}
	}
	if targetOutputIdx < 0 {
		// No assistant output_text part was emitted; do not emit orphan
		// output_text.annotation.added events referencing a nonexistent item.
		return nil
	}
	for i, ann := range annotations {
		annCopy := ann
		events = append(events, makeResponsesEvent(state, "response.output_text.annotation.added", &ResponsesStreamEvent{
			OutputIndex:     targetOutputIdx,
			ContentIndex:    targetContentIdx,
			ItemID:          targetItemID,
			AnnotationIndex: baseIdx + i,
			Annotation:      &annCopy,
		}))
	}
	return events
}

// EmitWebSearchCall closes any currently open output item, emits the lifecycle
// events for a completed web_search_call output item, and records it in Outputs.
func (state *AnthropicEventToResponsesState) EmitWebSearchCall(item ResponsesOutput) []ResponsesStreamEvent {
	if state == nil {
		return nil
	}
	var events []ResponsesStreamEvent
	events = append(events, closeCurrentResponsesItem(state)...)

	if item.Type == "" {
		item.Type = "web_search_call"
	}
	if item.ID == "" {
		item.ID = generateItemID()
	}
	item.Status = "completed"
	outputIdx := state.OutputIndex

	inProgressItem := item
	inProgressItem.Status = "in_progress"
	events = append(events, makeResponsesEvent(state, "response.output_item.added", &ResponsesStreamEvent{
		OutputIndex: outputIdx,
		Item:        &inProgressItem,
	}))
	events = append(events, makeResponsesEvent(state, "response.web_search_call.in_progress", &ResponsesStreamEvent{
		OutputIndex: outputIdx,
		ItemID:      item.ID,
	}))
	events = append(events, makeResponsesEvent(state, "response.web_search_call.searching", &ResponsesStreamEvent{
		OutputIndex: outputIdx,
		ItemID:      item.ID,
	}))
	events = append(events, makeResponsesEvent(state, "response.web_search_call.completed", &ResponsesStreamEvent{
		OutputIndex: outputIdx,
		ItemID:      item.ID,
	}))
	doneItem := item
	events = append(events, makeResponsesEvent(state, "response.output_item.done", &ResponsesStreamEvent{
		OutputIndex: outputIdx,
		Item:        &doneItem,
	}))

	state.Outputs = append(state.Outputs, item)
	state.OutputIndex++
	return events
}

// FinalizeAnthropicResponsesStream emits synthetic termination events if the
// stream ended without a proper message_stop.
func FinalizeAnthropicResponsesStream(state *AnthropicEventToResponsesState) []ResponsesStreamEvent {
	if !state.CreatedSent || state.CompletedSent {
		return nil
	}

	var events []ResponsesStreamEvent

	// Close any open item
	events = append(events, closeCurrentResponsesItem(state)...)

	status, incompleteDetails := anthropicResponsesStreamTerminalState(state.StopReason)
	events = append(events, makeResponsesCompletedEvent(state, status, incompleteDetails))
	state.CompletedSent = true
	return events
}

// ResponsesEventToSSE formats a ResponsesStreamEvent as an SSE data line.
func ResponsesEventToSSE(evt ResponsesStreamEvent) (string, error) {
	// MarshalJSON already produces a complete, escaped JSON document.
	// Wrapping it in another encoder would scan and copy every delta twice.
	data, err := evt.MarshalJSON()
	if err != nil {
		return "", err
	}
	return "event: " + evt.Type + "\ndata: " + string(data) + "\n\n", nil
}

// --- internal handlers ---

func anthToResHandleMessageStart(evt *AnthropicStreamEvent, state *AnthropicEventToResponsesState) []ResponsesStreamEvent {
	if evt.Message != nil {
		state.ResponseID = evt.Message.ID
		state.PreserveThinkingSignatures = state.PreserveThinkingSignatures || isAnthropicSignedThinkingModel(evt.Message.Model) || isAnthropicSignedThinkingModel(state.Model)
		if state.Model == "" {
			state.Model = evt.Message.Model
		}
		if evt.Message.Usage.InputTokens > 0 {
			state.InputTokens = evt.Message.Usage.InputTokens
		}
		if evt.Message.Usage.CacheReadInputTokens > 0 {
			state.CacheReadInputTokens = evt.Message.Usage.CacheReadInputTokens
		}
		if evt.Message.Usage.OutputTokens > 0 {
			state.OutputTokens = evt.Message.Usage.OutputTokens
		}
		if details := evt.Message.Usage.OutputTokensDetails; details != nil && details.ThinkingTokens != nil {
			state.ReasoningTokens = *details.ThinkingTokens
		}
		state.mergeCacheCreationUsage(evt.Message.Usage)
	}

	if state.CreatedSent {
		return nil
	}
	state.CreatedSent = true

	// Emit response.created
	return []ResponsesStreamEvent{makeResponsesCreatedEvent(state)}
}

func anthToResHandleContentBlockStart(evt *AnthropicStreamEvent, state *AnthropicEventToResponsesState) []ResponsesStreamEvent {
	if evt.ContentBlock == nil {
		return nil
	}

	var events []ResponsesStreamEvent

	switch evt.ContentBlock.Type {
	case "thinking", "redacted_thinking":
		if evt.ContentBlock.Type == "redacted_thinking" && !state.PreserveThinkingSignatures {
			return nil
		}
		events = append(events, closeCurrentResponsesItem(state)...)
		state.CurrentThinking = *evt.ContentBlock
		if len(evt.ContentBlock.Signature)+len(evt.ContentBlock.Thinking)+len(evt.ContentBlock.Data) > maxAnthropicThinkingEnvelopeBytes {
			state.thinkingOverflow = true
		} else {
			_, _ = state.thinkingSignature.WriteString(evt.ContentBlock.Signature)
			_, _ = state.thinkingText.WriteString(evt.ContentBlock.Thinking)
		}
		state.CurrentSummary = evt.ContentBlock.Thinking

		state.CurrentItemID = generateItemID()
		state.CurrentItemType = "reasoning"
		state.ContentIndex = 0

		events = append(events, makeResponsesEvent(state, "response.output_item.added", &ResponsesStreamEvent{
			OutputIndex: state.OutputIndex,
			Item: &ResponsesOutput{
				Type: "reasoning",
				ID:   state.CurrentItemID,
			},
		}))

	case "text":
		// If we don't have an open message item, open one
		if state.CurrentItemType != "message" {
			events = append(events, closeCurrentResponsesItem(state)...)

			state.CurrentItemID = generateItemID()
			state.CurrentItemType = "message"
			state.ContentIndex = 0

			events = append(events, makeResponsesEvent(state, "response.output_item.added", &ResponsesStreamEvent{
				OutputIndex: state.OutputIndex,
				Item: &ResponsesOutput{
					Type:   "message",
					ID:     state.CurrentItemID,
					Role:   "assistant",
					Status: "in_progress",
				},
			}))
		}

		// response.content_part.added must precede the output_text.delta events
		// for that part. The message item is added with content: [], and the
		// OpenAI SDK's accumulating stream helper (client.responses.stream) only
		// appends a content part when it sees content_part.added. Without it the
		// following output_text.delta indexes output.content[content_index] and
		// raises IndexError. Raw event iteration
		// (responses.create(stream=True)) does not accumulate, which is why this
		// went unnoticed.
		events = append(events, makeResponsesEvent(state, "response.content_part.added", &ResponsesStreamEvent{
			OutputIndex:  state.OutputIndex,
			ContentIndex: state.ContentIndex,
			ItemID:       state.CurrentItemID,
			Part:         &ResponsesContentPart{Type: "output_text", Text: ""},
		}))
		state.textPartOpen = true
		state.TextAccum = ""
		state.textBuffer.Reset()

	case "tool_use":
		// Close previous item if any
		events = append(events, closeCurrentResponsesItem(state)...)

		state.CurrentItemID = generateItemID()
		state.CurrentItemType = "function_call"
		state.CurrentCallID = toResponsesCallID(evt.ContentBlock.ID)
		state.CurrentName = evt.ContentBlock.Name
		state.PendingToolInput = seedToolArguments(evt.ContentBlock.Input)

		events = append(events, makeResponsesEvent(state, "response.output_item.added", &ResponsesStreamEvent{
			OutputIndex: state.OutputIndex,
			Item: &ResponsesOutput{
				Type:   "function_call",
				ID:     state.CurrentItemID,
				CallID: state.CurrentCallID,
				Name:   state.CurrentName,
				Status: "in_progress",
			},
		}))
	}

	return events
}

func anthToResHandleContentBlockDelta(evt *AnthropicStreamEvent, state *AnthropicEventToResponsesState) []ResponsesStreamEvent {
	if evt.Delta == nil {
		return nil
	}

	switch evt.Delta.Type {
	case "text_delta":
		if evt.Delta.Text == "" {
			return nil
		}
		state.TextAccum = appendStreamFragment(&state.textBuffer, state.TextAccum, evt.Delta.Text)
		return []ResponsesStreamEvent{makeResponsesEvent(state, "response.output_text.delta", &ResponsesStreamEvent{
			OutputIndex:  state.OutputIndex,
			ContentIndex: state.ContentIndex,
			Delta:        evt.Delta.Text,
			ItemID:       state.CurrentItemID,
		})}

	case "thinking_delta":
		if evt.Delta.Thinking == "" {
			return nil
		}
		if state.PreserveThinkingSignatures {
			if state.thinkingText.Len()+state.thinkingSignature.Len()+len(state.CurrentThinking.Data)+len(evt.Delta.Thinking) <= maxAnthropicThinkingEnvelopeBytes {
				_, _ = state.thinkingText.WriteString(evt.Delta.Thinking)
			} else {
				state.thinkingOverflow = true
			}
		} else {
			state.CurrentSummary = appendStreamFragment(&state.summaryBuffer, state.CurrentSummary, evt.Delta.Thinking)
		}
		return []ResponsesStreamEvent{makeResponsesEvent(state, "response.reasoning_summary_text.delta", &ResponsesStreamEvent{
			OutputIndex:  state.OutputIndex,
			SummaryIndex: 0,
			Delta:        evt.Delta.Thinking,
			ItemID:       state.CurrentItemID,
		})}

	case "input_json_delta":
		if evt.Delta.PartialJSON == "" {
			return nil
		}
		state.PendingToolInput = ""
		state.CurrentArgs = appendStreamFragment(&state.argsBuffer, state.CurrentArgs, evt.Delta.PartialJSON)
		return []ResponsesStreamEvent{makeResponsesEvent(state, "response.function_call_arguments.delta", &ResponsesStreamEvent{
			OutputIndex: state.OutputIndex,
			Delta:       evt.Delta.PartialJSON,
			ItemID:      state.CurrentItemID,
			CallID:      state.CurrentCallID,
			Name:        state.CurrentName,
		})}

	case "signature_delta":
		if state.PreserveThinkingSignatures && state.CurrentItemType == "reasoning" {
			if state.thinkingText.Len()+state.thinkingSignature.Len()+len(state.CurrentThinking.Data)+len(evt.Delta.Signature) <= maxAnthropicThinkingEnvelopeBytes {
				_, _ = state.thinkingSignature.WriteString(evt.Delta.Signature)
			} else {
				state.thinkingOverflow = true
			}
		}
		return nil
	}

	return nil
}

func anthToResHandleContentBlockStop(evt *AnthropicStreamEvent, state *AnthropicEventToResponsesState) []ResponsesStreamEvent {
	switch state.CurrentItemType {
	case "reasoning":
		if state.PreserveThinkingSignatures {
			state.CurrentSummary = state.thinkingText.String()
		}
		// Emit reasoning summary done + output item done
		events := []ResponsesStreamEvent{
			makeResponsesEvent(state, "response.reasoning_summary_text.done", &ResponsesStreamEvent{
				OutputIndex:  state.OutputIndex,
				SummaryIndex: 0,
				ItemID:       state.CurrentItemID,
				Text:         state.CurrentSummary,
			}),
		}
		events = append(events, closeCurrentResponsesItem(state)...)
		return events

	case "function_call":
		var events []ResponsesStreamEvent
		if state.CurrentArgs == "" && state.PendingToolInput != "" {
			state.CurrentArgs = state.PendingToolInput
			events = append(events, makeResponsesEvent(state, "response.function_call_arguments.delta", &ResponsesStreamEvent{
				OutputIndex: state.OutputIndex,
				Delta:       state.PendingToolInput,
				ItemID:      state.CurrentItemID,
				CallID:      state.CurrentCallID,
				Name:        state.CurrentName,
			}))
		}
		state.PendingToolInput = ""
		// The done event repeats exactly the arguments emitted by deltas.
		events = append(events, makeResponsesEvent(state, "response.function_call_arguments.done", &ResponsesStreamEvent{
			OutputIndex: state.OutputIndex,
			ItemID:      state.CurrentItemID,
			CallID:      state.CurrentCallID,
			Name:        state.CurrentName,
			Arguments:   state.CurrentArgs,
		}))
		events = append(events, closeCurrentResponsesItem(state)...)
		return events

	case "message":
		// Text block is done: emit output_text.done then content_part.done (the
		// order OpenAI uses), both carrying the part's full text. The message
		// item itself stays open since more blocks may follow.
		text := state.TextAccum
		state.TextAccum = ""
		state.textBuffer.Reset()
		annotations := state.CurrentAnnotations
		state.CurrentAnnotations = nil
		state.textPartOpen = false
		contentIndex := state.ContentIndex
		part := ResponsesContentPart{
			Type:        "output_text",
			Text:        text,
			Annotations: annotations,
		}
		state.CurrentContent = append(state.CurrentContent, part)
		state.ContentIndex++
		return []ResponsesStreamEvent{
			makeResponsesEvent(state, "response.output_text.done", &ResponsesStreamEvent{
				OutputIndex:  state.OutputIndex,
				ContentIndex: contentIndex,
				ItemID:       state.CurrentItemID,
				Text:         text,
			}),
			makeResponsesEvent(state, "response.content_part.done", &ResponsesStreamEvent{
				OutputIndex:  state.OutputIndex,
				ContentIndex: contentIndex,
				ItemID:       state.CurrentItemID,
				Part:         &part,
			}),
		}
	}

	return nil
}

func anthToResHandleMessageDelta(evt *AnthropicStreamEvent, state *AnthropicEventToResponsesState) []ResponsesStreamEvent {
	if evt.Usage != nil {
		if evt.Usage.OutputTokens > 0 {
			state.OutputTokens = evt.Usage.OutputTokens
		}
		if evt.Usage.InputTokens > 0 {
			state.InputTokens = evt.Usage.InputTokens
		}
		if evt.Usage.CacheReadInputTokens > 0 {
			state.CacheReadInputTokens = evt.Usage.CacheReadInputTokens
		}
		if details := evt.Usage.OutputTokensDetails; details != nil && details.ThinkingTokens != nil {
			state.ReasoningTokens = *details.ThinkingTokens
		}
		state.mergeCacheCreationUsage(*evt.Usage)
	}
	if evt.Delta != nil && evt.Delta.StopReason != "" {
		state.StopReason = evt.Delta.StopReason
	}

	return nil
}

func anthToResHandleMessageStop(state *AnthropicEventToResponsesState) []ResponsesStreamEvent {
	if state.CompletedSent {
		return nil
	}

	var events []ResponsesStreamEvent
	events = append(events, closeCurrentResponsesItem(state)...)

	status, incompleteDetails := anthropicResponsesStreamTerminalState(state.StopReason)
	events = append(events, makeResponsesCompletedEvent(state, status, incompleteDetails))
	state.CompletedSent = true
	return events
}

// --- helper functions ---

func anthropicResponsesStreamTerminalState(stopReason string) (string, *ResponsesIncompleteDetails) {
	switch strings.TrimSpace(stopReason) {
	case "max_tokens":
		return "incomplete", &ResponsesIncompleteDetails{Reason: "max_output_tokens"}
	case "refusal":
		return "incomplete", &ResponsesIncompleteDetails{Reason: "content_filter"}
	default:
		return "completed", nil
	}
}

func closeCurrentResponsesItem(state *AnthropicEventToResponsesState) []ResponsesStreamEvent {
	if state.CurrentItemType == "" {
		return nil
	}

	// Assemble the full item: both output_item.done and response.completed must
	// carry its content. Emitting only {type,id,status} makes SDK-side
	// accumulation produce an empty output.
	item := ResponsesOutput{
		Type:   state.CurrentItemType,
		ID:     state.CurrentItemID,
		Status: "completed",
	}
	switch state.CurrentItemType {
	case "message":
		item.Role = "assistant"
		item.Content = state.CurrentContent
	case "function_call":
		item.CallID = state.CurrentCallID
		item.Name = state.CurrentName
		args := state.CurrentArgs
		if args == "" {
			args = "{}"
		}
		item.Arguments = args
	case "reasoning":
		if state.PreserveThinkingSignatures && !state.thinkingOverflow {
			state.CurrentThinking.Thinking = state.thinkingText.String()
			state.CurrentThinking.Signature = state.thinkingSignature.String()
			if state.CurrentThinking.Signature != "" || state.CurrentThinking.Data != "" {
				item.EncryptedContent = encodeAnthropicThinking(state.CurrentThinking)
			}
			state.CurrentSummary = state.CurrentThinking.Thinking
		}
		if state.PreserveThinkingSignatures && (state.thinkingOverflow || ((state.CurrentThinking.Signature != "" || state.CurrentThinking.Data != "") && item.EncryptedContent == "")) {
			state.ThinkingReplayError = "Signed thinking exceeds the replay limit"
		}
		if state.CurrentSummary != "" {
			item.Summary = []ResponsesSummary{{Type: "summary_text", Text: state.CurrentSummary}}
		}
	}
	state.Outputs = append(state.Outputs, item)

	// Reset
	state.CurrentItemType = ""
	state.CurrentItemID = ""
	state.CurrentCallID = ""
	state.CurrentName = ""
	state.CurrentContent = nil
	state.CurrentAnnotations = nil
	state.textPartOpen = false
	state.CurrentArgs = ""
	state.argsBuffer.Reset()
	state.PendingToolInput = ""
	state.CurrentSummary = ""
	state.summaryBuffer.Reset()
	state.CurrentThinking = AnthropicContentBlock{}
	state.thinkingSignature.Reset()
	state.thinkingText.Reset()
	state.thinkingOverflow = false
	state.TextAccum = ""
	state.textBuffer.Reset()
	state.OutputIndex++
	state.ContentIndex = 0

	return []ResponsesStreamEvent{makeResponsesEvent(state, "response.output_item.done", &ResponsesStreamEvent{
		OutputIndex: state.OutputIndex - 1, // Use the index before increment
		Item:        &item,
	})}
}

func makeResponsesCreatedEvent(state *AnthropicEventToResponsesState) ResponsesStreamEvent {
	seq := state.SequenceNumber
	state.SequenceNumber++
	return ResponsesStreamEvent{
		Type:           "response.created",
		SequenceNumber: seq,
		Response: &ResponsesResponse{
			ID:        state.ResponseID,
			Object:    "response",
			CreatedAt: state.Created,
			Model:     state.Model,
			Status:    "in_progress",
			Output:    []ResponsesOutput{},
		},
	}
}

func makeResponsesCompletedEvent(
	state *AnthropicEventToResponsesState,
	status string,
	incompleteDetails *ResponsesIncompleteDetails,
) ResponsesStreamEvent {
	seq := state.SequenceNumber
	state.SequenceNumber++

	// Anthropic's input_tokens excludes cache_read/cache_creation; add them
	// back to match OpenAI Responses semantics where input_tokens is the total.
	totalInputTokens := state.InputTokens + state.CacheReadInputTokens + state.CacheCreationInputTokens
	usage := &ResponsesUsage{
		InputTokens:              totalInputTokens,
		OutputTokens:             state.OutputTokens,
		TotalTokens:              totalInputTokens + state.OutputTokens,
		CacheCreationInputTokens: state.CacheCreationInputTokens,
	}
	if state.CacheReadInputTokens > 0 {
		usage.InputTokensDetails = &ResponsesInputTokensDetails{
			CachedTokens: state.CacheReadInputTokens,
		}
	}

	usage.OutputTokensDetails = anthropicReasoningDetails(state.ReasoningTokens, state.OutputTokens)

	var responseError *ResponsesError
	if state.ThinkingReplayError != "" {
		status = "failed"
		incompleteDetails = nil
		responseError = &ResponsesError{Code: "thinking_replay_limit", Message: state.ThinkingReplayError}
	}
	eventType := "response.completed"
	if status == "incomplete" {
		eventType = "response.incomplete"
	}

	if status == "failed" {
		eventType = "response.failed"
	}

	// Carry the output items accumulated over the stream. The SDK's
	// get_final_response() reads them straight from the terminal event, so an
	// empty list leaves clients with an empty result.
	outputs := state.Outputs
	if outputs == nil {
		outputs = []ResponsesOutput{}
	}

	return ResponsesStreamEvent{
		Type:           eventType,
		SequenceNumber: seq,
		Response: &ResponsesResponse{
			ID:                state.ResponseID,
			Object:            "response",
			CreatedAt:         state.Created,
			Model:             state.Model,
			Status:            status,
			Output:            outputs,
			Usage:             usage,
			IncompleteDetails: incompleteDetails,
			Error:             responseError,
		},
	}
}

func makeResponsesEvent(state *AnthropicEventToResponsesState, eventType string, template *ResponsesStreamEvent) ResponsesStreamEvent {
	seq := state.SequenceNumber
	state.SequenceNumber++

	evt := *template
	evt.Type = eventType
	evt.SequenceNumber = seq
	return evt
}

func generateResponsesID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "resp_" + hex.EncodeToString(b)
}

func generateItemID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "item_" + hex.EncodeToString(b)
}

func seedToolArguments(input json.RawMessage) string {
	trimmed := strings.TrimSpace(string(input))
	switch trimmed {
	case "", "{}", "null":
		return ""
	}
	return trimmed
}

func isAnthropicSignedThinkingModel(model string) bool {
	return claude.SignedThinkingModelID(model) != ""
}
