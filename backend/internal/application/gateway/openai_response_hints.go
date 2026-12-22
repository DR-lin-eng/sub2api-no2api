package gateway

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	responseBreakpoint       = "prompt_cache_breakpoint"
	responseInternalMetadata = "internal_chat_message_metadata_passthrough"
)

// Only the protocol-owned object levels may be edited. Never recurse into
// schemas, tool arguments, arbitrary content objects or user strings.
type responseHintScope uint8

const (
	oauthResponseHints responseHintScope = iota
	allResponseBreakpoints
	contentBreakpoints
)

// Remove runs of adjacent keys as a single span. Use the following comma
// except at the end of the object, where the preceding one must go instead.
// Offsets always refer to the original request, even inside large media items.
func collectResponseHintEdits(obj gjson.Result, removeBreakpoint, removeMetadata, removeMaxCalls bool, edits *[]jsonview.Edit) bool {
	if !obj.IsObject() {
		return true
	}
	start, lastKept, removedEnd := -1, -1, -1
	add := func(first, last int) bool {
		lo, hi := first-obj.Index, last-obj.Index
		if lo < 1 || hi <= lo || hi >= len(obj.Raw) {
			return false
		}
		edit, ok := jsonview.NewEdit(gjson.Result{Index: first, Raw: obj.Raw[lo:hi]}, "")
		if ok {
			*edits = append(*edits, edit)
		}
		return ok
	}
	valid := true
	obj.ForEach(func(key, value gjson.Result) bool {
		if (removeMaxCalls && key.Str == "max_tool_calls") || (removeBreakpoint && key.Str == responseBreakpoint) || (removeMetadata && key.Str == responseInternalMetadata) {
			if start < 0 {
				start = key.Index
			}
			removedEnd = value.Index + len(value.Raw)
			return true
		}
		if start >= 0 {
			valid = add(start, key.Index)
			start = -1
		}
		lastKept = value.Index + len(value.Raw)
		return valid
	})
	if !valid || start < 0 {
		return valid
	}
	if lastKept >= 0 {
		start = lastKept
	}
	return add(start, removedEnd)
}

// stripResponseHints copies the request at most once, regardless of the
// number of items or hints. Unsupported shapes remain byte-for-byte intact.
func stripResponseHints(body []byte, scope responseHintScope) ([]byte, bool, error) {
	escaped := bytes.Contains(body, []byte(`\u`))
	breakpoint := escaped || bytes.Contains(body, []byte(responseBreakpoint))
	metadata := scope == oauthResponseHints && (escaped || bytes.Contains(body, []byte(responseInternalMetadata)))
	maxCalls := scope == oauthResponseHints && (escaped || bytes.Contains(body, []byte("max_tool_calls")))
	if !breakpoint && !metadata && !maxCalls {
		return body, false, nil
	}
	root := jsonview.ParseRaw(body)
	var edits []jsonview.Edit
	if maxCalls || breakpoint && scope != contentBreakpoints {
		if !collectResponseHintEdits(root, breakpoint, false, maxCalls, &edits) {
			return body, false, fmt.Errorf("locate response cache hint")
		}
	}
	valid := true
	if input := root.Get("input"); (breakpoint || metadata) && input.IsArray() {
		input.ForEach(func(_, item gjson.Result) bool {
			if !item.IsObject() {
				return true
			}
			if scope != contentBreakpoints {
				valid = collectResponseHintEdits(item, breakpoint, metadata, false, &edits)
				if !valid {
					return false
				}
			}
			if breakpoint {
				if content := item.Get("content"); content.IsArray() {
					content.ForEach(func(_, part gjson.Result) bool {
						valid = collectResponseHintEdits(part, true, false, false, &edits)
						return valid
					})
				}
			}
			return valid
		})
	}
	if !valid {
		return body, false, fmt.Errorf("locate response input hints")
	}
	if len(edits) == 0 {
		return body, false, nil
	}
	out, ok := jsonview.Apply(body, edits)
	if !ok {
		return body, false, fmt.Errorf("apply response input hints")
	}
	return out, true, nil
}

