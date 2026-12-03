package apicompat

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

const (
	CodexBootstrapDelegation = "delegation"
	CodexBootstrapAutomation = "automation"
)

// NormalizeCodexCallOutputBootstrap converts Codex Desktop's synthetic,
// call-less bootstrap output into ordinary user input. Normal tool outputs are
// left untouched so their call_id pairing remains mandatory.
func NormalizeCodexCallOutputBootstrap(body []byte) ([]byte, string, bool) {
	if !bytes.Contains(body, []byte(`"function_call_output"`)) {
		return body, "", false
	}
	if normalized, changed := NormalizeCodexPageContext(body); changed {
		body = normalized
		if next, kind, mixed := NormalizeCodexCallOutputBootstrap(body); mixed {
			return next, kind, true
		}
		return body, "page_context", true
	}
	if !bytes.Contains(body, []byte(`"create_thread"`)) &&
		!bytes.Contains(body, []byte(`"send_message_to_thread"`)) &&
		!bytes.Contains(body, []byte(`"automation_update"`)) {
		return body, "", false
	}
	if !hasUniqueJSONMembers(body) {
		return body, "", false
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var request map[string]any
	if err := decoder.Decode(&request); err != nil {
		return body, "", false
	}
	input, ok := request["input"].([]any)
	if !ok {
		return body, "", false
	}

	bootstrapKind := ""
	for _, raw := range input {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if kind := codexCallOutputBootstrapKind(item); kind != "" && bootstrapKind == "" {
			bootstrapKind = kind
		}
	}
	if bootstrapKind == "" {
		return body, "", false
	}
	if previousResponseID, exists := request["previous_response_id"]; exists {
		if _, ok := previousResponseID.(string); !ok {
			return body, "", false
		}
	}

	// Delegation wakes an existing task and automation heartbeats can be
	// appended to a long-running conversation, so both may coexist with
	// unambiguous history. Missing identifiers always leave the synthetic output
	// ambiguous, so retain ordinary validation in that case.
	for _, raw := range input {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if codexCallOutputBootstrapKind(item) != "" {
			if !hasMissingOrBlankCallID(item) {
				return body, "", false
			}
			continue
		}
		if isCodexCoexistingStandaloneOutput(item) {
			continue
		}
		typ := codexBootstrapStringField(item, "type")
		if typ == "item_reference" {
			if strings.TrimSpace(codexBootstrapStringField(item, "id")) != "" {
				continue
			}
			return body, "", false
		}
		if isResponsesServerSideCallType(typ) {
			continue
		}
		if typ == "tool_search_call" {
			if strings.TrimSpace(codexBootstrapStringField(item, "call_id")) != "" || strings.TrimSpace(codexBootstrapStringField(item, "id")) != "" {
				continue
			}
			return body, "", false
		}
		if strings.HasSuffix(typ, "_call") || isResponsesCallOutputType(typ) {
			if strings.TrimSpace(codexBootstrapStringField(item, "call_id")) != "" {
				continue
			}
			return body, "", false
		}
	}

	changed := false
	for i, raw := range input {
		item, ok := raw.(map[string]any)
		if !ok || codexCallOutputBootstrapKind(item) == "" {
			continue
		}
		output, ok := item["output"].(string)
		if !ok {
			return body, "", false
		}
		input[i] = map[string]any{
			"type": "message",
			"role": "user",
			"content": []any{map[string]any{
				"type": "input_text",
				"text": output,
			}},
		}
		changed = true
	}
	if !changed {
		return body, "", false
	}
	normalized, err := jsonx.Marshal(request)
	if err != nil {
		return body, "", false
	}
	return normalized, bootstrapKind, true
}

func codexCallOutputBootstrapKind(item map[string]any) string {
	if codexBootstrapStringField(item, "type") != "function_call_output" {
		return ""
	}
	output, ok := item["output"].(string)
	if !ok {
		return ""
	}
	namespace := codexBootstrapStringField(item, "namespace")
	name := codexBootstrapStringField(item, "name")
	if (namespace == "codex_app" || namespace == "codex_tui") &&
		(name == "create_thread" || name == "send_message_to_thread") &&
		validCodexDelegationEnvelope(output) {
		return CodexBootstrapDelegation
	}
	if namespace == "codex_app" && name == "automation_update" && (validCodexAutomationBootstrap(output) || validCodexAutomationHeartbeat(output)) {
		return CodexBootstrapAutomation
	}
	return ""
}

// isResponsesServerSideCallType identifies hosted Responses *_call history
// items. They are not paired with client outputs and may carry no call_id.
func isResponsesServerSideCallType(typ string) bool {
	switch typ {
	case "web_search_call", "x_search_call", "file_search_call", "code_interpreter_call", "image_generation_call", "mcp_call":
		return true
	default:
		return false
	}
}

func hasMissingOrBlankCallID(item map[string]any) bool {
	callIDValue, exists := item["call_id"]
	if !exists {
		return true
	}
	callID, isString := callIDValue.(string)
	return isString && strings.TrimSpace(callID) == ""
}

// isCodexCoexistingStandaloneOutput allows Codex ExternalMessage environment
// context (namespace "agent", e.g. browser_tabs) next to a bootstrap trigger.
// Malformed codex_app/codex_tui outputs are still rejected.
func isCodexCoexistingStandaloneOutput(item map[string]any) bool {
	if !hasMissingOrBlankCallID(item) ||
		codexBootstrapStringField(item, "type") != "function_call_output" ||
		codexBootstrapStringField(item, "namespace") != "agent" ||
		strings.TrimSpace(codexBootstrapStringField(item, "name")) == "" {
		return false
	}
	_, ok := item["output"].(string)
	return ok
}

func codexBootstrapStringField(item map[string]any, key string) string {
	value, _ := item[key].(string)
	return value
}

func isResponsesCallOutputType(typ string) bool {
	return strings.HasSuffix(typ, "_call_output") || typ == "tool_search_output"
}

func validCodexDelegationEnvelope(value string) bool {
	decoder := xml.NewDecoder(strings.NewReader(value))
	var rootSeen, sourceSeen, inputSeen bool
	var childName string
	var childText bytes.Buffer
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return rootSeen && depth == 0 && sourceSeen && inputSeen
		}
		if err != nil {
			return false
		}
		switch current := token.(type) {
		case xml.StartElement:
			depth++
			if current.Name.Space != "" || len(current.Attr) != 0 ||
				(depth == 1 && current.Name.Local != "codex_delegation") || depth > 2 {
				return false
			}
			if depth == 1 {
				if rootSeen {
					return false
				}
				rootSeen = true
				continue
			}
			if current.Name.Local != "source_thread_id" && current.Name.Local != "input" {
				return false
			}
			childName = current.Name.Local
			childText.Reset()
		case xml.EndElement:
			if current.Name.Space != "" {
				return false
			}
			if depth == 2 {
				if current.Name.Local != childName || strings.TrimSpace(childText.String()) == "" {
					return false
				}
				if childName == "source_thread_id" {
					if sourceSeen {
						return false
					}
					sourceSeen = true
				} else {
					if inputSeen {
						return false
					}
					inputSeen = true
				}
				childName = ""
			}
			depth--
			if depth < 0 {
				return false
			}
		case xml.CharData:
			if depth == 2 {
				_, _ = childText.Write(current)
			} else if len(bytes.TrimSpace(current)) != 0 {
				return false
			}
		case xml.Comment, xml.ProcInst, xml.Directive:
			return false
		}
	}
}

