package gateway

import (
	"bytes"
	"sort"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	openAIEmptyMessageBufferBytes  = 64 * 1024
	openAIEmptyMessageBufferEvents = 256
	openAIEmptyMessageTrackedItems = 1024
)

// This projection only changes client delivery. Usage, account policy and
// continuation collectors continue to observe the original upstream events.
type openAIResponsesMessageProjection struct {
	pending          []openAIResponsesDeliveryEvent
	bytes            int
	candidate        *openAIEmptyMessageCandidate
	dropped          map[string]bool
	kept             map[string]bool
	keptIndices      map[int]bool
	indices          []int
	removedSequences []int
	emittedIndex     int
	hasEmitted       bool
	disabled         bool
	finished         bool
}

type openAIResponsesDeliveryEvent struct {
	data []byte
	wire []byte // Original SSE frame, or nil for a WebSocket message.
}

type openAIEmptyMessageCandidate struct {
	id    string
	index int
}

func openAIMessageKey(id string, index int) string {
	if id != "" {
		return "id:" + id
	}
	return "#" + strconv.Itoa(index)
}

func openAIEmptyOutputText(part gjson.Result, completed bool) bool {
	if !part.IsObject() || part.Get("type").Str != "output_text" {
		return false
	}
	text := part.Get("text")
	if completed && text.Type != gjson.String {
		return false
	}
	if text.Exists() && (text.Type != gjson.String || strings.TrimSpace(text.Str) != "") {
		return false
	}
	valid := true
	seen := uint8(0)
	part.ForEach(func(k, v gjson.Result) bool {
		var bit uint8
		switch k.Str {
		case "type":
			bit = 1
		case "text":
			bit = 2
		case "annotations":
			bit = 4
			valid = v.Type == gjson.Null || (v.IsArray() && len(v.Array()) == 0)
		case "logprobs":
			bit = 8
			valid = !v.Exists() || v.Type == gjson.Null || (v.IsArray() && len(v.Array()) == 0)
		default:
			valid = false
		}
		valid = valid && seen&bit == 0
		seen |= bit
		return valid
	})
	return valid && seen&1 != 0
}

// Empty content is a candidate at added time. At completion an actual text
// part is required, so structural empty messages retain their old behavior.
func openAIWhitespaceAssistantMessage(item gjson.Result, completed bool) bool {
	if !item.IsObject() || item.Get("type").Str != "message" || item.Get("role").Str != "assistant" {
		return false
	}
	valid := true
	seen := uint8(0)
	item.ForEach(func(k, v gjson.Result) bool {
		var bit uint8
		switch k.Str {
		case "type":
			bit = 1
		case "id":
			bit = 2
			valid = v.Type == gjson.String
		case "role":
			bit = 4
		case "status":
			bit = 8
			valid = v.Type == gjson.String && (v.Str == "in_progress" || v.Str == "completed")
		case "phase":
			bit = 16
			valid = v.Type == gjson.String && (v.Str == "commentary" || v.Str == "final_answer")
		case "content":
			bit = 32
			if !v.IsArray() {
				valid = false
				break
			}
			parts := v.Array()
			if completed && len(parts) == 0 {
				valid = false
				break
			}
			for _, part := range parts {
				if !openAIEmptyOutputText(part, completed) {
					valid = false
					break
				}
			}
		default:
			valid = false
		}
		valid = valid && seen&bit == 0
		seen |= bit
		return valid
	})
	if completed && !item.Get("content").IsArray() {
		return false
	}
	if completed {
		status := item.Get("status")
		if status.Exists() && status.Str != "completed" {
			return false
		}
	}
	return valid && seen&1 != 0 && seen&4 != 0 && (!completed || seen&32 != 0)
}

func openAIMessageEventIndex(data []byte) (int, bool) {
	v := gjson.GetBytes(data, "output_index")
	if v.Type != gjson.Number || v.Num < 0 || v.Num > float64(int(^uint(0)>>1)) {
		return 0, false
	}
	i := int(v.Num)
	return i, float64(i) == v.Num
}

func (p *openAIResponsesMessageProjection) trackedKey(data []byte) (string, int, bool) {
	i, ok := openAIMessageEventIndex(data)
	if !ok {
		return "", 0, false
	}
	id := gjson.GetBytes(data, "item.id").Str
	if id == "" {
		id = gjson.GetBytes(data, "item_id").Str
	}
	return openAIMessageKey(id, i), i, true
}

