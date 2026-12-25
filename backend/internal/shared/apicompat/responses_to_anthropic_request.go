package apicompat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

// ResponsesToAnthropicRequest converts a Responses API request into an
// Anthropic Messages request. This is the reverse of AnthropicToResponses and
// enables Anthropic platform groups to accept OpenAI Responses API requests
// by converting them to the native /v1/messages format before forwarding upstream.
func ResponsesToAnthropicRequest(req *ResponsesRequest) (*AnthropicRequest, error) {
	id := claude.SignedThinkingModelID(req.Model)
	isSonnet55 := id == "claude-sonnet-5-5"
	isHaiku55 := id == "claude-haiku-5-5"
	isFableOrMythos52 := id == "claude-fable-5-2" || id == "claude-mythos-5-2"
	isAdaptiveModel := id != ""
	system, messages, err := convertResponsesInputToAnthropicWithAudio(req.Instructions, req.Input, isAdaptiveModel, req.chatInputAudio)
	if err != nil {
		return nil, err
	}

	out := &AnthropicRequest{
		Model:       req.Model,
		Messages:    messages,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stream:      req.Stream,
	}

	if len(system) > 0 {
		out.System = system
	}

	// max_output_tokens → max_tokens
	if req.MaxOutputTokens != nil && *req.MaxOutputTokens > 0 {
		out.MaxTokens = *req.MaxOutputTokens
	}
	if out.MaxTokens == 0 {
		// Anthropic requires max_tokens; default to a sensible value.
		out.MaxTokens = 8192
	}

	// Convert tools
	if len(req.Tools) > 0 {
		out.Tools = convertResponsesToAnthropicTools(req.Tools)
	}

	// Convert tool_choice (reverse of convertAnthropicToolChoiceToResponses)
	if len(req.ToolChoice) > 0 {
		tc, err := convertResponsesToAnthropicToolChoice(req.ToolChoice)
		if err != nil {
			return nil, fmt.Errorf("convert tool_choice: %w", err)
		}
		out.ToolChoice = tc
	}

	// These models reject manual thinking. Opus/Sonnet 5.5 and 5.6 also reject
	// forced tool use; Haiku 5.5 accepts it (starts with the tool call, no thinking
	// block). Sonnet 5.5 supports between_tools to disable up-front thinking;
	// Haiku 5.5 uses disabled (at high effort or below) instead.
	// Resolve the upstream model before conversion: client aliases need not
	// identify a Claude model.
	if isAdaptiveModel {
		var choice struct {
			Type string `json:"type"`
		}
		if len(out.ToolChoice) > 0 {
			if err := jsonx.Unmarshal(out.ToolChoice, &choice); err != nil {
				return nil, fmt.Errorf("invalid tool_choice: %w", err)
			}
		}
		if (choice.Type == "any" || choice.Type == "tool") && !isHaiku55 {
			return nil, fmt.Errorf("%s does not support forced tool_choice; use auto or none", req.Model)
		}
		effort := "medium"
		if isSonnet55 || isFableOrMythos52 {
			effort = "high"
		}
		if isSonnet55 {
			if req.Temperature != nil && *req.Temperature != 1 {
				return nil, fmt.Errorf("claude-sonnet-5-5 does not support non-default temperature")
			}
			if req.TopP != nil && (*req.TopP < 0.99 || *req.TopP > 1) {
				return nil, fmt.Errorf("claude-sonnet-5-5 does not support non-default top_p")
			}
		}
		if isHaiku55 || isFableOrMythos52 || id == claude.Opus56 || id == claude.Sonnet56 {
			if req.Temperature != nil && *req.Temperature != 1 {
				return nil, fmt.Errorf("%s does not support non-default temperature", req.Model)
			}
			if req.TopP != nil && *req.TopP != 0.99 {
				return nil, fmt.Errorf("%s does not support non-default top_p", req.Model)
			}
			if req.Temperature != nil && req.TopP != nil {
				return nil, fmt.Errorf("%s does not allow temperature and top_p together; omit both", req.Model)
			}
		}
		if req.Reasoning != nil && req.Reasoning.Effort != "" {
			effort = req.Reasoning.Effort
		}
		if isSonnet55 && effort == "none" {
			// OpenAI's no-reasoning request maps to Sonnet 5.5's lowest
			// thinking mode. between_tools still preserves signed progress
			// blocks produced during tool use.
			out.Thinking = &AnthropicThinking{Type: "between_tools"}
			if out.OutputConfig == nil {
				out.OutputConfig = &AnthropicOutputConfig{}
			}
			out.OutputConfig.Effort = "low"
			return out, nil
		}
		if isHaiku55 && effort == "none" {
			// Haiku 5.5's lowest thinking mode is disabled (valid at high
			// effort or below); low keeps token spend minimal like Sonnet above.
			out.Thinking = &AnthropicThinking{Type: "disabled"}
			if out.OutputConfig == nil {
				out.OutputConfig = &AnthropicOutputConfig{}
			}
			out.OutputConfig.Effort = "low"
			return out, nil
		}
		switch effort {
		case "low", "medium", "high", "xhigh", "max":
		default:
			return nil, fmt.Errorf("%s does not support reasoning effort %q; use low, medium, high, xhigh or max", req.Model, effort)
		}
		out.Thinking = &AnthropicThinking{Type: "adaptive"}
		out.OutputConfig = &AnthropicOutputConfig{Effort: effort}
		return out, nil
	}

	// reasoning.effort → output_config.effort + thinking
	if req.Reasoning != nil && req.Reasoning.Effort != "" {
		effort := mapResponsesEffortToAnthropic(req.Reasoning.Effort)
		out.OutputConfig = &AnthropicOutputConfig{Effort: effort}
		// Enable thinking for non-low efforts
		if effort != "low" {
			budget := defaultThinkingBudget(effort)
			if budget >= out.MaxTokens {
				if req.MaxOutputTokens != nil && *req.MaxOutputTokens > 0 {
					budget = out.MaxTokens - 1
				} else {
					out.MaxTokens = budget + 1000
				}
			}
			if budget >= defaultThinkingBudget("low") {
				out.Thinking = &AnthropicThinking{Type: "enabled", BudgetTokens: budget}
			}
		}
	}

	return out, nil
}

