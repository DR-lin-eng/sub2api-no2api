package apicompat

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

// ---------------------------------------------------------------------------
// Non-streaming: ResponsesResponse → ChatCompletionsResponse
// ---------------------------------------------------------------------------

// ResponsesToChatCompletions converts a Responses API response into a Chat
// Completions response. Text output items are concatenated into
// choices[0].message.content, refusal parts into choices[0].message.refusal;
// function_call items become tool_calls.
func ResponsesToChatCompletions(resp *ResponsesResponse, model string) *ChatCompletionsResponse {
	return ResponsesToChatCompletionsWithOptions(resp, model, ResponsesToChatCompletionsOptions{})
}

type ResponsesToChatCompletionsOptions struct{ AnthropicReasoningDetails bool }

func ResponsesToChatCompletionsWithOptions(resp *ResponsesResponse, model string, opts ResponsesToChatCompletionsOptions) *ChatCompletionsResponse {
	var details []ChatReasoningDetail
	id := resp.ID
	if id == "" {
		id = generateChatCmplID()
	}

	out := &ChatCompletionsResponse{
		ID:      id,
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   model,
	}

	var contentText string
	var refusalText string
	var contentBuffer, refusalBuffer, reasoningText strings.Builder
	var reasoningJoiner ReasoningJoiner
	var toolCalls []ChatToolCall
	var annotations []ChatAnnotation
	textRuneOffset := 0

	for index, item := range resp.Output {
		switch item.Type {
		case "message":
			for _, part := range item.Content {
				switch {
				case part.Type == "output_text":
					if len(part.Annotations) > 0 {
						for _, ann := range part.Annotations {
							if chatAnn, ok := responsesAnnotationToChat(ann, textRuneOffset); ok {
								annotations = append(annotations, chatAnn)
							}
						}
					}
					if part.Text != "" {
						contentText = appendStreamFragment(&contentBuffer, contentText, part.Text)
						textRuneOffset += utf8.RuneCountInString(part.Text)
					}
				case part.Type == "refusal" && part.Refusal != "":
					refusalText = appendStreamFragment(&refusalBuffer, refusalText, part.Refusal)
				}
			}
		case "function_call":
			toolCalls = append(toolCalls, ChatToolCall{
				ID:   item.CallID,
				Type: "function",
				Function: ChatFunctionCall{
					Name:      item.Name,
					Arguments: item.Arguments,
				},
			})
		case "reasoning":
			_, _ = reasoningText.WriteString(responsesReasoningText(&reasoningJoiner, index, item))
			if opts.AnthropicReasoningDetails {
				if detail, ok := anthropicThinkingReasoningDetail(item.EncryptedContent, len(details)); ok {
					details = append(details, detail)
				}
			}
		case "web_search_call":
			// silently consumed — results already incorporated into text output
		}
	}

	msg := ChatMessage{Role: "assistant", Refusal: refusalText}
	if len(details) > 0 {
		msg.ReasoningDetails, _ = jsonx.Marshal(details)
	}
	if len(toolCalls) > 0 {
		msg.ToolCalls = toolCalls
	}
	if len(annotations) > 0 {
		msg.Annotations = annotations
	}
	if contentText != "" {
		raw, _ := jsonx.Marshal(contentText)
		msg.Content = raw
	}
	if reasoningText.Len() > 0 {
		msg.ReasoningContent = reasoningText.String()
	}

	finishReason := responsesStatusToChatFinishReason(resp.Status, resp.IncompleteDetails, toolCalls)

	out.Choices = []ChatChoice{{
		Index:        0,
		Message:      msg,
		FinishReason: finishReason,
	}}

	out.Usage = chatUsageFromResponsesUsage(resp.Usage)

	return out
}

func responsesStatusToChatFinishReason(status string, details *ResponsesIncompleteDetails, toolCalls []ChatToolCall) string {
	switch status {
	case "incomplete":
		if details != nil {
			switch details.Reason {
			case "max_output_tokens":
				return "length"
			case "content_filter":
				return "content_filter"
			}
		}
		return "stop"
	case "completed":
		if len(toolCalls) > 0 {
			return "tool_calls"
		}
		return "stop"
	default:
		return "stop"
	}
}

// ---------------------------------------------------------------------------
// Streaming: ResponsesStreamEvent → []ChatCompletionsChunk (stateful converter)
// ---------------------------------------------------------------------------