func (p *openAIResponsesMessageProjection) keep(key string, index int) {
	if p.disabled || p.kept[key] {
		return
	}
	if p.kept == nil {
		p.kept = make(map[string]bool)
		p.keptIndices = make(map[int]bool)
	}
	if len(p.kept)+len(p.dropped) >= openAIEmptyMessageTrackedItems {
		p.disabled = true
		return
	}
	p.kept[key] = true
	p.keptIndices[index] = true
}

func (p *openAIResponsesMessageProjection) canDrop(key string, index int) bool {
	return !p.disabled && !p.kept[key] && !p.keptIndices[index] && (!p.hasEmitted || index > p.emittedIndex)
}

func (p *openAIResponsesMessageProjection) drop(key string, index int) {
	if p.dropped == nil {
		p.dropped = make(map[string]bool)
	}
	p.dropped[key] = true
	i := sort.SearchInts(p.indices, index)
	if i == len(p.indices) || p.indices[i] != index {
		p.indices = append(p.indices, 0)
		copy(p.indices[i+1:], p.indices[i:])
		p.indices[i] = index
	}
	if len(p.kept)+len(p.dropped) >= openAIEmptyMessageTrackedItems {
		p.disabled = true
	}
}

func (p *openAIResponsesMessageProjection) matches(data []byte) bool {
	return matchesOpenAIMessageCandidate(p.candidate, data)
}

func matchesOpenAIMessageCandidate(candidate *openAIEmptyMessageCandidate, data []byte) bool {
	if candidate == nil {
		return false
	}
	i, ok := openAIMessageEventIndex(data)
	if !ok || i != candidate.index {
		return false
	}
	id := gjson.GetBytes(data, "item_id").Str
	if id == "" {
		id = gjson.GetBytes(data, "item.id").Str
	}
	return id == "" || candidate.id == "" || id == candidate.id
}

func openAIMessageEventMayStayBlank(data []byte, typ string) bool {
	// Do not lose accounting or opaque protocol additions on discarded events.
	if !gjson.ValidBytes(data) {
		return false
	}
	valid := true
	seen := uint16(0)
	fields := [...]string{"type", "sequence_number", "output_index", "item_id", "content_index", "response_id", "item", "part", "delta", "text", "logprobs"}
	gjson.ParseBytes(data).ForEach(func(k, v gjson.Result) bool {
		field := -1
		for i, name := range fields {
			if k.Str == name {
				field = i
				break
			}
		}
		if field < 0 || seen&(1<<field) != 0 {
			valid = false
			return false
		}
		seen |= 1 << field
		switch k.Str {
		case "type":
			valid = v.Type == gjson.String
		case "sequence_number", "output_index", "content_index":
			valid = v.Type == gjson.Number && v.Num >= 0 && v.Num == float64(v.Int())
		case "item_id", "response_id":
			valid = v.Type == gjson.String
		case "item", "part":
			valid = v.IsObject()
		case "delta", "text":
			valid = v.Type == gjson.String
		case "logprobs":
			valid = v.Type == gjson.Null || (v.IsArray() && len(v.Array()) == 0)
		}
		return valid
	})
	if !valid {
		return false
	}
	for _, field := range []string{"item_id", "content_index", "part", "delta", "text", "logprobs"} {
		if (typ == "response.output_item.added" || typ == "response.output_item.done") && gjson.GetBytes(data, field).Exists() {
			return false
		}
	}
	for _, field := range []string{"item", "delta", "text", "logprobs"} {
		if (typ == "response.content_part.added" || typ == "response.content_part.done") && gjson.GetBytes(data, field).Exists() {
			return false
		}
	}
	for _, field := range []string{"item", "part", "text"} {
		if typ == "response.output_text.delta" && gjson.GetBytes(data, field).Exists() {
			return false
		}
	}
	for _, field := range []string{"item", "part", "delta"} {
		if typ == "response.output_text.done" && gjson.GetBytes(data, field).Exists() {
			return false
		}
	}
	switch typ {
	case "response.output_item.added":
		return openAIWhitespaceAssistantMessage(gjson.GetBytes(data, "item"), false)
	case "response.output_item.done":
		return openAIWhitespaceAssistantMessage(gjson.GetBytes(data, "item"), true)
	case "response.content_part.added", "response.content_part.done":
		return openAIEmptyOutputText(gjson.GetBytes(data, "part"), typ == "response.content_part.done")
	case "response.output_text.delta":
		v := gjson.GetBytes(data, "delta")
		return v.Type == gjson.String && strings.TrimSpace(v.Str) == ""
	case "response.output_text.done":
		v := gjson.GetBytes(data, "text")
		return v.Type == gjson.String && strings.TrimSpace(v.Str) == ""
	default:
		return false
	}
}

