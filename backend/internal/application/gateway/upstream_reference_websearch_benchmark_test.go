//go:build benchmark

package gateway

import (
	"bytes"
	"fmt"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// upstreamReferenceEnsureOpenAIOAuthWebSearchToolForHistoryBody is the raw-body variant used by
// the passthrough and WebSocket paths; it avoids decoding the whole body.
func upstreamReferenceEnsureOpenAIOAuthWebSearchToolForHistoryBody(body []byte, responsesLite bool) ([]byte, bool, error) {
	if len(body) == 0 || !bytes.Contains(body, []byte(upstreamReferenceOpenAIWebSearchCallItemType)) {
		return body, false, nil
	}
	input := gjson.GetBytes(body, "input")
	if !input.IsArray() {
		return body, false, nil
	}
	items := input.Array()
	hasWebSearchCall := false
	callerDeclaredTools := false
	additionalToolsIndex := -1
	itemTypes := make([]string, len(items))
	for i, item := range items {
		itemTypes[i] = strings.TrimSpace(item.Get("type").String())
		switch itemTypes[i] {
		case upstreamReferenceOpenAIWebSearchCallItemType:
			hasWebSearchCall = true
		case upstreamReferenceOpenAIAdditionalToolsItemType:
			itemTools := item.Get("tools")
			if upstreamReferenceGjsonToolsContainWebSearch(itemTools) {
				return body, false, nil
			}
			if itemTools.IsArray() && len(itemTools.Array()) > 0 {
				callerDeclaredTools = true
			}
			if additionalToolsIndex < 0 {
				additionalToolsIndex = i
			}
		}
	}
	if !hasWebSearchCall {
		return body, false, nil
	}
	tools := gjson.GetBytes(body, "tools")
	if upstreamReferenceGjsonToolsContainWebSearch(tools) {
		return body, false, nil
	}
	topLevelTools := tools.IsArray() && len(tools.Array()) > 0
	callerDeclaredTools = callerDeclaredTools || topLevelTools

	var (
		next []byte
		err  error
	)
	switch {
	case !responsesLite && topLevelTools:
		next, err = sjson.SetBytes(body, "tools.-1", upstreamReferenceCloneOpenAIWebSearchHistoryTool())
	case !responsesLite:
		next, err = sjson.SetBytes(body, "tools", []any{upstreamReferenceCloneOpenAIWebSearchHistoryTool()})
	case additionalToolsIndex >= 0 && items[additionalToolsIndex].Get("tools").IsArray():
		next, err = sjson.SetBytes(body, fmt.Sprintf("input.%d.tools.-1", additionalToolsIndex), upstreamReferenceCloneOpenAIWebSearchHistoryTool())
	case additionalToolsIndex >= 0:
		next, err = sjson.SetBytes(body, fmt.Sprintf("input.%d.tools", additionalToolsIndex), []any{upstreamReferenceCloneOpenAIWebSearchHistoryTool()})
	default:
		next, err = upstreamReferenceInsertOpenAIAdditionalToolsItemRaw(body, items, upstreamReferenceOpenAIAdditionalToolsInsertIndex(itemTypes))
	}
	if err != nil {
		return body, false, fmt.Errorf("declare web_search tool for web_search_call history: %w", err)
	}
	if !callerDeclaredTools {
		choice := gjson.GetBytes(next, "tool_choice")
		if !choice.Exists() || choice.Type == gjson.Null || (choice.Type == gjson.String && upstreamReferenceShouldPinOpenAIWebSearchHistoryToolChoice(choice.String())) {
			next, err = sjson.SetBytes(next, "tool_choice", "none")
			if err != nil {
				return body, false, fmt.Errorf("pin tool_choice for web_search_call history: %w", err)
			}
		}
	}
	return next, true, nil
}

func upstreamReferenceInsertOpenAIAdditionalToolsItemRaw(body []byte, items []gjson.Result, at int) ([]byte, error) {
	additional, err := gatewayprotocol.MarshalOpenAIUpstreamJSON(map[string]any{
		"type":  upstreamReferenceOpenAIAdditionalToolsItemType,
		"role":  upstreamReferenceOpenAIAdditionalToolsDefaultRole,
		"tools": []any{upstreamReferenceCloneOpenAIWebSearchHistoryTool()},
	})
	if err != nil {
		return nil, err
	}
	rawItems := make([][]byte, 0, len(items)+1)
	for i, item := range items {
		if i == at {
			rawItems = append(rawItems, additional)
		}
		rawItems = append(rawItems, []byte(item.Raw))
	}
	if at >= len(items) {
		rawItems = append(rawItems, additional)
	}
	raw := append([]byte{'['}, bytes.Join(rawItems, []byte{','})...)
	raw = append(raw, ']')
	return sjson.SetRawBytes(body, "input", raw)
}

func upstreamReferenceGjsonToolsContainWebSearch(tools gjson.Result) bool {
	if !tools.IsArray() {
		return false
	}
	for _, tool := range tools.Array() {
		if upstreamReferenceIsOpenAIWebSearchToolType(tool.Get("type").String()) {
			return true
		}
	}
	return false
}

const (
	upstreamReferenceOpenAIWebSearchCallItemType      = "web_search_call"
	upstreamReferenceOpenAIAdditionalToolsItemType    = "additional_tools"
	upstreamReferenceOpenAICompactionTriggerItemType  = "compaction_trigger"
	upstreamReferenceOpenAIAdditionalToolsDefaultRole = "developer"
)

func upstreamReferenceCloneOpenAIWebSearchHistoryTool() map[string]any {
	tool := make(map[string]any, len(upstreamReferenceOpenAIWebSearchHistoryTool))
	for key, value := range upstreamReferenceOpenAIWebSearchHistoryTool {
		tool[key] = value
	}
	return tool
}

var upstreamReferenceOpenAIWebSearchHistoryTool = map[string]any{
	"type":                "web_search",
	"external_web_access": false,
}

func upstreamReferenceIsOpenAIWebSearchToolType(toolType string) bool {
	return strings.HasPrefix(strings.TrimSpace(toolType), "web_search")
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
