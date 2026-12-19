package content

import (
	"strings"
	"unicode/utf8"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"

	"github.com/tidwall/gjson"
)

func openAIRequestPayloadView(body []byte) gjson.Result {
	root := jsonview.ParseRaw(body)
	eventType := strings.ToLower(strings.TrimSpace(root.Get("type").String()))
	if strings.HasPrefix(eventType, "response.") {
		if response := root.Get("response"); response.Exists() && response.IsObject() {
			return response
		}
	}
	return root
}

// InferContentModerationProtocol maps an inbound gateway endpoint (and optional
// request body fallback) to the corresponding content moderation protocol.
func InferContentModerationProtocol(inboundEndpoint string, body []byte) string {
	ep := strings.ToLower(strings.TrimSpace(inboundEndpoint))
	switch {
	case strings.Contains(ep, "/messages"):
		return domain.ContentModerationProtocolAnthropicMessages
	case strings.Contains(ep, "/chat/completions"):
		return domain.ContentModerationProtocolOpenAIChat
	case strings.Contains(ep, "/images"):
		return domain.ContentModerationProtocolOpenAIImages
	case strings.Contains(ep, "/responses"):
		return domain.ContentModerationProtocolOpenAIResponses
	case strings.Contains(ep, ":generatecontent"), strings.Contains(ep, ":streamgeneratecontent"):
		return domain.ContentModerationProtocolGemini
	}
	root := openAIRequestPayloadView(body)
	if root.Exists() && root.IsObject() {
		if root.Get("input").Exists() {
			return domain.ContentModerationProtocolOpenAIResponses
		}
		if root.Get("messages").Exists() {
			if root.Get("system").Exists() || root.Get("metadata.user_id").Exists() {
				return domain.ContentModerationProtocolAnthropicMessages
			}
			return domain.ContentModerationProtocolOpenAIChat
		}
		if root.Get("contents").Exists() {
			return domain.ContentModerationProtocolGemini
		}
		if root.Get("prompt").Exists() {
			return domain.ContentModerationProtocolOpenAIImages
		}
	}
	return domain.ContentModerationProtocolOpenAIResponses
}

// ExtractPostModerationAuditText extracts human-readable audit evidence from a
// request body AFTER an upstream safety/cyber/safeguard hit.
//
// Unlike pre-request ExtractContentModerationText (which intentionally inspects
// only the final item when it is a direct user message to avoid re-moderating
// every tool-loop turn), post-upstream audit walks backwards to recover the
// latest user prompt even when the blocked turn ended on a tool output, and
// attaches a concise trailing [Tool Output] excerpt when present. It also
// unwraps Responses WebSocket response.create envelopes.
func ExtractPostModerationAuditText(protocol string, body []byte) string {
	// jsonview aliases the inbound frame. Async work must own only the excerpt.
	return strings.Clone(postModerationAuditText(protocol, body))
}

