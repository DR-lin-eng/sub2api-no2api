package protocol

import (
	"bytes"
	"strings"
	"sync"
	"unsafe"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	openAIRequestBodyIndexContextKey          = "openai_request_body_index"
	OpenAICodexBootstrapCheckedBodyContextKey = "openai_codex_bootstrap_checked_body"
)

// openAIRequestBodyIndex records where each top-level member of one request
// body starts. gjson.GetBytes(body, "field") has to skip every preceding
// member, so a field that follows a large input array costs a full body scan
// on every lookup; the index pays for that scan once per body.
//
// The index is read-only and tied to the exact byte slice it was built from.
// Request bodies are never modified in place: every rewrite produces a new
// slice, which no longer matches and gets its own index.
type openAIRequestBodyIndex struct {
	body   []byte
	Object bool                          `json:"-" yaml:"-"`
	Fields []openAIRequestBodyIndexField `json:"-" yaml:"-"`

	inputItemTypesOnce sync.Once
	inputItemTypes     []string
}

const openAIRequestBodyIndexLinearTypeLimit = 16

type openAIRequestBodyIndexField struct {
	Key   string       `json:"-" yaml:"-"`
	Value gjson.Result `json:"-" yaml:"-"`
}

func NewOpenAIRequestBodyIndex(body []byte) *openAIRequestBodyIndex {
	index := &openAIRequestBodyIndex{body: body}
	// Match gjson.GetBytes by starting at the first root container.
	rootOffset := -1
	for i := 0; i < len(body) && rootOffset < 0; i++ {
		switch body[i] {
		case '{':
			rootOffset = i
		case '[':
			return index
		}
	}
	if rootOffset < 0 {
		return index
	}
	index.Object = true
	root := body[rootOffset:]
	nextKeyOffset := 1
	jsonview.ParseRaw(root).ForEach(func(key, value gjson.Result) bool {
		if key.Index < nextKeyOffset || key.Index > len(root) {
			return false
		}
		// Result.ForEach can continue after the root '}' on malformed input.
		// The separator range excludes braces inside the preceding parsed value.
		if bytes.IndexByte(root[nextKeyOffset:key.Index], '}') >= 0 {
			return false
		}
		nextKeyOffset = value.Index + len(value.Raw)
		value.Index += rootOffset
		index.Fields = append(index.Fields, openAIRequestBodyIndexField{Key: key.Str, Value: value})
		return true
	})
	return index
}

func (x *openAIRequestBodyIndex) Covers(body []byte) bool {
	return x != nil && len(x.body) == len(body) && unsafe.SliceData(x.body) == unsafe.SliceData(body)
}

// Lookup resolves a gjson path whose first segment is a plain top-level key.
// The result is a zero-copy view of the body: use it for checks that finish
// before the caller returns, and Get for values that are stored.
func (x *openAIRequestBodyIndex) Lookup(path string) gjson.Result {
	if x == nil || len(x.body) == 0 {
		return gjson.Result{}
	}
	head, rest, nested := strings.Cut(path, ".")
	if !x.Object || head == "" || strings.ContainsAny(head, `*?#|@\!{}[]()`) {
		return gjson.Get(unsafe.String(unsafe.SliceData(x.body), len(x.body)), path)
	}
	for i := range x.Fields {
		if x.Fields[i].Key != head {
			continue
		}
		value := x.Fields[i].Value
		if !nested {
			return value
		}
		// gjson keeps scanning later duplicate keys when a nested path misses.
		if value.Type != gjson.JSON {
			continue
		}
		if found := value.Get(rest); found.Exists() {
			return found
		}
	}
	return gjson.Result{}
}

// Get is Lookup with the result detached from the body, like gjson.GetBytes.
func (x *openAIRequestBodyIndex) Get(path string) gjson.Result {
	value := x.Lookup(path)
	if value.Type == gjson.String && len(value.Str) > 0 {
		value.Str = strings.Clone(value.Str)
	}
	value.Raw = strings.Clone(value.Raw)
	return value
}

// InputItemTypes lists the distinct "type" values of the input array items,
// as item.Get("type").String() reports them. It is computed once per body.
func (x *openAIRequestBodyIndex) InputItemTypes() []string {
	if x == nil {
		return nil
	}
	x.inputItemTypesOnce.Do(func() {
		input := x.Lookup("input")
		if !input.IsArray() {
			return
		}
		// A body may carry a distinct type per item, so past a handful of
		// types the duplicate check moves to a set to stay linear.
		var seenSet map[string]struct{}
		input.ForEach(func(_, item gjson.Result) bool {
			itemType := item.Get("type").String()
			if seenSet != nil {
				if _, ok := seenSet[itemType]; ok {
					return true
				}
			} else {
				for _, seen := range x.inputItemTypes {
					if seen == itemType {
						return true
					}
				}
			}
			itemType = strings.Clone(itemType)
			x.inputItemTypes = append(x.inputItemTypes, itemType)
			if seenSet != nil {
				seenSet[itemType] = struct{}{}
			} else if len(x.inputItemTypes) > openAIRequestBodyIndexLinearTypeLimit {
				seenSet = make(map[string]struct{}, 2*len(x.inputItemTypes))
				for _, seen := range x.inputItemTypes {
					seenSet[seen] = struct{}{}
				}
			}
			return true
		})
	})
	return x.inputItemTypes
}

// openAIRequestBodyIndexFor returns the index of body, reusing the one cached
// on the request context when it was built from the same slice. Only the most
// recent body is kept, so at most one superseded body stays reachable.
func OpenAIRequestBodyIndexFor(c *gin.Context, body []byte) *openAIRequestBodyIndex {
	if c == nil {
		return NewOpenAIRequestBodyIndex(body)
	}
	if cached, ok := c.Get(openAIRequestBodyIndexContextKey); ok {
		if index, ok := cached.(*openAIRequestBodyIndex); ok && index.Covers(body) {
			return index
		}
	}
	index := NewOpenAIRequestBodyIndex(body)
	c.Set(openAIRequestBodyIndexContextKey, index)
	return index
}

// OpenAIRequestBodyField is gjson.GetBytes(body, path) for a path that starts
// with a top-level key, served from the per-request body index. Without a
// request context there is nowhere to keep the index, so it reads body directly.
func OpenAIRequestBodyField(c *gin.Context, body []byte, path string) gjson.Result {
	if c == nil {
		return gjson.GetBytes(body, path)
	}
	return OpenAIRequestBodyIndexFor(c, body).Get(path)
}

// singleInputObject reports whether body is an object that starts at its
// first non-space byte and holds at most one top-level "input" member.
func (x *openAIRequestBodyIndex) SingleInputObject() bool {
	if x == nil || !x.Object {
		return false
	}
	for _, b := range x.body {
		if b == '{' {
			break
		}
		if b != ' ' && b != '\t' && b != '\n' && b != '\r' {
			return false
		}
	}
	inputs := 0
	for i := range x.Fields {
		if x.Fields[i].Key == "input" {
			inputs++
		}
	}
	return inputs <= 1
}

// HasTopLevelKey reports whether any top-level member name satisfies match.
func (x *openAIRequestBodyIndex) HasTopLevelKey(match func(string) bool) bool {
	if x == nil {
		return false
	}
	for i := range x.Fields {
		if match(x.Fields[i].Key) {
			return true
		}
	}
	return false
}