// Keep the raw path for both the first frame and subsequent turns. API-key
// transports retain the provider-specific fields the client supplied.
func normalizeOpenAIWSInputHints(body []byte, account *domain.Account) ([]byte, bool, error) {
	if account == nil || !account.IsOpenAI() {
		return body, false, nil
	}
	if !mayNeedResponseEdits(body) {
		return body, false, nil
	}
	next, changed, err := dropOpenAIPlaceholderTools(body)
	if err != nil || !account.UsesOpenAICodexProtocol() {
		return next, changed, err
	}
	out, stripped, err := stripResponseHints(next, oauthResponseHints)
	return out, changed || stripped, err
}

// Sparse frames often contain one large text or media field. Skip it with
// byte searches. Escapes, nulls and dense objects take the full JSON path.
// This is only a negative filter. Edits always require an exact JSON match.
func mayNeedResponseEdits(body []byte) bool {
	if len(body) < 4096 || bytes.IndexByte(body, '\\') >= 0 || bytes.Contains(body, []byte("null")) {
		return true
	}
	rest := body
	for range 96 {
		i := bytes.IndexByte(rest, '"')
		if i < 0 {
			return false
		}
		rest = rest[i+1:]
		if bytes.HasPrefix(rest, []byte(responseBreakpoint)) || bytes.HasPrefix(rest, []byte(responseInternalMetadata)) ||
			bytes.HasPrefix(rest, []byte("max_tool_calls")) {
			return true
		}
		if bytes.HasPrefix(rest, []byte("type\"")) {
			value := bytes.TrimLeft(rest[len("type\""):], " \t\r\n")
			if len(value) == 0 || value[0] != ':' {
				continue
			}
			value = bytes.TrimLeft(value[1:], " \t\r\n")
			if len(value) < 2 || value[0] != '"' || value[1] == '"' || value[1] == 'n' || value[1] == 'N' || value[1] <= ' ' || value[1] >= 0x80 {
				return true
			}
		}
	}
	return true
}

func isOpenAIPlaceholderToolType(name string) bool {
	name = strings.TrimSpace(name)
	return name == "" || strings.EqualFold(name, "none") || strings.EqualFold(name, "null")
}

// Filter only explicit top-level placeholders. Borrow the original JSON
// until the first removal and preserve unfamiliar declarations verbatim.
func dropOpenAIPlaceholderTools(body []byte) ([]byte, bool, error) {
	if !bytes.Contains(body, []byte("tools")) && !bytes.Contains(body, []byte(`\u00`)) {
		return body, false, nil
	}
	tools := jsonview.ParseRaw(body).Get("tools")
	if !tools.IsArray() {
		return body, false, nil
	}
	var out []byte
	count := 0
	tools.ForEach(func(_, tool gjson.Result) bool {
		kind := tool.Get("type")
		if tool.Type == gjson.Null || (kind.Type == gjson.Null && kind.Exists()) || (kind.Type == gjson.String && isOpenAIPlaceholderToolType(kind.Str)) {
			if out == nil {
				// Preserve the whole prefix including any escaped key spelling.
				prefix := bytes.TrimRight(body[:tool.Index], " \r\n\t")
				prefix = bytes.TrimSuffix(prefix, []byte(","))
				out = append(make([]byte, 0, len(body)), prefix...)
			}
			return true
		}
		if out != nil {
			if count > 0 {
				out = append(out, ',')
			}
			out = append(out, tool.Raw...)
		}
		count++
		return true
	})
	if out == nil {
		return body, false, nil
	}
	out = append(out, ']')
	out = append(out, body[tools.Index+len(tools.Raw):]...)
	if count == 0 && bytes.Contains(out, []byte("parallel_tool_calls")) {
		var err error
		out, err = sjson.DeleteBytes(out, "parallel_tool_calls")
		if err != nil {
			return body, false, err
		}
	}
	return out, true, nil
}