func (p *openAIResponsesMessageProjection) push(ev openAIResponsesDeliveryEvent) {
	p.pending = append(p.pending, openAIResponsesDeliveryEvent{data: bytes.Clone(ev.data), wire: bytes.Clone(ev.wire)})
	p.bytes += len(ev.data) + len(ev.wire)
}

func (p *openAIResponsesMessageProjection) emit(ev openAIResponsesDeliveryEvent, emit func(openAIResponsesDeliveryEvent) error) error {
	data := ev.data
	changed := false
	typ := gjson.GetBytes(data, "type").Str
	if openAIStreamEventTypeIsTerminal(typ) || typ == "error" {
		next, outputChanged := p.filterOutput(data, "response.output")
		if !outputChanged {
			next, outputChanged = p.filterOutput(data, "output")
		}
		if outputChanged {
			data = next
			changed = true
		}
		p.finished = true
	}
	valid := (len(p.removedSequences) == 0 && len(p.indices) == 0) || gjson.ValidBytes(data)
	if len(p.removedSequences) > 0 && valid {
		v := gjson.GetBytes(data, "sequence_number")
		if v.Type == gjson.Number && v.Num >= 0 && v.Num == float64(v.Int()) {
			shift := sort.SearchInts(p.removedSequences, int(v.Int()))
			if shift > 0 {
				if next, err := sjson.SetBytes(data, "sequence_number", v.Int()-int64(shift)); err == nil {
					data = next
					changed = true
				}
			}
		}
	}
	if index, ok := openAIMessageEventIndex(data); ok {
		if !p.hasEmitted || index > p.emittedIndex {
			p.emittedIndex, p.hasEmitted = index, true
		}
		if len(p.indices) > 0 && valid {
			if shift := sort.SearchInts(p.indices, index); shift > 0 {
				if next, err := sjson.SetBytes(data, "output_index", index-shift); err == nil {
					data = next
					changed = true
				}
			}
		}
	}
	if changed {
		ev.data = data
		if ev.wire != nil {
			ev.wire = rewriteOpenAISSEMessagePayload(ev.wire, data)
		}
	}
	return emit(ev)
}

func (p *openAIResponsesMessageProjection) noteRemoved(ev openAIResponsesDeliveryEvent) {
	sequence := gjson.GetBytes(ev.data, "sequence_number")
	if sequence.Type != gjson.Number || sequence.Num < 0 || sequence.Num != float64(sequence.Int()) {
		return
	}
	value := int(sequence.Int())
	index := sort.SearchInts(p.removedSequences, value)
	if index < len(p.removedSequences) && p.removedSequences[index] == value {
		return
	}
	p.removedSequences = append(p.removedSequences, 0)
	copy(p.removedSequences[index+1:], p.removedSequences[index:])
	p.removedSequences[index] = value
}

// Finish preserves an unresolved message on EOF, interruption or buffer cap.
// A missing terminal item is never evidence that its whitespace is disposable.
func (p *openAIResponsesMessageProjection) Finish(emit func(openAIResponsesDeliveryEvent) error) error {
	if len(p.pending) == 0 {
		return nil
	}
	if p.candidate != nil {
		p.keep(openAIMessageKey(p.candidate.id, p.candidate.index), p.candidate.index)
	}
	events := p.pending
	p.pending = nil
	p.candidate = nil
	p.bytes = 0
	for _, ev := range events {
		if gjson.GetBytes(ev.data, "item.type").Str == "message" {
			if key, index, ok := p.trackedKey(ev.data); ok {
				p.keep(key, index)
			}
		}
		if err := p.emit(ev, emit); err != nil {
			return err
		}
	}
	return nil
}

func (p *openAIResponsesMessageProjection) removeCandidate(emit func(openAIResponsesDeliveryEvent) error) error {
	candidate := p.candidate
	p.drop(openAIMessageKey(candidate.id, candidate.index), candidate.index)
	events := p.pending
	p.pending = nil
	p.bytes = 0
	p.candidate = nil
	for _, ev := range events {
		if matchesOpenAIMessageCandidate(candidate, ev.data) {
			p.noteRemoved(ev)
			continue
		}
		if err := p.Accept(ev, emit); err != nil {
			return err
		}
	}
	return nil
}

