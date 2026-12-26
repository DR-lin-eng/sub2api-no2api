package gateway

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/tidwall/gjson"
)

// Model events are projected at the final write boundary. The upstream parser
// continues observing every original event, including usage and replay state.
type openAIResponsesSSEMessageWriter struct {
	http.ResponseWriter
	projection         openAIResponsesMessageProjection
	frame              []byte
	maxFrame           int
	err                error
	opaqueFrame        bool
	opaqueLineLength   int
	opaqueLastByte     byte
	preserveLineWrites bool
}

func newOpenAIResponsesSSEMessageWriter(w http.ResponseWriter, maxLine int) *openAIResponsesSSEMessageWriter {
	if maxLine <= 0 {
		maxLine = appbilling.DefaultMaxLineSize
	}
	return &openAIResponsesSSEMessageWriter{ResponseWriter: w, maxFrame: maxLine + openAIEmptyMessageBufferBytes}
}

func (w *openAIResponsesSSEMessageWriter) emit(ev openAIResponsesDeliveryEvent) error {
	if ev.wire != nil {
		if !w.preserveLineWrites {
			_, err := w.ResponseWriter.Write(ev.wire)
			return err
		}
		for len(ev.wire) > 0 {
			end := bytes.IndexByte(ev.wire, '\n')
			if end < 0 {
				end = len(ev.wire) - 1
			}
			line := ev.wire[:end+1]
			if _, err := w.ResponseWriter.Write(line); err != nil {
				return err
			}
			ev.wire = ev.wire[end+1:]
		}
		return nil
	}
	// JSON transformations preserve the event type. Rebuild a complete SSE
	// frame when output indices, sequence numbers or terminal output changed.
	typ := gjson.GetBytes(ev.data, "type").Str
	frame := make([]byte, 0, len(ev.data)+len(typ)+16)
	if typ != "" && !strings.ContainsAny(typ, "\r\n") {
		frame = append(frame, "event: "...)
		frame = append(frame, typ...)
		frame = append(frame, '\n')
	}
	frame = append(frame, "data: "...)
	frame = append(frame, ev.data...)
	frame = append(frame, '\n', '\n')
	_, err := w.ResponseWriter.Write(frame)
	return err
}

func (w *openAIResponsesSSEMessageWriter) processFrame(frame []byte) error {
	var data []byte
	var name []byte
	hasData := false
	for start := 0; start < len(frame); {
		end := bytes.IndexByte(frame[start:], '\n')
		if end < 0 {
			end = len(frame) - start
		}
		line := frame[start : start+end]
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if bytes.HasPrefix(line, []byte("event:")) {
			name = bytes.TrimSpace(line[len("event:"):])
		}
		if bytes.HasPrefix(line, []byte("data:")) {
			value := line[len("data:"):]
			for len(value) > 0 && (value[0] == ' ' || value[0] == '\t') {
				value = value[1:]
			}
			if hasData {
				joined := make([]byte, 0, len(data)+1+len(value))
				joined = append(joined, data...)
				joined = append(joined, '\n')
				data = append(joined, value...)
			} else {
				data = value
				hasData = true
			}
		}
		start += end
		if start < len(frame) {
			start++
		}
	}
	if !hasData || len(data) == 0 {
		// Comments remain immediate even while an invisible item is pending.
		_, err := w.ResponseWriter.Write(frame)
		return err
	}
	typMatches, typeKnown := openAIResponsesSSENameMatchesJSONType(name, data)
	if len(name) > 0 && !typeKnown {
		typMatches = gjson.GetBytes(data, "type").Str == string(name)
		typeKnown = true
	}
	if len(name) > 0 && typeKnown && !typMatches {
		if err := w.projection.Finish(w.emit); err != nil {
			return err
		}
		w.projection.disabled = true
		return w.projection.emit(openAIResponsesDeliveryEvent{data: data, wire: frame}, w.emit)
	}
	if typMatches && !w.projection.disabled && w.projection.candidate == nil &&
		len(w.projection.indices) == 0 && len(w.projection.removedSequences) == 0 && len(w.projection.dropped) == 0 &&
		!openAIResponsesSSENameCanProject(name) {
		if bytes.Equal(name, []byte("response.output_text.delta")) {
			if delta := gjson.GetBytes(data, "delta"); delta.Type == gjson.String && strings.TrimSpace(delta.Str) == "" {
				return w.projection.Accept(openAIResponsesDeliveryEvent{data: data, wire: frame}, w.emit)
			}
		}
		index, hasIndex := 0, false
		if bytes.Contains(data, []byte(`"output_index"`)) {
			index, hasIndex = openAIMessageEventIndex(data)
		}
		if hasIndex {
			if !w.projection.hasEmitted || index > w.projection.emittedIndex {
				w.projection.emittedIndex, w.projection.hasEmitted = index, true
			}
		} else {
			itemID := gjson.GetBytes(data, "item_id")
			if itemID.Type == gjson.String && itemID.Str != "" {
				w.projection.keep(openAIMessageKey(itemID.Str, -1), -1)
			} else if bytes.Contains(name, []byte(".delta")) || bytes.Contains(name, []byte(".done")) {
				w.projection.disabled = true
			}
		}
		_, err := w.ResponseWriter.Write(frame)
		return err
	}
	return w.projection.Accept(openAIResponsesDeliveryEvent{data: data, wire: frame}, w.emit)
}

