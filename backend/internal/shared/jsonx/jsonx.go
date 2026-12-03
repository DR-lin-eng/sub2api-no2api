// Package jsonx is the JSON codec for protocol conversion hot paths.
//
// The default backend uses goccy/go-json for encoding and for bounded decodes
// into zero-valued targets. Encoding/json handles populated targets, large
// inputs, and errors. Custom UnmarshalJSON methods use encoding/json directly
// to keep the fallback from repeating at each recursion level.
// Build with -tags=jsonx_std to use encoding/json throughout.
package jsonx

// Marshal encodes the JSON representation of a protocol value.
func Marshal(v any) ([]byte, error) { return marshal(v) }

// Unmarshal decodes a JSON document into the value pointed to by v.
func Unmarshal(data []byte, v any) error { return unmarshal(data, v) }