// defaultThinkingBudget returns a sensible thinking budget based on effort level.
func defaultThinkingBudget(effort string) int {
	switch effort {
	case "low":
		return 1024
	case "medium":
		return 4096
	case "high":
		return 10240
	case "max":
		return 32768
	default:
		return 10240
	}
}

// mapResponsesEffortToAnthropic converts OpenAI Responses reasoning effort to
// Anthropic effort levels. Reverse of mapAnthropicEffortToResponses.
//
//	low    → low
//	medium → medium
//	high   → high
//	xhigh  → max
func mapResponsesEffortToAnthropic(effort string) string {
	if effort == "xhigh" {
		return "max"
	}
	return effort // low→low, medium→medium, high→high, unknown→passthrough
}

// convertResponsesInputToAnthropic extracts system prompt and messages from
// a Responses API instructions + input array. Returns the system as raw JSON
// (for Anthropic's polymorphic system field) and a list of Anthropic messages.
func convertResponsesInputToAnthropic(instructions string, inputRaw json.RawMessage, preserveModes ...bool) (json.RawMessage, []AnthropicMessage, error) {
	preserveThinking := len(preserveModes) > 0 && preserveModes[0]
	return convertResponsesInputToAnthropicWithAudio(instructions, inputRaw, preserveThinking, nil)
}

