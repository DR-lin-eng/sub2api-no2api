package gateway

import (
	"bytes"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/tidwall/gjson"
)

// CleanVideoReplayInput keeps video results for the bridge. An unrelated tool
// output cannot use a video call as its parent, even when the IDs coincide.
// Only inspect mixed histories, after any stateless bridge replay has joined
// the preceding turn. Stateful continuations can still resolve remote calls.
func CleanVideoReplayInput(body []byte) []byte {
	if !bytes.Contains(body, []byte("video_")) && !bytes.Contains(body, []byte(`\u00`)) {
		return body
	}
	if !bytes.Contains(body, []byte("function_call_output")) && !bytes.Contains(body, []byte("tool_call_output")) &&
		!bytes.Contains(body, []byte("tool_search_output")) && !bytes.Contains(body, []byte(`\u00`)) {
		return body
	}
	root := jsonview.ParseRaw(body)
	input := root.Get("input")
	if !input.IsArray() || strings.TrimSpace(root.Get("previous_response_id").Str) != "" {
		return body
	}
	var video, otherOutput bool
	parents := make(map[string]struct{})
	input.ForEach(func(_, item gjson.Result) bool {
		kind := item.Get("type").Str
		switch {
		case openaivideo.IsCallItem(kind):
			video = true
		case gatewayprotocol.IsCodexToolCallOutputItemType(kind):
			otherOutput = true
		case kind == "item_reference" || gatewayprotocol.IsCodexToolCallContextItemType(kind):
			id := strings.TrimSpace(item.Get("call_id").Str)
			if kind == "item_reference" || id == "" {
				id = strings.TrimSpace(item.Get("id").Str)
			}
			if id != "" {
				parents[id] = struct{}{}
			}
		}
		return true
	})
	if !video || !otherOutput {
		return body
	}
	items := make([]string, 0, 8)
	changed := false
	input.ForEach(func(_, item gjson.Result) bool {
		kind := item.Get("type").Str
		if !openaivideo.IsCallItem(kind) && gatewayprotocol.IsCodexToolCallOutputItemType(kind) {
			id := strings.TrimSpace(item.Get("call_id").Str)
			if _, ok := parents[id]; !ok && !gatewayprotocol.IsStandaloneNamedFunctionCallOutput(kind, id, item.Get("name").Str) {
				changed = true
				return true
			}
		}
		items = append(items, item.Raw)
		return true
	})
	if changed {
		return replaceOpenAIRawInput(body, input, items)
	}
	return body
}