// ResponsesEventToChatState tracks state for converting a sequence of Responses
// SSE events into Chat Completions SSE chunks.
type ResponsesEventToChatState struct {
	ID                        string
	Model                     string
	Created                   int64
	SentRole                  bool
	SawToolCall               bool
	SawText                   bool
	Finalized                 bool        // true after finish chunk has been emitted
	NextToolCallIndex         int         // next sequential tool_call index to assign
	OutputIndexToToolIndex    map[int]int // Responses output_index → Chat tool_calls index
	arguments                 map[int]*chatArgumentProgress
	refusal                   *chatRefusalStream
	IncludeUsage              bool
	Usage                     *ChatUsage
	XAIServerSideSearch       bool
	reasoningJoiner           ReasoningJoiner
	AnthropicReasoningDetails bool
	NextReasoningIndex        int
}

// NewResponsesEventToChatState returns an initialised stream state.
func NewResponsesEventToChatState() *ResponsesEventToChatState {
	return &ResponsesEventToChatState{
		ID:                     generateChatCmplID(),
		Created:                time.Now().Unix(),
		OutputIndexToToolIndex: make(map[int]int),
	}
}

// ResponsesEventToChatChunks converts a single Responses SSE event into zero
// or more Chat Completions chunks, updating state as it goes.
func ResponsesEventToChatChunks(evt *ResponsesStreamEvent, state *ResponsesEventToChatState) []ChatCompletionsChunk {
	switch evt.Type {
	case "response.created":
		return resToChatHandleCreated(evt, state)
	case "response.output_text.delta":
		return resToChatHandleTextDelta(evt, state)
	case "response.output_text.annotation.added":
		return resToChatHandleTextAnnotationAdded(evt, state)
	case "response.refusal.delta":
		return resToChatRefusal(evt, state, evt.Delta)
	case "response.refusal.done":
		return resToChatRefusal(evt, state, evt.Refusal)
	case "response.content_part.done":
		if evt.Part != nil && evt.Part.Type == "refusal" {
			return resToChatRefusal(evt, state, evt.Part.Refusal)
		}
		return nil
	case "response.output_item.done":
		if evt.Item != nil && evt.Item.Type == "message" {
			return resToChatRefusal(evt, state, chatRefusalText(*evt.Item))
		}
		return resToChatHandleOutputItemDone(evt, state)
	case "response.output_item.added":
		if evt.OutputIndex == state.reasoningJoiner.item {
			state.reasoningJoiner.item = -1
		}
		return resToChatHandleOutputItemAdded(evt, state)
	case "response.function_call_arguments.delta",
		// custom/freeform 工具（如新版 apply_patch）的输入增量与 function_call 参数增量同形，
		// 均按 OutputIndex 累加到对应工具调用。
		"response.custom_tool_call_input.delta":
		return resToChatHandleFuncArgsDelta(evt, state)
	case "response.function_call_arguments.done", "response.custom_tool_call_input.done":
		return resToChatHandleFuncArgsDone(evt, state)
	case "response.reasoning_summary_text.delta",
		// 原始推理文本增量（真实 Codex 客户端消费的 reasoning_text.delta），
		// 与 reasoning summary 一样映射为 reasoning_content。
		"response.reasoning_text.delta":
		return resToChatHandleReasoningDelta(evt, state)
	case "response.reasoning_summary_text.done":
		return nil
	// response.done 是 Realtime/WS 与项目透传路径使用的终止别名；
	// 普通 Responses HTTP SSE 的公开终止事件仍以 response.completed 为主。
	case "response.completed", "response.done", "response.incomplete", "response.failed":
		return resToChatHandleCompleted(evt, state)
	default:
		return nil
	}
}

// FinalizeResponsesChatStream emits a final chunk with finish_reason if the
// stream ended without a proper completion event (e.g. upstream disconnect).
// It is idempotent: if a completion event already emitted the finish chunk,
// this returns nil.
func FinalizeResponsesChatStream(state *ResponsesEventToChatState) []ChatCompletionsChunk {
	if state.Finalized {
		return nil
	}
	state.Finalized = true

	finishReason := "stop"
	if state.SawToolCall {
		finishReason = "tool_calls"
	}

	chunks := []ChatCompletionsChunk{makeChatFinishChunk(state, finishReason)}

	if state.IncludeUsage && state.Usage != nil {
		chunks = append(chunks, ChatCompletionsChunk{
			ID:      state.ID,
			Object:  "chat.completion.chunk",
			Created: state.Created,
			Model:   state.Model,
			Choices: []ChatChunkChoice{},
			Usage:   state.Usage,
		})
	}

	return chunks
}

// ChatChunkToSSE formats a ChatCompletionsChunk as an SSE data line.
func ChatChunkToSSE(chunk ChatCompletionsChunk) (string, error) {
	if sse, ok := chatContentDeltaChunkToSSE(&chunk); ok {
		return sse, nil
	}
	data, err := jsonx.Marshal(chunk)
	if err != nil {
		return "", err
	}
	return "data: " + string(data) + "\n\n", nil
}

