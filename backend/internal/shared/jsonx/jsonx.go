// Package jsonx is the JSON codec for protocol conversion hot paths.
//
// The default backend is goccy/go-json, which is byte-for-byte compatible with
// encoding/json for the protocol types (see the apicompat equivalence tests and
// fuzz target) while avoiding encoding/json's re-validation and compaction of
// every RawMessage and MarshalJSON result. Build with -tags=jsonx_std to fall
// back to encoding/json.
package jsonx

// Marshal is a drop-in replacement for encoding/json.Marshal.
func Marshal(v any) ([]byte, error) { return marshal(v) }

// Unmarshal is a drop-in replacement for encoding/json.Unmarshal.
func Unmarshal(data []byte, v any) error { return unmarshal(data, v) }

// UnmarshalNested is Unmarshal for use inside UnmarshalJSON methods. It never
// re-decodes valid input with encoding/json, so a failing recursive type (e.g.
// nested Responses tools) is decoded once per level instead of twice; the
// receiver should only be assigned on success.
func UnmarshalNested(data []byte, v any) error { return unmarshalNested(data, v) }

// Valid is a drop-in replacement for encoding/json.Valid.
func Valid(data []byte) bool { return valid(data) }
