package protocol

// SSENoopBlankLineFilter removes blank lines that do not terminate an SSE
// event. Some upstream APIs send a bare LF as a transport heartbeat. In SSE,
// that line is a no-op when no event fields preceded it, but it is also the
// event boundary after a real field and must be preserved in that case.
//
// Comments count as fields here so an upstream comment heartbeat (`:\n\n`)
// keeps its existing behavior. The filter is stateful and must be used by one
// stream only.
type SSENoopBlankLineFilter struct {
	hasEventFields bool
}

func NewSSENoopBlankLineFilter() *SSENoopBlankLineFilter {
	return &SSENoopBlankLineFilter{}
}

// KeepLine reports whether line should be delivered to the SSE consumer.
// Lines may include their CR/LF terminator or be scanner tokens without one.
func (f *SSENoopBlankLineFilter) KeepLine(line []byte) bool {
	if f == nil {
		return true
	}
	return f.keepBlankLine(isSSEBlankLine(line))
}

// KeepString is the allocation-free form for scanners that expose string
// tokens instead of byte slices.
func (f *SSENoopBlankLineFilter) KeepString(line string) bool {
	if f == nil {
		return true
	}
	return f.keepBlankLine(isSSEBlankString(line))
}

func (f *SSENoopBlankLineFilter) keepBlankLine(blank bool) bool {
	if blank {
		if !f.hasEventFields {
			return false
		}
		f.hasEventFields = false
		return true
	}
	f.hasEventFields = true
	return true
}

func isSSEBlankString(line string) bool {
	switch len(line) {
	case 0:
		return true
	case 1:
		return line[0] == '\n' || line[0] == '\r'
	case 2:
		return line[0] == '\r' && line[1] == '\n'
	default:
		return false
	}
}

func isSSEBlankLine(line []byte) bool {
	switch len(line) {
	case 0:
		return true
	case 1:
		return line[0] == '\n' || line[0] == '\r'
	case 2:
		return line[0] == '\r' && line[1] == '\n'
	default:
		return false
	}
}