// chatContentDeltaChunkToSSE writes the chunk that makes up almost all of a
// stream, one choice carrying only text content, without reflection. The bytes
// are exactly what json.Marshal produces; any other chunk shape is declined.
func chatContentDeltaChunkToSSE(chunk *ChatCompletionsChunk) (string, bool) {
	if chunk.Usage != nil || chunk.SystemFingerprint != "" || chunk.ServiceTier != "" || len(chunk.Choices) != 1 {
		return "", false
	}
	choice := &chunk.Choices[0]
	delta := &choice.Delta
	if choice.FinishReason != nil || delta.Content == nil || delta.Role != "" || delta.Refusal != nil ||
		delta.ReasoningContent != nil || len(delta.ReasoningDetails) != 0 || delta.Reasoning != nil || len(delta.ToolCalls) != 0 || len(delta.Annotations) != 0 {
		return "", false
	}
	// Reserve space for the frame, both signed numbers, and the common
	// unescaped strings. Grow as needed for JSON escapes.
	var buf strings.Builder
	buf.Grow(168 + len(chunk.ID) + len(chunk.Object) + len(chunk.Model) + len(*delta.Content))
	var digits [20]byte
	_, _ = buf.WriteString(`data: {"id":`)
	writeJSONString(&buf, chunk.ID)
	_, _ = buf.WriteString(`,"object":`)
	writeJSONString(&buf, chunk.Object)
	_, _ = buf.WriteString(`,"created":`)
	_, _ = buf.Write(strconv.AppendInt(digits[:0], chunk.Created, 10))
	_, _ = buf.WriteString(`,"model":`)
	writeJSONString(&buf, chunk.Model)
	_, _ = buf.WriteString(`,"choices":[{"index":`)
	_, _ = buf.Write(strconv.AppendInt(digits[:0], int64(choice.Index), 10))
	_, _ = buf.WriteString(`,"delta":{"content":`)
	writeJSONString(&buf, *delta.Content)
	_, _ = buf.WriteString("},\"finish_reason\":null}]}\n\n")
	return buf.String(), true
}

// Leave all strings requiring escaping or UTF-8 replacement to the codec.
func writeJSONString(buf *strings.Builder, s string) {
	for _, r := range s {
		if r < ' ' || r == '"' || r == '\\' || r == '<' || r == '>' || r == '&' ||
			r == '\u2028' || r == '\u2029' || r == utf8.RuneError {
			encoded, _ := jsonx.Marshal(s)
			_, _ = buf.Write(encoded)
			return
		}
	}
	_ = buf.WriteByte('"')
	_, _ = buf.WriteString(s)
	_ = buf.WriteByte('"')
}

// --- internal handlers ---

func resToChatHandleCreated(evt *ResponsesStreamEvent, state *ResponsesEventToChatState) []ChatCompletionsChunk {
	if evt.Response != nil {
		if evt.Response.ID != "" {
			state.ID = evt.Response.ID
		}
		if state.Model == "" && evt.Response.Model != "" {
			state.Model = evt.Response.Model
		}
	}
	// Emit the role chunk.
	if state.SentRole {
		return nil
	}
	state.SentRole = true

	role := "assistant"
	return []ChatCompletionsChunk{makeChatDeltaChunk(state, ChatDelta{Role: role})}
}

func resToChatHandleTextDelta(evt *ResponsesStreamEvent, state *ResponsesEventToChatState) []ChatCompletionsChunk {
	if evt.Delta == "" {
		return nil
	}
	state.SawText = true
	content := evt.Delta
	return []ChatCompletionsChunk{makeChatDeltaChunk(state, ChatDelta{Content: &content})}
}

func resToChatHandleTextAnnotationAdded(evt *ResponsesStreamEvent, state *ResponsesEventToChatState) []ChatCompletionsChunk {
	if evt == nil || evt.Annotation == nil {
		return nil
	}
	chatAnn, ok := responsesAnnotationToChat(*evt.Annotation, 0)
	if !ok {
		return nil
	}
	return []ChatCompletionsChunk{makeChatDeltaChunk(state, ChatDelta{
		Annotations: []ChatAnnotation{chatAnn},
	})}
}

