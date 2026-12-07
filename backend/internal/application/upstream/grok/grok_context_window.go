package grok

import (
	"encoding/json"
	"github.com/tidwall/gjson"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const grokContextLengthExceededMarker = "[input_too_large]"

const grokContextLengthExceededMessage = "The prompt is too long for this model's context window"

// GrokContextWindowHeader carries the model's context window in tokens. Grok
// Build compacts and resends an oversized turn only when this header comes
// with the context_length_exceeded error.
const GrokContextWindowHeader = "X-Grok-Context-Window"

var reGrokContextWindowTokens = regexp.MustCompile(`\((\d+)\s+tokens\s*>\s*(\d+)\s+tokens\)`)

// grokContextLengthExceeded describes an explicit xAI context-window refusal.
// Window is the limit stated in the upstream message, or 0 when the message
// does not state it.
type grokContextLengthExceeded struct {
	Message string
	Window  int64
}

// detectGrokContextLengthExceeded reports whether an xAI 400 is the explicit
// context-window refusal. Token counts are copied only when the same upstream
// message states them; otherwise the refusal is still reported with a message
// that carries no numbers.
func DetectGrokContextLengthExceeded(statusCode int, body []byte) (grokContextLengthExceeded, bool) {
	if statusCode != http.StatusBadRequest || len(body) == 0 {
		return grokContextLengthExceeded{}, false
	}
	for _, candidate := range grokStructuredErrorMessageCandidates(body) {
		if !strings.Contains(strings.ToLower(candidate), grokContextLengthExceededMarker) {
			continue
		}
		result := grokContextLengthExceeded{Message: grokContextLengthExceededMessage}
		if m := reGrokContextWindowTokens.FindStringSubmatch(candidate); len(m) == 3 {
			actual, errA := strconv.ParseInt(m[1], 10, 64)
			limit, errB := strconv.ParseInt(m[2], 10, 64)
			if errA == nil && errB == nil && limit > 0 {
				result.Message += " (" + strconv.FormatInt(actual, 10) + " tokens > " + strconv.FormatInt(limit, 10) + " tokens)"
				result.Window = limit
			}
		}
		return result, true
	}
	return grokContextLengthExceeded{}, false
}

// grokContextWindowForClient prefers the upstream's own context-window header
// and falls back to the limit stated in the error. It returns 0 when neither
// is a positive integer, in which case no header is sent.
func GrokContextWindowForClient(upstreamHeaders http.Header, statedWindow int64) int64 {
	if upstreamHeaders != nil {
		if raw := strings.TrimSpace(upstreamHeaders.Get(GrokContextWindowHeader)); raw != "" {
			if window, err := strconv.ParseInt(raw, 10, 64); err == nil && window > 0 {
				return window
			}
		}
	}
	if statedWindow > 0 {
		return statedWindow
	}
	return 0
}

func grokStructuredErrorMessageCandidates(body []byte) []string {
	candidates := make([]string, 0, 6)
	appendCandidate := func(result gjson.Result) {
		if !result.Exists() {
			return
		}
		value := strings.TrimSpace(result.String())
		if value != "" {
			candidates = append(candidates, value)
		}
	}
	appendCandidate(gjson.GetBytes(body, "error.message"))
	appendCandidate(gjson.GetBytes(body, "error.error"))
	errorNode := gjson.GetBytes(body, "error")
	if errorNode.Type == gjson.String {
		appendCandidate(errorNode)
	}
	appendCandidate(gjson.GetBytes(body, "message"))
	appendCandidate(gjson.GetBytes(body, "detail"))
	if !json.Valid(body) {
		if plaintext := strings.TrimSpace(string(body)); plaintext != "" {
			candidates = append(candidates, plaintext)
		}
	}
	return candidates
}