func convertResponsesInputToAnthropicWithAudio(instructions string, inputRaw json.RawMessage, preserveThinking bool, audioInputs map[int]map[int]string) (json.RawMessage, []AnthropicMessage, error) {
	var systemParts []string
	if strings.TrimSpace(instructions) != "" {
		systemParts = append(systemParts, strings.TrimSpace(instructions))
	}

	if inputStr, ok := decodeContentString(inputRaw); ok {
		content, _ := jsonx.Marshal(inputStr)
		var system json.RawMessage
		if len(systemParts) > 0 {
			system, _ = jsonx.Marshal(strings.Join(systemParts, "\n\n"))
		}
		return system, []AnthropicMessage{{Role: "user", Content: content}}, nil
	}

	var items []ResponsesInputItem
	if err := jsonx.Unmarshal(inputRaw, &items); err != nil {
		return nil, nil, fmt.Errorf("parse responses input: %w", err)
	}

	var turns anthropicTurns
	seenModelOutput := false
	for itemIndex, item := range items {
		if item.Role == "assistant" || item.Type == "function_call" || item.Type == "reasoning" {
			seenModelOutput = true
		}
		switch {
		case item.Role == "system" || item.Role == "developer":
			text := extractTextFromContent(item.Content)
			if text == "" {
				continue
			}
			if !seenModelOutput {
				systemParts = append(systemParts, text)
				continue
			}
			// Keep the cached system prefix stable without moving later instructions across a model turn.
			content, _ := jsonx.Marshal("<system-reminder>\n" + text + "\n</system-reminder>")
			turns.addContent("user", content)

		case item.Type == "function_call":
			// function_call → assistant message with tool_use block
			input := json.RawMessage("{}")
			if item.Arguments != "" {
				input = json.RawMessage(item.Arguments)
			}
			block := AnthropicContentBlock{
				Type:  "tool_use",
				ID:    fromResponsesCallIDToAnthropic(item.CallID),
				Name:  item.Name,
				Input: input,
			}
			// An invalid argument string previously failed to encode just
			// this item. Keep its role boundary without losing sibling calls.
			if !json.Valid(input) {
				turns.add(anthropicTurn{role: "assistant"})
				continue
			}
			turns.add(anthropicTurn{role: "assistant", blocks: []AnthropicContentBlock{block}})

		case item.Type == "function_call_output":
			// function_call_output → user message with tool_result block
			contentJSON := responsesFunctionOutputToAnthropicContent(item)
			block := AnthropicContentBlock{
				Type:      "tool_result",
				ToolUseID: fromResponsesCallIDToAnthropic(item.CallID),
				Content:   contentJSON,
			}
			turns.add(anthropicTurn{role: "user", blocks: []AnthropicContentBlock{block}})

		case item.Type == "reasoning":
			if preserveThinking {
				block, matched, err := decodeAnthropicThinking(item.EncryptedContent)
				if err != nil {
					return nil, nil, err
				}
				if matched {
					turns.add(anthropicTurn{role: "assistant", blocks: []AnthropicContentBlock{block}})
				}
			}

		default:
			// Unknown items keep only recognizable user content.
			role := "user"
			if item.Role == "assistant" {
				role = "assistant"
			}
			turns.addContent(role, item.Content, audioInputs[itemIndex])
		}
	}

	messages, err := turns.pairTools().messages()
	if err != nil {
		return nil, nil, err
	}

	var system json.RawMessage
	if len(systemParts) > 0 {
		system, _ = jsonx.Marshal(strings.Join(systemParts, "\n\n"))
	}

	return system, messages, nil
}

func responsesFunctionOutputToAnthropicContent(item ResponsesInputItem) json.RawMessage {
	if len(item.outputRaw) == 0 {
		output := item.Output
		if output == "" {
			output = "(empty)"
		}
		content, _ := jsonx.Marshal(output)
		return content
	}

	var parts []ResponsesContentPart
	if err := jsonx.Unmarshal(item.outputRaw, &parts); err == nil {
		blocks := make([]AnthropicContentBlock, 0, len(parts))
		for _, part := range parts {
			switch part.Type {
			case "input_text", "output_text", "text":
				if part.Text != "" {
					blocks = append(blocks, AnthropicContentBlock{Type: "text", Text: part.Text})
				}
			case "input_image":
				if source := responsesImageSource(part.ImageURL); source != nil {
					blocks = append(blocks, AnthropicContentBlock{Type: "image", Source: source})
				}
			}
		}
		if len(blocks) > 0 {
			content, _ := jsonx.Marshal(blocks)
			return content
		}
		if len(parts) == 0 {
			content, _ := jsonx.Marshal("(empty)")
			return content
		}
	}

	content, _ := jsonx.Marshal(item.Output)
	return content
}

// extractTextFromContent extracts text from a content field that may be a
// plain string or an array of content parts.
func extractTextFromContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	if s, ok := decodeContentString(raw); ok {
		return s
	}
	var parts []ResponsesContentPart
	if err := jsonx.Unmarshal(raw, &parts); err == nil {
		var texts []string
		for _, p := range parts {
			if (p.Type == "input_text" || p.Type == "output_text" || p.Type == "text") && p.Text != "" {
				texts = append(texts, p.Text)
			}
		}
		return strings.Join(texts, "\n\n")
	}
	return ""
}

func anthropicContentIsEmpty(content json.RawMessage) bool {
	switch string(bytes.TrimSpace(content)) {
	case "", "null", `""`, "[]":
		return true
	default:
		return false
	}
}

func anthropicContentIsOnlyBlankText(blocks []AnthropicContentBlock) bool {
	if len(blocks) == 0 {
		return false
	}
	for _, block := range blocks {
		if block.Type != "text" || strings.TrimSpace(block.Text) != "" {
			return false
		}
	}
	return true
}