func validCodexAutomationBootstrap(value string) bool {
	normalized := strings.ReplaceAll(value, "\r\n", "\n")
	if strings.ContainsRune(normalized, '\r') {
		return false
	}
	lines := strings.Split(normalized, "\n")
	if len(lines) < 6 {
		return false
	}
	if _, ok := codexAutomationHeaderValue(lines[0], "Automation: "); !ok {
		return false
	}
	automationID, ok := codexAutomationHeaderValue(lines[1], "Automation ID: ")
	if !ok || !validCodexAutomationID(automationID) {
		return false
	}
	if lines[2] != "Automation memory: $CODEX_HOME/automations/"+automationID+"/memory.md" {
		return false
	}
	lastRun, ok := codexAutomationHeaderValue(lines[3], "Last run: ")
	if !ok || !validCodexAutomationLastRun(lastRun) || lines[4] != "" {
		return false
	}
	return strings.TrimSpace(strings.Join(lines[5:], "\n")) != ""
}

func codexAutomationHeaderValue(line, prefix string) (string, bool) {
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	value := strings.TrimPrefix(line, prefix)
	return value, value != "" && strings.TrimSpace(value) == value
}

func validCodexAutomationID(value string) bool {
	if len(value) == 0 || len(value) > 128 || value == "." || value == ".." {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' {
			continue
		}
		return false
	}
	return true
}

func validCodexAutomationLastRun(value string) bool {
	if value == "never" {
		return true
	}
	separator := strings.LastIndex(value, " (")
	if separator <= 0 || !strings.HasSuffix(value, ")") {
		return false
	}
	runAt, err := time.Parse(time.RFC3339Nano, value[:separator])
	if err != nil {
		return false
	}
	epochMillis, err := strconv.ParseInt(value[separator+2:len(value)-1], 10, 64)
	return err == nil && runAt.UnixMilli() == epochMillis
}