func openAIResponsesSSENameMatchesJSONType(name, data []byte) (bool, bool) {
	const prefix = `{"type":"`
	if len(name) == 0 || !bytes.HasPrefix(data, []byte(prefix)) {
		return false, false
	}
	start := len(prefix)
	end := bytes.IndexByte(data[start:], '"')
	if end < 0 {
		return false, false
	}
	return bytes.Equal(data[start:start+end], name), true
}

func openAIResponsesSSENameCanProject(name []byte) bool {
	for _, eventType := range [...]string{
		"response.output_item.added", "response.output_item.done", "error",
		"response.completed", "response.done", "response.failed",
		"response.incomplete", "response.cancelled", "response.canceled",
	} {
		if bytes.Equal(name, []byte(eventType)) {
			return true
		}
	}
	return false
}

func (w *openAIResponsesSSEMessageWriter) Write(data []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	inputLen := len(data)
	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n')
		if end < 0 {
			end = len(data) - 1
		}
		part := data[:end+1]
		data = data[end+1:]
		if !w.opaqueFrame && len(w.frame)+len(part) > w.maxFrame {
			// The upstream parser already enforces its configured line limit.
			// An unusually large multiline frame must retain its existing wire
			// behavior without growing this additional delivery buffer.
			if err := w.projection.Finish(w.emit); err != nil {
				w.err = err
				return 0, err
			}
			if len(w.projection.indices) > 0 || len(w.projection.removedSequences) > 0 {
				w.err = errors.New("responses SSE frame exceeds configured limit after client output projection")
				return 0, w.err
			}
			w.projection.disabled = true
			w.opaqueFrame = true
			line := w.frame[bytes.LastIndexByte(w.frame, '\n')+1:]
			w.opaqueLineLength = min(len(line), 2)
			if len(line) > 0 {
				w.opaqueLastByte = line[len(line)-1]
			}
			if _, err := w.ResponseWriter.Write(w.frame); err != nil {
				w.err = err
				return 0, err
			}
			w.frame = nil
		}
		if w.opaqueFrame {
			if _, err := w.ResponseWriter.Write(part); err != nil {
				w.err = err
				return 0, err
			}
			line := bytes.TrimSuffix(part, []byte{'\n'})
			w.opaqueLineLength = min(2, w.opaqueLineLength+len(line))
			if len(line) > 0 {
				w.opaqueLastByte = line[len(line)-1]
			}
			if part[len(part)-1] == '\n' {
				w.opaqueFrame = w.opaqueLineLength != 0 && (w.opaqueLineLength != 1 || w.opaqueLastByte != '\r')
				w.opaqueLineLength = 0
			}
			continue
		}
		w.frame = append(w.frame, part...)
		if len(part) > 0 && part[len(part)-1] == '\n' {
			lineStart := bytes.LastIndexByte(w.frame[:len(w.frame)-1], '\n') + 1
			line := w.frame[lineStart : len(w.frame)-1]
			if len(bytes.TrimSuffix(line, []byte{'\r'})) == 0 {
				if err := w.processFrame(w.frame); err != nil {
					w.err = err
					return 0, err
				}
				w.frame = w.frame[:0]
			}
		}
	}
	return inputLen, nil
}

func (w *openAIResponsesSSEMessageWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *openAIResponsesSSEMessageWriter) Finish() error {
	if w.err != nil {
		return w.err
	}
	if len(w.frame) > 0 {
		w.err = w.processFrame(w.frame)
		w.frame = nil
		if w.err != nil {
			return w.err
		}
	}
	// EOF dispatches a complete JSON event while preserving its original SSE
	// ending. An unresolved added item still has to be released unchanged.
	w.err = w.projection.Finish(w.emit)
	return w.err
}

func rewriteOpenAISSEMessagePayload(frame, data []byte) []byte {
	out := make([]byte, 0, len(frame)+len(data))
	written := false
	for len(frame) > 0 {
		end := bytes.IndexByte(frame, '\n')
		if end < 0 {
			end = len(frame) - 1
		}
		line := frame[:end+1]
		frame = frame[end+1:]
		if bytes.HasPrefix(line, []byte("data:")) {
			if written {
				continue
			}
			out = append(out, "data: "...)
			out = append(out, data...)
			if bytes.HasSuffix(line, []byte("\r\n")) {
				out = append(out, '\r', '\n')
			} else if bytes.HasSuffix(line, []byte("\n")) {
				out = append(out, '\n')
			}
			written = true
		} else {
			out = append(out, line...)
		}
	}
	return out
}

func projectOpenAIResponsesMessageWriter(write func([]byte) error) (func([]byte) error, func() error) {
	var projection openAIResponsesMessageProjection
	emit := func(ev openAIResponsesDeliveryEvent) error { return write(ev.data) }
	return func(data []byte) error { return projection.Accept(openAIResponsesDeliveryEvent{data: data}, emit) }, func() error { return projection.Finish(emit) }
}

var _ io.Writer = (*openAIResponsesSSEMessageWriter)(nil)
