package apicompat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/tidwall/gjson"
)

var codexSelectedPageName = regexp.MustCompile(`^codex_apps_selected_page_part_([1-9][0-9]*)_of_([1-9][0-9]*)$`)
var codexContextTagName = regexp.MustCompile(`^[A-Za-z0-9_]{1,128}$`)

// Desktop injects page snapshots as standalone outputs, without a model tool call.
// Keep them as untrusted user text, including on history replay and mixed bootstrap turns.
func NormalizeCodexPageContext(body []byte) ([]byte, bool) {
	if !mayContainStandaloneCodexContext(body) || !hasUniqueJSONMembers(body) {
		return body, false
	}
	var request map[string]json.RawMessage
	if jsonx.Unmarshal(body, &request) != nil {
		return body, false
	}
	var input []json.RawMessage
	if jsonx.Unmarshal(request["input"], &input) != nil {
		return body, false
	}
	changed := false
	for i, raw := range input {
		var item map[string]json.RawMessage
		if jsonx.Unmarshal(raw, &item) != nil {
			continue
		}
		readString := func(key string) string {
			var value string
			_ = jsonx.Unmarshal(item[key], &value)
			return value
		}
		if readString("type") != "function_call_output" || readString("namespace") != "agent" {
			continue
		}
		if callID, exists := item["call_id"]; exists {
			var value string
			if bytes.Equal(bytes.TrimSpace(callID), []byte("null")) || jsonx.Unmarshal(callID, &value) != nil || strings.TrimSpace(value) != "" {
				continue
			}
		}
		name := readString("name")
		var output *string
		if jsonx.Unmarshal(item["output"], &output) != nil || output == nil {
			continue
		}
		text, ok := codexUntrustedContextText(name, *output)
		if !ok {
			continue
		}
		message := map[string]any{
			"type": "message",
			"role": "user",
			"content": []map[string]string{{
				"type": "input_text",
				"text": text,
			}},
		}
		encoded, err := jsonx.Marshal(message)
		if err != nil {
			return body, false
		}
		input[i] = encoded
		changed = true
	}
	if !changed {
		return body, false
	}
	encodedInput, err := jsonx.Marshal(input)
	if err != nil {
		return body, false
	}
	request["input"] = encodedInput
	encoded, err := jsonx.Marshal(request)
	if err != nil {
		return body, false
	}
	return encoded, true
}

func validCodexPageContext(name, output string) bool {
	if name == "codex_apps_open_page" {
		return validCodexPageSnapshot(output)
	}
	parts := codexSelectedPageName.FindStringSubmatch(name)
	if len(parts) != 3 {
		return false
	}
	part, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	total, err := strconv.Atoi(parts[2])
	if err != nil || part > total {
		return false
	}
	header, snapshot, ok := strings.Cut(output, "\n")
	if !ok || strings.TrimSuffix(header, "\r") != fmt.Sprintf("Companion Page snapshot part %d of %d:", part, total) || strings.TrimSpace(snapshot) == "" {
		return false
	}
	// A multi-part snapshot may split inside a JSON string; preserve each chunk verbatim.
	return total > 1 || validCodexPageSnapshot(snapshot)
}

func validCodexPageSnapshot(text string) bool {
	if !hasUniqueJSONMembers([]byte(text)) {
		return false
	}
	var snapshot map[string]json.RawMessage
	if jsonx.Unmarshal([]byte(text), &snapshot) != nil {
		return false
	}
	id, exists := snapshot["page_id"]
	if !exists {
		return false
	}
	if bytes.Equal(bytes.TrimSpace(id), []byte("null")) {
		return true
	}
	var value string
	return jsonx.Unmarshal(id, &value) == nil && strings.TrimSpace(value) != ""
}

func mayContainStandaloneCodexContext(body []byte) bool {
	if (!bytes.Contains(body, []byte(`"function_call_output"`)) || !bytes.Contains(body, []byte(`"agent"`))) && !bytes.Contains(body, []byte(`\u`)) {
		return false
	}
	input := gjson.GetBytes(body, "input")
	if !input.IsArray() {
		return false
	}
	found := false
	input.ForEach(func(_, item gjson.Result) bool {
		if item.IsObject() && item.Get("type").Str == "function_call_output" && item.Get("namespace").Str == "agent" {
			id := item.Get("call_id")
			found = !id.Exists() || (id.Type == gjson.String && strings.TrimSpace(id.Str) == "")
		}
		return !found
	})
	return found
}

func codexUntrustedContextText(name, output string) (string, bool) {
	switch name {
	case "browser_info", "browser_tabs", "goal_objective", "untrusted_context", "ide_context", "terminal_info":
		if strings.TrimSpace(output) == "" {
			return "", false
		}
	case "untrusted_content":
		// Codex's fallback for an unnamed context source can carry any text, including an empty value.
	case "proposed_plan":
		// Codex splits an approved plan by byte length, so a chunk can be all whitespace.
		if output == "" {
			return "", false
		}
	default:
		if name == "codex_apps_open_page" || strings.HasPrefix(name, "codex_apps_selected_page_part_") {
			if !validCodexPageContext(name, output) {
				return "", false
			}
			output = "\n" + output + "\n"
		} else if !codexContextTagName.MatchString(name) {
			name = "agent_context"
		}
	}
	return "<external_" + name + ">" + output + "</external_" + name + ">", true
}