func (p *openAIResponsesMessageProjection) Accept(ev openAIResponsesDeliveryEvent, emit func(openAIResponsesDeliveryEvent) error) error {
	typ := gjson.GetBytes(ev.data, "type").Str
	if typ == "response.created" || p.finished {
		if err := p.Finish(emit); err != nil {
			return err
		}
		*p = openAIResponsesMessageProjection{}
	}
	terminal := openAIStreamEventTypeIsTerminal(typ) || typ == "error"
	if p.candidate != nil {
		matches := p.matches(ev.data)
		if p.bytes+len(ev.data)+len(ev.wire) > openAIEmptyMessageBufferBytes || len(p.pending)+1 > openAIEmptyMessageBufferEvents {
			p.disabled = true
			if err := p.Finish(emit); err != nil {
				return err
			}
			return p.emit(ev, emit)
		}
		p.push(ev)
		if matches {
			if !openAIMessageEventMayStayBlank(ev.data, typ) {
				return p.Finish(emit)
			}
			if typ == "response.output_item.done" {
				return p.removeCandidate(emit)
			}
		}
		if terminal || p.bytes > openAIEmptyMessageBufferBytes || len(p.pending) >= openAIEmptyMessageBufferEvents {
			return p.Finish(emit)
		}
		return nil
	}
	if !p.disabled && (typ == "response.output_item.added" || typ == "response.output_item.done") && gjson.GetBytes(ev.data, "item.type").Str == "message" {
		key, index, ok := p.trackedKey(ev.data)
		if ok && p.canDrop(key, index) && !p.dropped[key] && openAIMessageEventMayStayBlank(ev.data, typ) {
			if typ == "response.output_item.done" {
				p.drop(key, index)
				p.noteRemoved(ev)
				return nil
			}
			if len(ev.data)+len(ev.wire) > openAIEmptyMessageBufferBytes {
				p.disabled = true
				return p.emit(ev, emit)
			}
			p.candidate = &openAIEmptyMessageCandidate{id: gjson.GetBytes(ev.data, "item.id").Str, index: index}
			p.push(ev)
			return nil
		}
		if ok {
			p.keep(key, index)
		}
	}
	if !p.disabled && typ == "response.output_text.delta" && openAIMessageEventMayStayBlank(ev.data, typ) {
		key, index, ok := p.trackedKey(ev.data)
		if ok && p.canDrop(key, index) && !p.dropped[key] {
			if len(ev.data)+len(ev.wire) > openAIEmptyMessageBufferBytes {
				p.disabled = true
				return p.emit(ev, emit)
			}
			p.candidate = &openAIEmptyMessageCandidate{id: gjson.GetBytes(ev.data, "item_id").Str, index: index}
			p.push(ev)
			return nil
		}
		if ok {
			p.keep(key, index)
		}
	}
	return p.emit(ev, emit)
}

func (p *openAIResponsesMessageProjection) filterOutput(data []byte, path string) ([]byte, bool) {
	output := gjson.GetBytes(data, path)
	if !output.IsArray() || !gjson.ValidBytes(data) {
		return data, false
	}
	remove := func(index int, item gjson.Result) bool {
		if !openAIWhitespaceAssistantMessage(item, true) {
			return false
		}
		key := openAIMessageKey(item.Get("id").Str, index)
		return p.dropped[key] || p.canDrop(key, index)
	}
	changed := false
	output.ForEach(func(index, item gjson.Result) bool {
		changed = remove(int(index.Int()), item)
		return !changed
	})
	if !changed {
		return data, false
	}
	parent := gjson.ParseBytes(data)
	for _, field := range strings.Split(path, ".") {
		count := 0
		parent.ForEach(func(k, _ gjson.Result) bool {
			if k.Str == field {
				count++
			}
			return true
		})
		if !parent.IsObject() || count != 1 {
			return data, false
		}
		parent = parent.Get(field)
	}
	out := make([]byte, 0, len(output.Raw))
	out = append(out, '[')
	output.ForEach(func(index, item gjson.Result) bool {
		if !remove(int(index.Int()), item) {
			if len(out) > 1 {
				out = append(out, ',')
			}
			out = append(out, item.Raw...)
		}
		return true
	})
	out = append(out, ']')
	next, err := sjson.SetRawBytes(data, path, out)
	if err != nil {
		return data, false
	}
	return next, true
}

func filterOpenAIWhitespaceMessagesJSON(body []byte) []byte {
	if !bytes.Contains(body, []byte(`"message"`)) || !bytes.Contains(body, []byte(`"output"`)) {
		return body
	}
	var p openAIResponsesMessageProjection
	if next, changed := p.filterOutput(body, "output"); changed {
		return next
	}
	if next, changed := p.filterOutput(body, "response.output"); changed {
		return next
	}
	return body
}