func (turns *anthropicTurns) addContent(role string, raw json.RawMessage, audioParts ...map[int]string) {
	if anthropicContentIsEmpty(raw) {
		return
	}
	turn := anthropicTurn{role: role}
	if text, ok := decodeContentString(raw); ok {
		turn.blocks = []AnthropicContentBlock{{Type: "text", Text: text}}
		if role == "user" {
			turn.raw, _ = jsonx.Marshal(text)
		}
	} else {
		var parts []ResponsesContentPart
		if err := jsonx.Unmarshal(raw, &parts); err != nil {
			// Preserve the original fallback for unrecognized content shapes.
			turn.raw = raw
			turn.blocks = parseContentBlocks(raw)
		} else {
			turn.blocks = responsesMessageBlocks(role, parts, audioParts...)
			if len(turn.blocks) == 0 {
				return
			}
		}
	}
	if role == "assistant" && anthropicContentIsOnlyBlankText(turn.blocks) {
		return
	}
	turns.add(turn)
}

func responsesMessageBlocks(role string, parts []ResponsesContentPart, audioParts ...map[int]string) []AnthropicContentBlock {
	var blocks []AnthropicContentBlock
	for partIndex, part := range parts {
		switch {
		case part.Type == "text", role == "assistant" && part.Type == "output_text", role == "user" && part.Type == "input_text":
			if part.Text != "" {
				blocks = append(blocks, AnthropicContentBlock{Type: "text", Text: part.Text})
			}
		case role == "user" && part.Type == "input_image":
			if src := responsesImageSource(part.ImageURL); src != nil {
				blocks = append(blocks, AnthropicContentBlock{Type: "image", Source: src})
			}
		case role == "user" && part.Type == "input_file":
			if src := dataURIToAnthropicFileSource(part.FileData); src != nil {
				kind := "document"
				if len(audioParts) > 0 && audioParts[0][partIndex] == part.FileData {
					kind = "image"
				}
				blocks = append(blocks, AnthropicContentBlock{Type: kind, Source: src})
			}
		}
	}
	return blocks
}

// fromResponsesCallIDToAnthropic converts an OpenAI function call ID back to
// Anthropic format. Reverses toResponsesCallID.
func fromResponsesCallIDToAnthropic(id string) string {
	// If it has our "fc_" prefix wrapping a known Anthropic prefix, strip it
	if after, ok := strings.CutPrefix(id, "fc_"); ok {
		if strings.HasPrefix(after, "toolu_") || strings.HasPrefix(after, "call_") {
			return after
		}
	}
	// Generate a synthetic Anthropic tool ID
	if !strings.HasPrefix(id, "toolu_") && !strings.HasPrefix(id, "call_") {
		return "toolu_" + id
	}
	return id
}

// Keep HTTP(S) references on the wire. Document conversion remains data-only.
func responsesImageSource(raw string) *AnthropicImageSource {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "data:") {
		return dataURIToAnthropicImageSource(raw)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return nil
	}
	return &AnthropicImageSource{Type: "url", URL: raw}
}

// dataURIToAnthropicImageSource parses a data URI into an AnthropicImageSource.
func dataURIToAnthropicImageSource(dataURI string) *AnthropicImageSource {
	if !strings.HasPrefix(dataURI, "data:") {
		return nil
	}
	// Format: data:<media_type>;base64,<data>
	rest := strings.TrimPrefix(dataURI, "data:")
	semicolonIdx := strings.Index(rest, ";")
	if semicolonIdx < 0 {
		return nil
	}
	mediaType := rest[:semicolonIdx]
	rest = rest[semicolonIdx+1:]
	if !strings.HasPrefix(rest, "base64,") {
		return nil
	}
	data := strings.TrimPrefix(rest, "base64,")
	return &AnthropicImageSource{
		Type:      "base64",
		MediaType: mediaType,
		Data:      data,
	}
}

// dataURIToAnthropicFileSource parses a data URI into a document source.
// file_id-only parts are not convertible here and stay dropped.
func dataURIToAnthropicFileSource(fileData string) *AnthropicImageSource {
	return dataURIToAnthropicImageSource(fileData)
}

