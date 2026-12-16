package gateway

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/tidwall/gjson"
)

// Keep the original client request and the ordered output of successful
// parents separately from the pool's tool-only previous-response repair.
// A retry must not inherit account-specific metadata or a partial history.
// In passthrough the two relay directions run on separate goroutines.
type openAIWSToolHistory struct {
	mu                    sync.Mutex
	budget                openAIWSBridgeHistoryBudget
	input                 []json.RawMessage
	output                openAIWSToolCallReplayCollector
	parent, window, model string
	current               []byte
	toolTurn              bool
	invalid               bool
	closed                bool
}

func (h *openAIWSToolHistory) reset() {
	h.budget.reset()
	h.input, h.current = nil, nil
	h.parent, h.model, h.window = "", "", ""
	h.toolTurn, h.invalid = false, false
	h.output = openAIWSToolCallReplayCollector{}
}

func (h *openAIWSToolHistory) invalidate() {
	h.reset()
	h.invalid = true
}

func (h *openAIWSToolHistory) stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reset()
	h.closed = true
}

func (h *openAIWSToolHistory) begin(payload []byte, model string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	view := gatewayprotocol.RequestJSONReadOnlyString(payload)
	parent := strings.TrimSpace(gjson.Get(view, "previous_response_id").Str)
	window := openaiws.OpenAIWSPayloadCodexWindowID(payload)
	incremental := parent != ""
	if !incremental && bytes.Contains(payload, []byte("_output")) {
		coverage := gatewayprotocol.AnalyzeToolCallOutputContextCoverageBytes(payload)
		incremental = coverage.HasFunctionCallOutput && !coverage.ContextCoversAllCallIDs
	}
	if !incremental {
		h.reset()
	} else if h.invalid || h.parent == "" || (parent != "" && h.parent != parent) ||
		(window != "" && h.window != "" && h.window != window) {
		h.invalidate()
		return
	}
	if !h.budget.reserveInput(payload) {
		h.invalidate()
		return
	}
	// Copy only the input items, without decoding and copying the entire
	// input array first. Never retain the read-only string view.
	input := gjson.Get(view, "input")
	var items []json.RawMessage
	switch {
	case input.IsArray():
		input.ForEach(func(_, item gjson.Result) bool {
			items = append(items, json.RawMessage(item.Raw))
			return true
		})
	case input.IsObject():
		items = []json.RawMessage{json.RawMessage(input.Raw)}
	case input.Type == gjson.String:
		item, _ := json.Marshal(map[string]string{"role": "user", "type": "message", "content": input.Str})
		items = []json.RawMessage{item}
	default:
		h.invalidate()
		return
	}
	if incremental {
		items = openaiws.MergeOpenAIWSFailoverInput(h.input, items)
	}
	h.input = items
	h.parent = ""
	if window != "" {
		h.window = window
	}
	h.model = model
	h.output = openAIWSToolCallReplayCollector{budget: &h.budget, allOnly: true}
	h.toolTurn = openAIToolResultTurn(payload)
	h.current = nil
	if h.toolTurn {
		if !h.budget.reserve(int64(cap(payload))) {
			h.invalidate()
			return
		}
		h.current = payload
	}
}

func (h *openAIWSToolHistory) isToolTurn() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.toolTurn && !h.invalid && !h.closed
}

func (h *openAIWSToolHistory) observe(eventType string, message []byte) {
	switch eventType {
	case "response.output_item.done", "response.completed", "response.done", "response.failed", "response.incomplete", "response.cancelled", "response.canceled":
	default:
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.invalid || h.closed || h.parent != "" {
		return
	}
	h.output.AddEvent(eventType, message)
	if h.output.allTruncated {
		h.invalidate()
		return
	}
	if eventType == "response.output_item.done" {
		return
	}
	h.budget.release(int64(cap(h.current)))
	h.current = nil
	h.toolTurn = false
	h.parent = openAIWSCompletedParentID(eventType, gjson.Get(gatewayprotocol.RequestJSONReadOnlyString(message), "response"))
	if h.parent == "" {
		h.invalidate()
		return
	}
	h.input = append(h.input, h.output.allItems...)
	h.output = openAIWSToolCallReplayCollector{}
}

// Rebuild only on a rejected attempt. Tool calls belong to the parent,
// and every submitted result must refer to a concrete prior call.
func (h *openAIWSToolHistory) retryPayload() []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.invalid || !h.toolTurn || h.current == nil || h.parent != "" {
		return nil
	}
	payload, safe, err := openaiws.BuildOpenAIWSCurrentTurnRetryPayload(h.current, h.input, true, h.model)
	if err != nil || !safe || !openAICompleteToolResultRequest(payload) {
		return nil
	}
	return payload
}