func responsesAnnotationToChat(ann ResponsesAnnotation, runeOffset int) (ChatAnnotation, bool) {
	if ann.Type != "url_citation" || strings.TrimSpace(ann.URL) == "" {
		return ChatAnnotation{}, false
	}
	startIdx := ann.StartIndex
	endIdx := ann.EndIndex
	if runeOffset > 0 && (startIdx > 0 || endIdx > 0) {
		startIdx += runeOffset
		endIdx += runeOffset
	}
	return ChatAnnotation{
		Type: "url_citation",
		URLCitation: &ChatURLCitation{
			URL:        ann.URL,
			Title:      ann.Title,
			StartIndex: startIdx,
			EndIndex:   endIdx,
		},
	}, true
}

// Chat exposes one append-only refusal. Keep the text once and remember where
// each message and content part started so snapshots can only extend it.
type chatRefusalStream struct {
	sent  strings.Builder
	items map[int]*chatRefusalItem
}

type chatRefusalItem struct {
	chatRefusalSpan
	id    string
	parts map[int]*chatRefusalSpan
}

type chatRefusalSpan struct {
	start int // byte offset in chatRefusalStream.sent
	done  bool
}

func (stream *chatRefusalStream) spanFor(evt *ResponsesStreamEvent) *chatRefusalSpan {
	id := evt.ItemID
	if evt.Item != nil && evt.Item.ID != "" {
		id = evt.Item.ID
	}
	item := stream.items[evt.OutputIndex]
	if item == nil || (id != "" && item.id != "" && item.id != id) {
		item = &chatRefusalItem{
			chatRefusalSpan: chatRefusalSpan{start: stream.sent.Len()},
			parts:           make(map[int]*chatRefusalSpan),
		}
		stream.items[evt.OutputIndex] = item
	}
	if item.id == "" {
		item.id = id
	}

	// An item snapshot may omit non-refusal parts and renumber the rest.
	// Match it against the whole message, not individual content indices.
	if evt.Type == "response.output_item.done" {
		return &item.chatRefusalSpan
	}
	if item.done {
		return nil
	}
	if item.parts[evt.ContentIndex] == nil {
		item.parts[evt.ContentIndex] = &chatRefusalSpan{start: stream.sent.Len()}
	}
	return item.parts[evt.ContentIndex]
}

func resToChatRefusal(evt *ResponsesStreamEvent, state *ResponsesEventToChatState, text string) []ChatCompletionsChunk {
	if state.Finalized || text == "" {
		return nil
	}
	if state.refusal == nil {
		state.refusal = &chatRefusalStream{items: make(map[int]*chatRefusalItem)}
	}
	stream := state.refusal
	span := stream.spanFor(evt)
	if span == nil {
		return nil
	}
	if evt.Type == "response.refusal.delta" {
		if span.done {
			return nil
		}
	} else {
		tail, ok := strings.CutPrefix(text, stream.sent.String()[span.start:])
		if !ok {
			return nil
		}
		span.done = true
		if tail == "" {
			return nil
		}
		text = tail
	}
	_, _ = stream.sent.WriteString(text)
	return []ChatCompletionsChunk{makeChatDeltaChunk(state, ChatDelta{Refusal: &text})}
}

func chatRefusalText(items ...ResponsesOutput) string {
	var refusal strings.Builder
	for _, item := range items {
		if item.Type != "message" {
			continue
		}
		for _, part := range item.Content {
			if part.Type == "refusal" {
				_, _ = refusal.WriteString(part.Refusal)
			}
		}
	}
	return refusal.String()
}

func resToChatHandleOutputItemAdded(evt *ResponsesStreamEvent, state *ResponsesEventToChatState) []ChatCompletionsChunk {
	// function_call 与 custom_tool_call（custom/freeform 工具）均按工具调用注册，
	// 以便后续 *_input.delta / *_arguments.delta 能映射到正确的工具索引。
	if evt.Item == nil || (evt.Item.Type != "function_call" && evt.Item.Type != "custom_tool_call") {
		return nil
	}
	if state.XAIServerSideSearch && IsServerSideSearchCall(evt.Item.Type, evt.Item.CallID) {
		return nil
	}

	state.SawToolCall = true
	idx := state.NextToolCallIndex
	state.OutputIndexToToolIndex[evt.OutputIndex] = idx
	state.NextToolCallIndex++

	return []ChatCompletionsChunk{makeChatDeltaChunk(state, ChatDelta{
		ToolCalls: []ChatToolCall{{
			Index: &idx,
			ID:    evt.Item.CallID,
			Type:  "function",
			Function: ChatFunctionCall{
				Name: evt.Item.Name,
			},
		}},
	})}
}

