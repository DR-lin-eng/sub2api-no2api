//go:build benchmark

package service

import (
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

const (
	upstreamReferenceOpenAIWebSearchCallItemType      = "web_search_call"
	upstreamReferenceOpenAIAdditionalToolsItemType    = "additional_tools"
	upstreamReferenceOpenAICompactionTriggerItemType  = "compaction_trigger"
	upstreamReferenceOpenAIAdditionalToolsDefaultRole = "developer"
)

var upstreamReferenceOpenAIWebSearchHistoryTool = map[string]any{
	"type":                "web_search",
	"external_web_access": false,
}

func upstreamReferenceIsOpenAIWebSearchToolType(toolType string) bool {
	return strings.HasPrefix(strings.TrimSpace(toolType), "web_search")
}

func upstreamReferenceOpenAIToolsContainWebSearch(rawTools any) bool {
	tools, ok := rawTools.([]any)
	if !ok {
		return false
	}
	for _, rawTool := range tools {
		tool, ok := rawTool.(map[string]any)
		if ok && upstreamReferenceIsOpenAIWebSearchToolType(gatewayprotocol.FirstNonEmptyString(tool["type"])) {
			return true
		}
	}
	return false
}

// upstreamReferenceShouldPinOpenAIWebSearchHistoryToolChoice reports whether tool_choice may be
// forced to "none": only when the caller offered no tools, so the choice
// cannot meaningfully be anything else.
func upstreamReferenceShouldPinOpenAIWebSearchHistoryToolChoice(choice any) bool {
	switch typed := choice.(type) {
	case nil:
		return true
	case string:
		normalized := strings.ToLower(strings.TrimSpace(typed))
		return normalized == "" || normalized == "auto" || normalized == "none"
	default:
		return false
	}
}

// upstreamReferenceOpenAIAdditionalToolsInsertIndex keeps a trailing compaction trigger last,
// as required by the remote compaction v2 wire format.
func upstreamReferenceOpenAIAdditionalToolsInsertIndex(itemTypes []string) int {
	if n := len(itemTypes); n > 0 && itemTypes[n-1] == upstreamReferenceOpenAICompactionTriggerItemType {
		return n - 1
	}
	return len(itemTypes)
}

// upstreamReferenceEnsureOpenAIOAuthWebSearchToolForHistory is the map variant used by the
// Codex OAuth transform.
func upstreamReferenceEnsureOpenAIOAuthWebSearchToolForHistory(reqBody map[string]any, responsesLite bool) bool {
	if reqBody == nil {
		return false
	}
	input, ok := reqBody["input"].([]any)
	if !ok {
		return false
	}
	hasWebSearchCall := false
	callerDeclaredTools := false
	additionalToolsIndex := -1
	itemTypes := make([]string, len(input))
	for i, rawItem := range input {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		itemTypes[i] = strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(item["type"]))
		switch itemTypes[i] {
		case upstreamReferenceOpenAIWebSearchCallItemType:
			hasWebSearchCall = true
		case upstreamReferenceOpenAIAdditionalToolsItemType:
			if upstreamReferenceOpenAIToolsContainWebSearch(item["tools"]) {
				return false
			}
			if tools, _ := item["tools"].([]any); len(tools) > 0 {
				callerDeclaredTools = true
			}
			if additionalToolsIndex < 0 {
				additionalToolsIndex = i
			}
		}
	}
	if !hasWebSearchCall || upstreamReferenceOpenAIToolsContainWebSearch(reqBody["tools"]) {
		return false
	}
	tools, _ := reqBody["tools"].([]any)
	callerDeclaredTools = callerDeclaredTools || len(tools) > 0

	switch {
	case !responsesLite:
		reqBody["tools"] = append(tools, upstreamReferenceCloneOpenAIWebSearchHistoryTool())
	case additionalToolsIndex >= 0:
		// additionalToolsIndex is only recorded for map items.
		item, _ := input[additionalToolsIndex].(map[string]any)
		existing, _ := item["tools"].([]any)
		item["tools"] = append(existing, upstreamReferenceCloneOpenAIWebSearchHistoryTool())
	default:
		at := upstreamReferenceOpenAIAdditionalToolsInsertIndex(itemTypes)
		additional := map[string]any{
			"type":  upstreamReferenceOpenAIAdditionalToolsItemType,
			"role":  upstreamReferenceOpenAIAdditionalToolsDefaultRole,
			"tools": []any{upstreamReferenceCloneOpenAIWebSearchHistoryTool()},
		}
		next := make([]any, 0, len(input)+1)
		next = append(next, input[:at]...)
		next = append(next, additional)
		next = append(next, input[at:]...)
		reqBody["input"] = next
	}
	if !callerDeclaredTools {
		if choice, exists := reqBody["tool_choice"]; !exists || upstreamReferenceShouldPinOpenAIWebSearchHistoryToolChoice(choice) {
			reqBody["tool_choice"] = "none"
		}
	}
	return true
}

func upstreamReferenceCloneOpenAIWebSearchHistoryTool() map[string]any {
	tool := make(map[string]any, len(upstreamReferenceOpenAIWebSearchHistoryTool))
	for key, value := range upstreamReferenceOpenAIWebSearchHistoryTool {
		tool[key] = value
	}
	return tool
}