func postModerationAuditText(protocol string, body []byte) string {
	if len(body) == 0 {
		return ""
	}
	root := openAIRequestPayloadView(body)
	if !root.Exists() || !root.IsObject() {
		return ""
	}
	if strings.TrimSpace(protocol) == "" {
		protocol = InferContentModerationProtocol("", body)
	}

	var latestUserText string
	var trailingToolText string

	switch protocol {
	case domain.ContentModerationProtocolAnthropicMessages:
		latestUserText, trailingToolText = extractPostAuditAnthropicMessages(root.Get("messages"))
	case domain.ContentModerationProtocolOpenAIChat:
		latestUserText, trailingToolText = extractPostAuditOpenAIChat(root.Get("messages"))
	case domain.ContentModerationProtocolOpenAIResponses:
		latestUserText, trailingToolText = extractPostAuditOpenAIResponses(root.Get("input"))
		if latestUserText == "" && trailingToolText == "" && root.Get("messages").Exists() {
			latestUserText, trailingToolText = extractPostAuditOpenAIChat(root.Get("messages"))
		}
	case domain.ContentModerationProtocolOpenAIImages:
		latestUserText = cleanPostAuditMultilineText(root.Get("prompt").String())
	case domain.ContentModerationProtocolGemini:
		latestUserText = extractPostAuditGemini(root.Get("contents"))
	default:
		latestUserText, trailingToolText = extractPostAuditOpenAIResponses(root.Get("input"))
		if latestUserText == "" && trailingToolText == "" {
			latestUserText, trailingToolText = extractPostAuditOpenAIChat(root.Get("messages"))
		}
		if latestUserText == "" && trailingToolText == "" {
			latestUserText = extractPostAuditGemini(root.Get("contents"))
		}
	}

	latestUserText = cleanPostAuditMultilineText(latestUserText)
	trailingToolText = cleanPostAuditMultilineText(trailingToolText)

	switch {
	case latestUserText != "" && trailingToolText != "":
		const userBudget = 2600
		const toolBudget = 1200
		return trimRunes(latestUserText, userBudget) + "\n\n[Tool Output]\n" + trimRunes(trailingToolText, toolBudget)
	case latestUserText != "":
		return trimRunes(latestUserText, domain.MaxFlaggedModerationExcerptRunes)
	case trailingToolText != "":
		return trimRunes("[Tool Output]\n"+trailingToolText, domain.MaxFlaggedModerationExcerptRunes)
	default:
		return ""
	}
}

// Keep lightweight spans into the request while walking back to the last
// user prompt. Only decode and normalize the trailing items that we need.
func postAuditItems(value gjson.Result) []string {
	var items []string
	value.ForEach(func(_, item gjson.Result) bool {
		items = append(items, item.Raw)
		return true
	})
	return items
}

func extractPostAuditAnthropicMessages(messages gjson.Result) (string, string) {
	if !messages.IsArray() {
		return "", ""
	}
	arr := postAuditItems(messages)
	var latestUser, trailingTool string
	for i := len(arr) - 1; i >= 0; i-- {
		msg := gjson.Parse(arr[i])
		role := strings.ToLower(strings.TrimSpace(msg.Get("role").String()))
		if role != "user" {
			continue
		}
		content := msg.Get("content")
		var userParts auditParts
		var rawUserParts auditParts
		var toolParts auditParts
		collectPostAuditAnthropicContent(content, &userParts, &rawUserParts, &toolParts, 0)

		if trailingTool == "" && latestUser == "" && toolParts.Len() > 0 {
			trailingTool = toolParts.String()
		}
		userText := cleanPostAuditMultilineText(userParts.String())
		if userText == "" && toolParts.Len() == 0 {
			userText = cleanPostAuditMultilineText(rawUserParts.String())
		}
		if userText != "" {
			latestUser = userText
			break
		}
	}
	return latestUser, trailingTool
}

// Bound intermediate joins too, including tool output with many text blocks.
type auditParts struct {
	strings.Builder
	remaining int
}

func (p *auditParts) add(s string) {
	if p.Len() == 0 {
		p.remaining = domain.MaxModerationInputRunes
	}
	if p.remaining <= 0 || s == "" {
		return
	}
	if p.Len() != 0 {
		_ = p.WriteByte('\n')
		p.remaining--
	}
	piece := trimRunes(s, p.remaining)
	_, _ = p.WriteString(piece)
	p.remaining -= utf8.RuneCountInString(piece)
}