// parseContentBlocks attempts to parse content as []AnthropicContentBlock.
// If it's a string, wraps it in a text block.
func parseContentBlocks(raw json.RawMessage) []AnthropicContentBlock {
	var blocks []AnthropicContentBlock
	if err := jsonx.Unmarshal(raw, &blocks); err == nil {
		return blocks
	}
	var s string
	if err := jsonx.Unmarshal(raw, &s); err == nil {
		return []AnthropicContentBlock{{Type: "text", Text: s}}
	}
	return nil
}

// convertResponsesToAnthropicTools maps Responses API tools to Anthropic format.
// Reverse of convertAnthropicToolsToResponses.
func convertResponsesToAnthropicTools(tools []ResponsesTool) []AnthropicTool {
	var out []AnthropicTool
	for _, t := range tools {
		switch {
		case strings.HasPrefix(t.Type, "web_search"), t.Type == "google_search":
			out = append(out, AnthropicTool{
				Type: "web_search_20250305",
				Name: "web_search",
			})
		case t.Type == "function":
			out = append(out, AnthropicTool{
				Name:        t.Name,
				Description: t.Description,
				InputSchema: normalizeAnthropicInputSchema(t.Parameters),
			})
		case t.Type == "custom":
			out = append(out, AnthropicTool{
				Name:        t.Name,
				Description: t.Description,
				InputSchema: normalizeAnthropicInputSchema(t.Parameters),
			})
		default:
			// Pass through unknown tool types
			out = append(out, AnthropicTool{
				Type:        t.Type,
				Name:        t.Name,
				Description: t.Description,
				InputSchema: normalizeAnthropicInputSchema(t.Parameters),
			})
		}
	}
	return out
}

// normalizeAnthropicInputSchema ensures input_schema is a valid object schema.
func normalizeAnthropicInputSchema(schema json.RawMessage) json.RawMessage {
	const emptyObjectSchema = `{"type":"object","properties":{}}`

	trimmed := strings.TrimSpace(string(schema))
	if trimmed == "" || trimmed == "null" {
		return json.RawMessage(emptyObjectSchema)
	}

	var m map[string]json.RawMessage
	if err := jsonx.Unmarshal(schema, &m); err != nil {
		return json.RawMessage(`{"type":"object","properties":{}}`)
	}
	if !flattenAnthropicRootUnions(m) {
		return schema
	}

	typeRaw, ok := m["type"]
	if !ok || strings.TrimSpace(string(typeRaw)) == "" || string(typeRaw) == "null" {
		m["type"] = json.RawMessage(`"object"`)
	} else {
		var typ string
		if err := jsonx.Unmarshal(typeRaw, &typ); err != nil || typ != "object" {
			return json.RawMessage(emptyObjectSchema)
		}
	}

	if _, ok := m["properties"]; !ok {
		m["properties"] = json.RawMessage(`{}`)
	}

	out, err := jsonx.Marshal(m)
	if err != nil {
		return json.RawMessage(emptyObjectSchema)
	}
	return out
}

// convertResponsesToAnthropicToolChoice maps Responses tool_choice to Anthropic format.
// Reverse of convertAnthropicToolChoiceToResponses.
//
//	"auto"                                     → {"type":"auto"}
//	"required"                                 → {"type":"any"}
//	"none"                                     → {"type":"none"}
//	{"type":"function","name":"X"}                 → {"type":"tool","name":"X"}
//	{"type":"function","function":{"name":"X"}}     → {"type":"tool","name":"X"} // legacy
func convertResponsesToAnthropicToolChoice(raw json.RawMessage) (json.RawMessage, error) {
	// Try as string first
	var s string
	if err := jsonx.Unmarshal(raw, &s); err == nil {
		switch s {
		case "auto":
			return jsonx.Marshal(map[string]string{"type": "auto"})
		case "required":
			return jsonx.Marshal(map[string]string{"type": "any"})
		case "none":
			return jsonx.Marshal(map[string]string{"type": "none"})
		default:
			return raw, nil
		}
	}

	// Try as object with type=function
	var tc struct {
		Type     string `json:"type"`
		Name     string `json:"name"`
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	}
	if err := jsonx.Unmarshal(raw, &tc); err == nil && tc.Type == "function" {
		name := strings.TrimSpace(tc.Name)
		if name == "" {
			name = strings.TrimSpace(tc.Function.Name)
		}
		if name == "" {
			return raw, nil
		}
		return jsonx.Marshal(map[string]string{
			"type": "tool",
			"name": name,
		})
	}

	// Pass through unknown
	return raw, nil
}