func hasUniqueJSONMembers(body []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(body))
	if !consumeUniqueJSONValue(decoder) {
		return false
	}
	_, err := decoder.Token()
	return err == io.EOF
}

func consumeUniqueJSONValue(decoder *json.Decoder) bool {
	token, err := decoder.Token()
	if err != nil {
		return false
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return true
	}

	switch delim {
	case '{':
		members := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return false
			}
			key, ok := keyToken.(string)
			if !ok {
				return false
			}
			if _, duplicate := members[key]; duplicate {
				return false
			}
			members[key] = struct{}{}
			if !consumeUniqueJSONValue(decoder) {
				return false
			}
		}
		end, err := decoder.Token()
		return err == nil && end == json.Delim('}')
	case '[':
		for decoder.More() {
			if !consumeUniqueJSONValue(decoder) {
				return false
			}
		}
		end, err := decoder.Token()
		return err == nil && end == json.Delim(']')
	default:
		return false
	}
}

// validCodexAutomationHeartbeat 校验 Codex Desktop 生成的 <heartbeat> 触发信封。
// Codex Desktop 通过字符串拼接写入 <instructions> 正文，不会对用户 prompt 中的
// `&`、`<OrderNo>` 等字符做 XML 转义，因此外层标签仍按精确字面量严格校验，
// 而 <instructions>...</instructions> 内部作为原始文本提取。
func validCodexAutomationHeartbeat(value string) bool {
	rest := strings.TrimSpace(value)
	if !strings.HasPrefix(rest, "<heartbeat>") || !strings.HasSuffix(rest, "</heartbeat>") {
		return false
	}
	inner := rest[len("<heartbeat>") : len(rest)-len("</heartbeat>")]

	fields := make(map[string]string, 3)
	for {
		inner = strings.TrimSpace(inner)
		if inner == "" {
			break
		}
		var tagName, closeTag string
		switch {
		case strings.HasPrefix(inner, "<automation_id>"):
			tagName, closeTag = "automation_id", "</automation_id>"
		case strings.HasPrefix(inner, "<current_time_iso>"):
			tagName, closeTag = "current_time_iso", "</current_time_iso>"
		case strings.HasPrefix(inner, "<instructions>"):
			tagName, closeTag = "instructions", "</instructions>"
		default:
			return false
		}
		if _, duplicate := fields[tagName]; duplicate {
			return false
		}
		inner = inner[len("<")+len(tagName)+len(">"):]
		var end int
		if tagName == "instructions" {
			end = findHeartbeatInstructionsEnd(inner, fields)
		} else {
			end = strings.Index(inner, closeTag)
		}
		if end < 0 {
			return false
		}
		fields[tagName] = inner[:end]
		inner = inner[end+len(closeTag):]
	}

	id, hasID := fields["automation_id"]
	if !hasID || strings.TrimSpace(id) != id || !validCodexAutomationID(id) {
		return false
	}
	timestamp, hasTime := fields["current_time_iso"]
	instructions, hasInstructions := fields["instructions"]
	if hasTime != hasInstructions {
		return false
	}
	if hasTime {
		if strings.TrimSpace(timestamp) != timestamp {
			return false
		}
		if _, err := time.Parse(time.RFC3339Nano, timestamp); err != nil {
			return false
		}
		if strings.TrimSpace(instructions) == "" || strings.Contains(instructions, "</heartbeat>") {
			return false
		}
	}
	return true
}

// findHeartbeatInstructionsEnd 寻找与当前 <instructions> 配对的结束标签偏移。
// 允许正文内包含字面量 `</instructions>`，仅当其后（跳过空白）紧跟信封结尾或尚未出现的
// 合法兄弟标签（`<automation_id>` / `<current_time_iso>`）时才视为结束边界；
// 若其后紧跟重复标签，直接返回 -1 拒绝。
func findHeartbeatInstructionsEnd(inner string, fields map[string]string) int {
	const closeTag = "</instructions>"
	offset := 0
	for {
		rel := strings.Index(inner[offset:], closeTag)
		if rel < 0 {
			return -1
		}
		end := offset + rel
		after := strings.TrimSpace(inner[end+len(closeTag):])
		if after == "" {
			return end
		}
		if strings.HasPrefix(after, "<instructions>") {
			return -1
		}
		if strings.HasPrefix(after, "<automation_id>") {
			if _, seen := fields["automation_id"]; !seen {
				return end
			}
			return -1
		}
		if strings.HasPrefix(after, "<current_time_iso>") {
			if _, seen := fields["current_time_iso"]; !seen {
				return end
			}
			return -1
		}
		offset = end + len(closeTag)
	}
}