func collectPostAuditAnthropicContent(value gjson.Result, userParts, rawUserParts, toolParts *auditParts, depth int) {
	if depth > 32 {
		return
	}
	switch {
	case !value.Exists():
		return
	case value.Type == gjson.String:
		raw := strings.TrimSpace(value.String())
		if raw == "" {
			return
		}
		rawUserParts.add(raw)
		if !isAnthropicSystemReminderText(raw) && !strings.Contains(raw, "<system-reminder>") {
			userParts.add(raw)
		}
	case value.IsArray():
		value.ForEach(func(_, item gjson.Result) bool {
			collectPostAuditAnthropicContent(item, userParts, rawUserParts, toolParts, depth+1)
			return true
		})
	case value.IsObject():
		typ := strings.ToLower(strings.TrimSpace(value.Get("type").String()))
		switch typ {
		case "tool_result":
			collectPostAuditFlexibleText(value.Get("content"), toolParts, false, 0)
		case "", "text", "input_text", "message":
			if value.Get("text").Exists() {
				raw := strings.TrimSpace(value.Get("text").String())
				if raw != "" {
					rawUserParts.add(raw)
					if !isAnthropicSystemReminderText(raw) && !strings.Contains(raw, "<system-reminder>") {
						userParts.add(raw)
					}
				}
			}
			if value.Get("content").Exists() {
				collectPostAuditAnthropicContent(value.Get("content"), userParts, rawUserParts, toolParts, depth+1)
			}
		}
	}
}

func extractPostAuditOpenAIChat(messages gjson.Result) (string, string) {
	if !messages.IsArray() {
		return "", ""
	}
	arr := postAuditItems(messages)
	var latestUser, trailingTool string
	for i := len(arr) - 1; i >= 0; i-- {
		msg := gjson.Parse(arr[i])
		role := strings.ToLower(strings.TrimSpace(msg.Get("role").String()))
		switch role {
		case "tool", "function":
			if trailingTool == "" && latestUser == "" {
				var toolParts auditParts
				collectPostAuditFlexibleText(msg.Get("content"), &toolParts, false, 0)
				trailingTool = cleanPostAuditMultilineText(toolParts.String())
			}
		case "user":
			var filteredParts, rawParts auditParts
			collectPostAuditFlexibleText(msg.Get("content"), &filteredParts, true, 0)
			userText := cleanPostAuditMultilineText(filteredParts.String())
			if userText == "" {
				collectPostAuditFlexibleText(msg.Get("content"), &rawParts, false, 0)
				userText = cleanPostAuditMultilineText(rawParts.String())
			}
			if userText != "" {
				latestUser = userText
				return latestUser, trailingTool
			}
		}
	}
	return latestUser, trailingTool
}

func extractPostAuditOpenAIResponses(input gjson.Result) (string, string) {
	switch {
	case !input.Exists():
		return "", ""
	case input.Type == gjson.String:
		return cleanPostAuditMultilineText(input.String()), ""
	case input.IsObject():
		return extractPostAuditSingleResponsesItem(input)
	case input.IsArray():
		arr := postAuditItems(input)
		var latestUser, trailingTool string
		for i := len(arr) - 1; i >= 0; i-- {
			userText, toolText := extractPostAuditSingleResponsesItem(gjson.Parse(arr[i]))
			if trailingTool == "" && latestUser == "" && toolText != "" {
				trailingTool = toolText
			}
			if userText != "" {
				latestUser = userText
				break
			}
		}
		return latestUser, trailingTool
	default:
		return "", ""
	}
}

