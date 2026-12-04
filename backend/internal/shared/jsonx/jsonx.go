// Package jsonx is the JSON codec for protocol conversion hot paths.
//
// The default backend uses goccy/go-json for encoding, validation, and decodes
// into zero-valued targets. Encoding/json handles populated targets and
// restores target state on errors. UnmarshalNested avoids repeat decodes during
// recursive fallback.
// Build with -tags=jsonx_std to use encoding/json throughout.
package jsonx

// Marshal encodes the JSON representation of a protocol value.
func Marshal(v any) ([]byte, error) { return marshal(v) }

// Unmarshal decodes a JSON document into the value pointed to by v.
func Unmarshal(data []byte, v any) error { return unmarshal(data, v) }

// UnmarshalNested decodes into a temporary value inside UnmarshalJSON methods.
// Callers should assign the receiver only after a successful decode.
func UnmarshalNested(data []byte, v any) error { return unmarshalNested(data, v) }

// Valid reports whether data contains a complete JSON value.
func Valid(data []byte) bool { return valid(data) }
