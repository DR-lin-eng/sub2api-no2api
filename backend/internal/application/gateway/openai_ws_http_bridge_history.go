package gateway

import (
	"encoding/json"
	"errors"
	"slices"
	"sync/atomic"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	coderws "github.com/coder/websocket"
	"github.com/tidwall/gjson"
)

const (
	openAIWSBridgeHistoryLimit        = 64 << 20
	openAIWSBridgeProcessHistoryLimit = 512 << 20
	// Covers both sequences' slice entries and the collector's dedup state.
	openAIWSBridgeHistoryItemOverhead = 128
)

var openAIWSBridgeProcessHistoryBytes atomic.Int64

// Reservations belong to one connection. The bridge serializes callbacks
// and the duplex relay holds its history lock. Both use the same process cap.
type openAIWSBridgeHistoryBudget struct {
	bytes int64
}

func (b *openAIWSBridgeHistoryBudget) reserve(size int64) bool {
	if size > openAIWSBridgeHistoryLimit-b.bytes {
		return false
	}
	for {
		current := openAIWSBridgeProcessHistoryBytes.Load()
		if size > openAIWSBridgeProcessHistoryLimit-current {
			return false
		}
		if openAIWSBridgeProcessHistoryBytes.CompareAndSwap(current, current+size) {
			b.bytes += size
			return true
		}
	}
}

func (b *openAIWSBridgeHistoryBudget) reset() {
	b.release(b.bytes)
}

func (b *openAIWSBridgeHistoryBudget) release(size int64) {
	if size != 0 {
		openAIWSBridgeProcessHistoryBytes.Add(-size)
		b.bytes -= size
	}
}

func (b *openAIWSBridgeHistoryBudget) reserveInput(payload []byte) bool {
	input := gjson.Get(gatewayprotocol.RequestJSONReadOnlyString(payload), "input")
	if !input.Exists() {
		return true
	}
	size := int64(len(input.Raw))
	if size > openAIWSBridgeHistoryLimit-b.bytes {
		return false
	}
	if input.IsArray() {
		input.ForEach(func(_, _ gjson.Result) bool {
			size += openAIWSBridgeHistoryItemOverhead
			return size <= openAIWSBridgeHistoryLimit-b.bytes
		})
	} else {
		if input.Type == gjson.String {
			// Encoding a decoded string may expand HTML characters to escapes.
			size *= 6
		}
		size += openAIWSBridgeHistoryItemOverhead
	}
	return b.reserve(size)
}

func openAIWSBridgeHistoryCloseError() error {
	return openaiws.NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater,
		"bridge replay history unavailable; reconnect and send full input",
		errors.New("openai websocket HTTP bridge replay history exceeded"))
}

// Consume the command only after a successful turn. Both replay windows use
// the final sealed summary and all following configuration updates.
func (b *openAIWSBridgeHistoryBudget) compact(input, alternate, output []json.RawMessage) ([]json.RawMessage, []json.RawMessage, bool) {
	trigger := func(items []json.RawMessage) bool {
		return len(items) > 0 && gjson.Get(gatewayprotocol.RequestJSONReadOnlyString(items[len(items)-1]), "type").Str == "compaction_trigger"
	}
	if !trigger(input) {
		return input, alternate, false
	}
	for i := len(output) - 1; i >= 0; i-- {
		item := gjson.Parse(gatewayprotocol.RequestJSONReadOnlyString(output[i]))
		if gatewayprotocol.IsOpenAICompactionType(item.Get("type").Str) && item.Get("encrypted_content").Str != "" {
			window := slices.Clone(output[i:])
			var retained int64
			for _, raw := range window {
				retained += int64(len(raw) + openAIWSBridgeHistoryItemOverhead)
			}
			if retained < b.bytes {
				b.release(b.bytes - retained)
			}
			return window, slices.Clone(window), true
		}
	}
	if trigger(alternate) {
		alternate = alternate[: len(alternate)-1 : len(alternate)-1]
	}
	return input[: len(input)-1 : len(input)-1], alternate, false
}