func resToChatHandleFuncArgsDelta(evt *ResponsesStreamEvent, state *ResponsesEventToChatState) []ChatCompletionsChunk {
	if evt.Delta == "" {
		return nil
	}

	idx, ok := state.OutputIndexToToolIndex[evt.OutputIndex]
	if !ok {
		return nil
	}
	progress := state.argumentProgress(evt.OutputIndex)
	if progress.done {
		return nil
	}
	progress.append(evt.Delta)

	return []ChatCompletionsChunk{makeChatDeltaChunk(state, ChatDelta{
		ToolCalls: []ChatToolCall{{
			Index: &idx,
			Function: ChatFunctionCall{
				Arguments: evt.Delta,
			},
		}},
	})}
}

// Keep only a digest and byte count: retaining concatenated deltas is quadratic
// in stream length and needlessly duplicates tool arguments already sent.
type chatArgumentProgress struct {
	digest  hash.Hash
	bytes   int
	done    bool
	scratch [512]byte
}

func (p *chatArgumentProgress) append(delta string) {
	p.hashString(p.digest, delta)
	p.bytes += len(delta)
}

func (p *chatArgumentProgress) hashString(digest hash.Hash, value string) {
	for len(value) > 0 {
		n := copy(p.scratch[:], value)
		_, _ = digest.Write(p.scratch[:n])
		value = value[n:]
	}
}

func (s *ResponsesEventToChatState) argumentProgress(index int) *chatArgumentProgress {
	if s.arguments == nil {
		s.arguments = make(map[int]*chatArgumentProgress)
	}
	if s.arguments[index] == nil {
		s.arguments[index] = &chatArgumentProgress{digest: sha256.New()}
	}
	return s.arguments[index]
}

func resToChatHandleFuncArgsDone(evt *ResponsesStreamEvent, state *ResponsesEventToChatState) []ChatCompletionsChunk {
	idx, ok := state.OutputIndexToToolIndex[evt.OutputIndex]
	if !ok || state.Finalized {
		return nil
	}
	completed := evt.Arguments
	if evt.Type == "response.custom_tool_call_input.done" {
		completed = evt.Input
	}
	progress := state.argumentProgress(evt.OutputIndex)
	if progress.done || len(completed) < progress.bytes {
		return nil
	}
	prefix := sha256.New()
	progress.hashString(prefix, completed[:progress.bytes])
	var expected, digest [sha256.Size]byte
	if !bytes.Equal(prefix.Sum(expected[:0]), progress.digest.Sum(digest[:0])) {
		return nil
	}
	remainder := completed[progress.bytes:]
	progress.done = true
	if remainder == "" {
		return nil
	}
	return []ChatCompletionsChunk{makeChatDeltaChunk(state, ChatDelta{
		ToolCalls: []ChatToolCall{{Index: &idx, Function: ChatFunctionCall{Arguments: remainder}}},
	})}
}

func resToChatHandleReasoningDelta(evt *ResponsesStreamEvent, state *ResponsesEventToChatState) []ChatCompletionsChunk {
	if evt.Delta == "" {
		return nil
	}
	reasoning := state.reasoningJoiner.Join(evt.OutputIndex, evt.SummaryIndex, evt.Delta)
	return []ChatCompletionsChunk{makeChatDeltaChunk(state, ChatDelta{ReasoningContent: &reasoning})}
}

func resToChatHandleCompleted(evt *ResponsesStreamEvent, state *ResponsesEventToChatState) []ChatCompletionsChunk {
	if state.Finalized {
		return nil
	}
	state.Finalized = true
	finishReason := "stop"

	if evt.Usage != nil {
		state.Usage = chatUsageFromResponsesUsage(evt.Usage)
	}
	if evt.Response != nil {
		if evt.Response.Usage != nil {
			state.Usage = chatUsageFromResponsesUsage(evt.Response.Usage)
		}

		switch evt.Response.Status {
		case "incomplete":
			if evt.Response.IncompleteDetails != nil {
				switch evt.Response.IncompleteDetails.Reason {
				case "max_output_tokens":
					finishReason = "length"
				case "content_filter":
					finishReason = "content_filter"
				}
			}
		case "completed":
			if state.SawToolCall {
				finishReason = "tool_calls"
			}
		}
	} else if state.SawToolCall {
		finishReason = "tool_calls"
	}

	var chunks []ChatCompletionsChunk
	if evt.Response != nil && evt.Type != "response.failed" {
		var sent string
		if state.refusal != nil {
			sent = state.refusal.sent.String()
		}
		if tail, ok := strings.CutPrefix(chatRefusalText(evt.Response.Output...), sent); ok && tail != "" {
			chunks = append(chunks, makeChatDeltaChunk(state, ChatDelta{Refusal: &tail}))
		}
	}
	chunks = append(chunks, makeChatFinishChunk(state, finishReason))

	if state.IncludeUsage && state.Usage != nil {
		chunks = append(chunks, ChatCompletionsChunk{
			ID:      state.ID,
			Object:  "chat.completion.chunk",
			Created: state.Created,
			Model:   state.Model,
			Choices: []ChatChunkChoice{},
			Usage:   state.Usage,
		})
	}

	return chunks
}

