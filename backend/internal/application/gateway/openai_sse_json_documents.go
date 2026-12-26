package gateway

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"sync/atomic"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

const (
	maxOpenAIConcatenatedJSONDocuments = 16
	maxOpenAIConcatenatedJSONBytes     = 16 * 1024 * 1024
)

// splitOpenAIConcatenatedJSONDocuments recognizes the narrow corruption shape
// produced when multiple complete Responses events arrive in one transport
// message. Other malformed payloads are left untouched for normal error paths.
func SplitOpenAIConcatenatedJSONDocuments(payload []byte) ([][]byte, bool) {
	documents, repaired, _ := classifyOpenAIConcatenatedJSONDocuments(payload)
	return documents, repaired
}

// WS accepts large valid single frames even when they exceed the repair limit.
// A repaired result contains independently decoded, valid documents. Reuse that
// proof for the first document and its queued siblings in the forwarding loop.
func PrepareOpenAIWSJSONDocuments(payload []byte) (documents [][]byte, repaired, valid bool) {
	documents, repaired, valid = classifyOpenAIConcatenatedJSONDocuments(payload)
	if valid {
		// Classification validates the broadly trimmed payload. A length check
		// against JSON-only trimming proves its outer bytes were also JSON ws,
		// without rescanning the document (form-feed and NBSP must still fail).
		valid = len(bytes.Trim(payload, " \t\r\n")) == len(bytes.TrimSpace(payload))
	} else if !repaired && len(payload) > maxOpenAIConcatenatedJSONBytes {
		// The repair classifier skips oversized payloads, but WS historically
		// accepted any single frame that passes strict JSON validation.
		valid = json.Valid(payload)
	}
	return documents, repaired, valid || repaired
}

func classifyOpenAIConcatenatedJSONDocuments(payload []byte) (documents [][]byte, repaired, valid bool) {
	payload = bytes.TrimSpace(payload)
	if len(payload) == 0 || len(payload) > maxOpenAIConcatenatedJSONBytes {
		return nil, false, false
	}
	if json.Valid(payload) {
		return nil, false, true
	}

	decoder := json.NewDecoder(bytes.NewReader(payload))
	documents = make([][]byte, 0, 2)
	for {
		var raw json.RawMessage
		err := decoder.Decode(&raw)
		if err != nil {
			if err == io.EOF && len(documents) > 1 {
				return documents, true, false
			}
			return nil, false, false
		}
		raw = bytes.TrimSpace(raw)
		var envelope struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return nil, false, false
		}
		eventType := strings.TrimSpace(envelope.Type)
		if eventType == "" || strings.ContainsAny(eventType, "\r\n") {
			return nil, false, false
		}
		if len(documents) == maxOpenAIConcatenatedJSONDocuments {
			return nil, false, false
		}
		documents = append(documents, raw)
	}
}

type openAISSEJSONDocumentScanner struct {
	scanner          *bufio.Scanner
	pending          []string
	current          string
	currentDataValid bool
	buffered         []string
	inEvent          bool
	outputFilter     gatewayprotocol.SSENoopBlankLineFilter
	trackReadTime    bool
	lastReadAt       atomic.Int64
}

func newOpenAISSEJSONDocumentScanner(scanner *bufio.Scanner) *openAISSEJSONDocumentScanner {
	return &openAISSEJSONDocumentScanner{scanner: scanner}
}

// Some relays use an empty data field as a heartbeat. JSON clients try to
// decode it, even when the event is named "keepalive". Look ahead only for
// these prefixes because a blank line inside a multiline payload is legitimate.
// Pass through oversized prefixes and explicitly typed responses/errors.
func (s *openAISSEJSONDocumentScanner) nextLine() (string, bool) {
	if len(s.buffered) > 0 {
		line := s.buffered[0]
		s.buffered[0] = ""
		s.buffered = s.buffered[1:]
		return line, true
	}
	const maxPrefixBytes = 8 * 1024
	const maxPrefixLines = 16
	var prefix []string
	size := 0
	sawEmpty := false
	for s.scanner.Scan() {
		if s.trackReadTime {
			s.lastReadAt.Store(time.Now().UnixNano())
		}
		line := s.scanner.Text()
		if !s.inEvent {
			if line == "" && sawEmpty {
				prefix = prefix[:0]
				size, sawEmpty = 0, false
				continue
			}
			if len(prefix) < maxPrefixLines && size+len(line) <= maxPrefixBytes {
				data, isData := gatewayprotocol.ExtractOpenAISSEDataLine(line)
				empty := (isData && data == "") || line == "data"
				event, _ := extractOpenAISSEEventLine(line)
				if empty || event == "keepalive" || event == "ping" || event == "message" ||
					(len(prefix) > 0 && strings.HasPrefix(line, ":")) ||
					strings.HasPrefix(line, "id:") || strings.HasPrefix(line, "retry:") {
					sawEmpty = sawEmpty || empty
					size += len(line)
					prefix = append(prefix, line)
					continue
				}
			}
		}
		s.inEvent = line != "" && (s.inEvent || !strings.HasPrefix(line, ":"))
		if len(prefix) == 0 {
			return line, true
		}
		s.buffered = append(prefix[1:], line)
		return prefix[0], true
	}
	if len(prefix) > 0 && !sawEmpty {
		s.buffered = prefix[1:]
		return prefix[0], true
	}
	return "", false
}

// EnableReadTimeTracking is called before the pump starts scanning.
func (s *openAISSEJSONDocumentScanner) EnableReadTimeTracking() {
	s.trackReadTime = true
}

func (s *openAISSEJSONDocumentScanner) LastReadAt() int64 {
	if s == nil {
		return 0
	}
	return s.lastReadAt.Load()
}

func (s *openAISSEJSONDocumentScanner) Scan() bool {
	var line string
	for {
		if len(s.pending) > 0 {
			s.current = s.pending[0]
			s.pending[0] = ""
			s.pending = s.pending[1:]
			if !s.outputFilter.KeepString(s.current) {
				continue
			}
			s.currentDataValid = true
			return true
		}
		if s.scanner == nil {
			s.currentDataValid = false
			return false
		}
		var ok bool
		line, ok = s.nextLine()
		if !ok {
			s.currentDataValid = false
			return false
		}
		if !s.outputFilter.KeepString(line) {
			continue
		}
		break
	}

	data, ok := gatewayprotocol.ExtractOpenAISSEDataLine(line)
	if !ok {
		s.current = line
		s.currentDataValid = true
		return true
	}
	if len(data) > maxOpenAIConcatenatedJSONBytes {
		s.current = line
		s.currentDataValid = false
		return true
	}
	documents, repaired, valid := classifyOpenAIConcatenatedJSONDocuments([]byte(data))
	if !repaired {
		s.current = line
		s.currentDataValid = valid
		return true
	}

	expanded := make([]string, 0, len(documents)*3)
	for i, document := range documents {
		if i > 0 {
			var envelope struct {
				Type string `json:"type"`
			}
			_ = json.Unmarshal(document, &envelope)
			expanded = append(expanded, "event: "+strings.TrimSpace(envelope.Type))
		}
		expanded = append(expanded, "data: "+string(document), "")
	}
	s.inEvent = false
	s.current = expanded[0]
	s.currentDataValid = true
	s.pending = expanded[1:]
	return true
}

func (s *openAISSEJSONDocumentScanner) Text() string {
	return s.current
}

func (s *openAISSEJSONDocumentScanner) DataValid() bool {
	return s.currentDataValid
}

func (s *openAISSEJSONDocumentScanner) Err() error {
	if s.scanner == nil {
		return nil
	}
	return s.scanner.Err()
}