func extractPostAuditSingleResponsesItem(item gjson.Result) (string, string) {
	if item.Type == gjson.String {
		return cleanPostAuditMultilineText(item.String()), ""
	}
	if !item.IsObject() {
		return "", ""
	}
	typ := strings.ToLower(strings.TrimSpace(item.Get("type").String()))
	role := strings.ToLower(strings.TrimSpace(item.Get("role").String()))

	switch typ {
	case "function_call_output", "custom_tool_call_output", "computer_call_output":
		var toolParts auditParts
		collectPostAuditFlexibleText(item.Get("output"), &toolParts, false, 0)
		return "", cleanPostAuditMultilineText(toolParts.String())
	case "function_call", "tool_call", "custom_tool_call", "computer_call", "reasoning", "output_text", "item_reference":
		return "", ""
	}
	if role == "tool" || role == "function" {
		var toolParts auditParts
		collectPostAuditFlexibleText(item.Get("content"), &toolParts, false, 0)
		if toolParts.Len() == 0 {
			collectPostAuditFlexibleText(item.Get("output"), &toolParts, false, 0)
		}
		return "", cleanPostAuditMultilineText(toolParts.String())
	}
	if role != "" && role != "user" {
		return "", ""
	}

	var filteredParts, rawParts auditParts
	collectPostAuditFlexibleText(item.Get("content"), &filteredParts, true, 0)
	if typ == "input_text" || item.Get("text").Exists() {
		collectPostAuditFlexibleText(item.Get("text"), &filteredParts, true, 0)
	}
	userText := cleanPostAuditMultilineText(filteredParts.String())
	if userText == "" {
		collectPostAuditFlexibleText(item.Get("content"), &rawParts, false, 0)
		if typ == "input_text" || item.Get("text").Exists() {
			collectPostAuditFlexibleText(item.Get("text"), &rawParts, false, 0)
		}
		userText = cleanPostAuditMultilineText(rawParts.String())
	}
	return userText, ""
}

func extractPostAuditGemini(contents gjson.Result) string {
	if !contents.IsArray() {
		return ""
	}
	arr := postAuditItems(contents)
	for i := len(arr) - 1; i >= 0; i-- {
		item := gjson.Parse(arr[i])
		role := strings.ToLower(strings.TrimSpace(item.Get("role").String()))
		if role != "" && role != "user" {
			continue
		}
		var parts auditParts
		if p := item.Get("parts"); p.IsArray() {
			p.ForEach(func(_, part gjson.Result) bool {
				if t := strings.TrimSpace(part.Get("text").String()); t != "" {
					parts.add(t)
				}
				return true
			})
		}
		if text := cleanPostAuditMultilineText(parts.String()); text != "" {
			return text
		}
	}
	return ""
}

func collectPostAuditFlexibleText(value gjson.Result, parts *auditParts, filterReminders bool, depth int) {
	if depth > 32 || (parts.Len() > 0 && parts.remaining <= 0) {
		return
	}
	switch {
	case !value.Exists():
		return
	case value.Type == gjson.String:
		raw := strings.TrimSpace(value.String())
		if raw == "" {
			return
		}
		if filterReminders && strings.Contains(raw, "<system-reminder>") {
			return
		}
		parts.add(raw)
	case value.IsArray():
		value.ForEach(func(_, item gjson.Result) bool {
			collectPostAuditFlexibleText(item, parts, filterReminders, depth+1)
			return true
		})
	case value.IsObject():
		typ := strings.ToLower(strings.TrimSpace(value.Get("type").String()))
		switch typ {
		case "image_url", "input_image", "image":
			return
		case "tool_result":
			collectPostAuditFlexibleText(value.Get("content"), parts, filterReminders, depth+1)
		default:
			if value.Get("text").Exists() {
				collectPostAuditFlexibleText(value.Get("text"), parts, filterReminders, depth+1)
			}
			if value.Get("content").Exists() {
				collectPostAuditFlexibleText(value.Get("content"), parts, filterReminders, depth+1)
			}
			if value.Get("output").Exists() {
				collectPostAuditFlexibleText(value.Get("output"), parts, filterReminders, depth+1)
			}
		}
	}
}

func cleanPostAuditMultilineText(text string) string {
	text = trimRunes(text, domain.MaxModerationInputRunes)
	if !strings.ContainsAny(text, "\r\n") {
		return strings.TrimSpace(text)
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	emptyRun := 0
	for _, line := range lines {
		trimmedRight := strings.TrimRight(line, " \t")
		if strings.TrimSpace(trimmedRight) == "" {
			emptyRun++
			if emptyRun <= 1 && len(out) > 0 {
				out = append(out, "")
			}
			continue
		}
		emptyRun = 0
		out = append(out, trimmedRight)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