func chatUsageFromResponsesUsage(u *ResponsesUsage) *ChatUsage {
	if u == nil {
		return nil
	}
	usage := &ChatUsage{
		PromptTokens:     u.InputTokens,
		CompletionTokens: u.OutputTokens,
		TotalTokens:      u.InputTokens + u.OutputTokens,
	}
	usage.PromptTokensDetails = promptDetailsFromResponses(u.InputTokensDetails)
	if u.CacheCreationInputTokens > 0 {
		if usage.PromptTokensDetails == nil {
			usage.PromptTokensDetails = &ChatTokenDetails{}
		}
		if usage.PromptTokensDetails.CacheWriteTokens == 0 && usage.PromptTokensDetails.CacheCreationTokens == 0 {
			usage.PromptTokensDetails.CacheCreationTokens = u.CacheCreationInputTokens
		}
	}
	usage.CompletionTokensDetails = completionDetailsFromResponses(u.OutputTokensDetails)
	return usage
}

// promptDetailsFromResponses maps Responses-API input_tokens_details into a
// Chat-Completions prompt_tokens_details. Returns nil when nothing would be
// emitted, so upstreams that do not break down prompt usage stay clean.
func promptDetailsFromResponses(src *ResponsesInputTokensDetails) *ChatTokenDetails {
	if src == nil {
		return nil
	}
	if src.CachedTokens == 0 && src.AudioTokens == 0 && src.CacheCreationTokens == 0 && src.CacheWriteTokens == 0 {
		return nil
	}
	return &ChatTokenDetails{
		CachedTokens:        src.CachedTokens,
		AudioTokens:         src.AudioTokens,
		CacheCreationTokens: src.CacheCreationTokens,
		CacheWriteTokens:    src.CacheWriteTokens,
	}
}

// completionDetailsFromResponses maps Responses-API output_tokens_details
// into a Chat-Completions completion_tokens_details. Mirrors the OpenAI
// official CompletionUsage schema: reasoning_tokens, audio_tokens, and
// the predicted-outputs accepted/rejected counts. Returns nil when nothing
// would be emitted so non-reasoning, non-audio responses stay clean.
func completionDetailsFromResponses(src *ResponsesOutputTokensDetails) *ChatTokenDetails {
	if src == nil {
		return nil
	}
	if src.ReasoningTokens == 0 && src.AudioTokens == 0 &&
		src.AcceptedPredictionTokens == 0 && src.RejectedPredictionTokens == 0 {
		return nil
	}
	return &ChatTokenDetails{
		ReasoningTokens:          src.ReasoningTokens,
		AudioTokens:              src.AudioTokens,
		AcceptedPredictionTokens: src.AcceptedPredictionTokens,
		RejectedPredictionTokens: src.RejectedPredictionTokens,
	}
}

func makeChatDeltaChunk(state *ResponsesEventToChatState, delta ChatDelta) ChatCompletionsChunk {
	return ChatCompletionsChunk{
		ID:      state.ID,
		Object:  "chat.completion.chunk",
		Created: state.Created,
		Model:   state.Model,
		Choices: []ChatChunkChoice{{
			Index:        0,
			Delta:        delta,
			FinishReason: nil,
		}},
	}
}

func makeChatFinishChunk(state *ResponsesEventToChatState, finishReason string) ChatCompletionsChunk {
	empty := ""
	return ChatCompletionsChunk{
		ID:      state.ID,
		Object:  "chat.completion.chunk",
		Created: state.Created,
		Model:   state.Model,
		Choices: []ChatChunkChoice{{
			Index:        0,
			Delta:        ChatDelta{Content: &empty},
			FinishReason: &finishReason,
		}},
	}
}

// generateChatCmplID returns a "chatcmpl-" prefixed random hex ID.
func generateChatCmplID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "chatcmpl-" + hex.EncodeToString(b)
}

// ---------------------------------------------------------------------------
// BufferedResponseAccumulator: accumulates SSE delta events for non-streaming
// paths where the terminal event may have empty output.
// ---------------------------------------------------------------------------

type bufferedFuncCall struct {
	ServerSideSearch      bool
	CallID                string
	Name                  string
	Namespace             string
	EncryptedFunctionArgs json.RawMessage
	EncryptedContent      string
	Args                  strings.Builder
}

