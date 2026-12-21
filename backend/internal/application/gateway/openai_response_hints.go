package gateway

import (
	"bytes"
	"fmt"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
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
func collectResponseHintEdits(obj gjson.Result, removeBreakpoint, removeMetadata bool, edits *[]jsonview.Edit) bool {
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
		if (removeBreakpoint && key.Str == responseBreakpoint) || (removeMetadata && key.Str == responseInternalMetadata) {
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
	if !breakpoint && !metadata {
		return body, false, nil
	}
	root := jsonview.ParseRaw(body)
	var edits []jsonview.Edit
	if breakpoint && scope != contentBreakpoints {
		if !collectResponseHintEdits(root, true, false, &edits) {
			return body, false, fmt.Errorf("locate response cache hint")
		}
	}
	valid := true
	if input := root.Get("input"); input.IsArray() {
		input.ForEach(func(_, item gjson.Result) bool {
			if !item.IsObject() {
				return true
			}
			if scope != contentBreakpoints {
				valid = collectResponseHintEdits(item, breakpoint, metadata, &edits)
				if !valid {
					return false
				}
			}
			if breakpoint {
				if content := item.Get("content"); content.IsArray() {
					content.ForEach(func(_, part gjson.Result) bool {
						valid = collectResponseHintEdits(part, true, false, &edits)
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
	if account == nil || !account.UsesOpenAICodexProtocol() {
		return body, false, nil
	}
	return stripResponseHints(body, oauthResponseHints)
}
