//go:build !jsonx_std

package jsonx

import (
	"encoding"
	"encoding/json"
	"reflect"

	gojson "github.com/goccy/go-json"
)

var (
	marshal = gojson.Marshal
	valid   = gojson.Valid
)

// unmarshal decodes with goccy but keeps encoding/json's error-path state for
// zero-valued targets: goccy may fill v before rejecting trailing bytes or a
// nested mismatch, and callers that ignore the error must still see the
// standard library's result.
//   - invalid JSON, or a nested type mismatch: reset v and re-decode with
//     encoding/json (same state and error type).
//   - top-level kind mismatch (the common "try string, then array" probe):
//     encoding/json leaves v untouched, so only reset v and return goccy's error.
//
// Pre-populated targets cannot be reset: invalid input goes straight to
// encoding/json, valid input with a type mismatch may merge differently.
func unmarshal(data []byte, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return json.Unmarshal(data, v)
	}
	elem := rv.Elem()
	if !elem.IsZero() {
		if !gojson.Valid(data) {
			return json.Unmarshal(data, v)
		}
		return gojson.Unmarshal(data, v)
	}
	err := gojson.Unmarshal(data, v)
	if err == nil {
		return nil
	}
	elem.SetZero()
	if gojson.Valid(data) && topLevelKindMismatch(data, rv.Type()) {
		return err
	}
	return json.Unmarshal(data, v)
}

// unmarshalNested only falls back for invalid JSON, which encoding/json rejects
// before calling any UnmarshalJSON method.
func unmarshalNested(data []byte, v any) error {
	err := gojson.Unmarshal(data, v)
	if err != nil && !gojson.Valid(data) {
		return json.Unmarshal(data, v)
	}
	return err
}

var (
	jsonUnmarshalerType = reflect.TypeFor[json.Unmarshaler]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// topLevelKindMismatch reports whether encoding/json rejects data for *ptr
// without decoding anything, given that data is valid JSON.
func topLevelKindMismatch(data []byte, ptr reflect.Type) bool {
	if ptr.Implements(jsonUnmarshalerType) || ptr.Implements(textUnmarshalerType) {
		return false
	}
	t := ptr.Elem()
	if t.Kind() == reflect.Interface {
		return false
	}
	first := byte(0)
	for _, c := range data {
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			first = c
			break
		}
	}
	switch first {
	case '"':
		return t.Kind() != reflect.String && (t.Kind() != reflect.Slice || t.Elem().Kind() != reflect.Uint8)
	case '[':
		return t.Kind() != reflect.Slice && t.Kind() != reflect.Array
	case '{':
		return t.Kind() != reflect.Struct && t.Kind() != reflect.Map
	case 't', 'f':
		return t.Kind() != reflect.Bool
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		switch t.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
			reflect.Float32, reflect.Float64:
			return false
		}
		return true
	}
	return false
}

// Backend names the active codec for logs and benchmarks.
const Backend = "goccy/go-json"