// BufferedResponseAccumulator collects content from Responses SSE delta events
// so that non-streaming handlers can reconstruct output when the terminal event
// (response.completed / response.done) carries an empty output array.
// Its zero value is ready to use.
type BufferedResponseAccumulator struct {
	XAIServerSideSearch  bool
	text                 strings.Builder
	refusal              strings.Builder
	reasoning            strings.Builder
	reasoningJoiner      ReasoningJoiner
	funcCalls            []*bufferedFuncCall
	outputIndexToFuncIdx map[int]int
}

// NewBufferedResponseAccumulator returns an initialised accumulator.
func NewBufferedResponseAccumulator() *BufferedResponseAccumulator {
	return &BufferedResponseAccumulator{
		outputIndexToFuncIdx: make(map[int]int),
	}
}

// ProcessEvent inspects a single Responses SSE event and accumulates any
// content it carries. Only delta events that contribute to the final output
// are handled; all other event types are silently ignored.
func (a *BufferedResponseAccumulator) ProcessEvent(event *ResponsesStreamEvent) {
	switch event.Type {
	case "response.output_text.delta":
		if event.Delta != "" {
			_, _ = a.text.WriteString(event.Delta)
		}
	case "response.refusal.delta":
		if event.Delta != "" {
			_, _ = a.refusal.WriteString(event.Delta)
		}
	case "response.output_item.added":
		if event.OutputIndex == a.reasoningJoiner.item {
			a.reasoningJoiner.item = -1
		}
		if event.Item != nil && (event.Item.Type == "function_call" || event.Item.Type == "custom_tool_call") {
			if a.outputIndexToFuncIdx == nil {
				a.outputIndexToFuncIdx = make(map[int]int)
			}
			idx := len(a.funcCalls)
			a.outputIndexToFuncIdx[event.OutputIndex] = idx
			a.funcCalls = append(a.funcCalls, &bufferedFuncCall{
				ServerSideSearch:      a.XAIServerSideSearch && IsServerSideSearchCall(event.Item.Type, event.Item.CallID),
				CallID:                event.Item.CallID,
				Name:                  event.Item.Name,
				Namespace:             event.Item.Namespace,
				EncryptedFunctionArgs: event.Item.EncryptedFunctionArgs,
				EncryptedContent:      event.Item.EncryptedContent,
			})
		}
	case "response.output_item.done":
		if event.Item != nil {
			if idx, ok := a.outputIndexToFuncIdx[event.OutputIndex]; ok {
				call := a.funcCalls[idx]
				if event.Item.Namespace != "" {
					call.Namespace = event.Item.Namespace
				}
				if event.Item.EncryptedContent != "" {
					call.EncryptedContent = event.Item.EncryptedContent
				}
				if event.Item.EncryptedFunctionArgs != nil {
					call.EncryptedFunctionArgs = event.Item.EncryptedFunctionArgs
				}
			}
		}
	case "response.function_call_arguments.delta", "response.custom_tool_call_input.delta":
		if event.Delta != "" {
			if idx, ok := a.outputIndexToFuncIdx[event.OutputIndex]; ok {
				_, _ = a.funcCalls[idx].Args.WriteString(event.Delta)
			}
		}
	case "response.function_call_arguments.done", "response.custom_tool_call_input.done":
		completed := event.Arguments
		if event.Type == "response.custom_tool_call_input.done" {
			completed = event.Input
		}
		if idx, ok := a.outputIndexToFuncIdx[event.OutputIndex]; ok && completed != "" {
			a.funcCalls[idx].Args.Reset()
			_, _ = a.funcCalls[idx].Args.WriteString(completed)
		}
	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		if event.Delta != "" {
			_, _ = a.reasoning.WriteString(a.reasoningJoiner.Join(event.OutputIndex, event.SummaryIndex, event.Delta))
		}
	}
}

// HasContent reports whether any content has been accumulated.
func (a *BufferedResponseAccumulator) HasContent() bool {
	return a.text.Len() > 0 || a.refusal.Len() > 0 || len(a.funcCalls) > 0 || a.reasoning.Len() > 0
}

