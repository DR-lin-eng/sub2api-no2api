//go:build jsonx_std

package jsonx

import "encoding/json"

var (
	marshal         = json.Marshal
	unmarshal       = json.Unmarshal
	unmarshalNested = json.Unmarshal
	valid           = json.Valid
)

// Backend names the active codec for logs and benchmarks.
const Backend = "encoding/json"