// BuildOutput constructs a []ResponsesOutput from the accumulated delta
// content. The order matches what ResponsesToChatCompletions expects:
// reasoning → message → function_calls.
func (a *BufferedResponseAccumulator) BuildOutput() []ResponsesOutput {
	var out []ResponsesOutput

	if a.reasoning.Len() > 0 {
		out = append(out, ResponsesOutput{
			Type: "reasoning",
			Summary: []ResponsesSummary{{
				Type: "summary_text",
				Text: a.reasoning.String(),
			}},
		})
	}

	if a.text.Len() > 0 || a.refusal.Len() > 0 {
		var content []ResponsesContentPart
		if a.text.Len() > 0 {
			content = append(content, ResponsesContentPart{Type: "output_text", Text: a.text.String()})
		}
		if a.refusal.Len() > 0 {
			content = append(content, ResponsesContentPart{Type: "refusal", Refusal: a.refusal.String()})
		}
		out = append(out, ResponsesOutput{
			Type:    "message",
			Role:    "assistant",
			Content: content,
		})
	}

	for i := range a.funcCalls {
		if a.funcCalls[i].ServerSideSearch {
			out = append(out, ResponsesOutput{Type: "custom_tool_call", CallID: a.funcCalls[i].CallID, Name: a.funcCalls[i].Name, Input: a.funcCalls[i].Args.String()})
			continue
		}
		out = append(out, ResponsesOutput{
			Type:                  "function_call",
			CallID:                a.funcCalls[i].CallID,
			Name:                  a.funcCalls[i].Name,
			Namespace:             a.funcCalls[i].Namespace,
			EncryptedFunctionArgs: a.funcCalls[i].EncryptedFunctionArgs,
			EncryptedContent:      a.funcCalls[i].EncryptedContent,
			Arguments:             a.funcCalls[i].Args.String(),
		})
	}

	return out
}

// SupplementResponseOutput fills missing terminal output or tool arguments.
// Explicit nonempty terminal arguments remain authoritative.
func (a *BufferedResponseAccumulator) SupplementResponseOutput(resp *ResponsesResponse) {
	if resp == nil {
		return
	}
	if len(resp.Output) == 0 {
		if a.HasContent() {
			resp.Output = a.BuildOutput()
		}
		return
	}
	if a.text.Len() > 0 && !responsesOutputHasText(resp.Output) {
		if !fillResponsesOutputText(resp.Output, a.text.String()) {
			resp.Output = append(resp.Output, ResponsesOutput{Type: "message", Role: "assistant", Content: []ResponsesContentPart{{Type: "output_text", Text: a.text.String()}}})
		}
	}
	byCallID := make(map[string]*bufferedFuncCall, len(a.funcCalls))
	for _, call := range a.funcCalls {
		if _, exists := byCallID[call.CallID]; exists {
			byCallID[call.CallID] = nil
		} else {
			byCallID[call.CallID] = call
		}
	}
	for outputIndex := range resp.Output {
		item := &resp.Output[outputIndex]
		if item.Type != "function_call" && item.Type != "custom_tool_call" {
			continue
		}
		call := byCallID[item.CallID]
		if item.CallID == "" {
			call = nil
			if idx, ok := a.outputIndexToFuncIdx[outputIndex]; ok {
				call = a.funcCalls[idx]
			}
		}
		if call == nil || (item.Name != "" && item.Name != call.Name) {
			continue
		}
		if item.Namespace == "" {
			item.Namespace = call.Namespace
		}
		if item.EncryptedContent == "" {
			item.EncryptedContent = call.EncryptedContent
		}
		if item.EncryptedFunctionArgs == nil {
			item.EncryptedFunctionArgs = call.EncryptedFunctionArgs
		}
		if item.Type == "function_call" && item.Arguments == "" {
			item.Arguments = call.Args.String()
		} else if item.Type == "custom_tool_call" && item.Input == "" {
			item.Input = call.Args.String()
		}
	}
}

// responsesOutputHasText reports whether the terminal output already carries
// usable message text. Whitespace-only text does not count.
func responsesOutputHasText(output []ResponsesOutput) bool {
	for i := range output {
		if output[i].Type != "message" {
			continue
		}
		for _, part := range output[i].Content {
			if part.Type == "output_text" && strings.TrimSpace(part.Text) != "" {
				return true
			}
		}
	}
	return false
}

// fillResponsesOutputText writes text into the first empty output_text part of
// the first message item, adding an output_text part when that message has
// none. It returns false when the output holds no message item, leaving the
// caller to append one.
func fillResponsesOutputText(output []ResponsesOutput, text string) bool {
	for i := range output {
		if output[i].Type != "message" {
			continue
		}
		for j := range output[i].Content {
			if output[i].Content[j].Type != "output_text" {
				continue
			}
			if strings.TrimSpace(output[i].Content[j].Text) == "" {
				output[i].Content[j].Text = text
				return true
			}
		}
		output[i].Content = append(output[i].Content, ResponsesContentPart{
			Type: "output_text",
			Text: text,
		})
		return true
	}
	return false
}
