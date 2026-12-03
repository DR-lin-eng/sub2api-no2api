//go:build !jsonx_std

package jsonx

import gojson "github.com/goccy/go-json"

var (
	marshal   = gojson.Marshal
	unmarshal = gojson.Unmarshal
	valid     = gojson.Valid
)

// Backend names the active codec for logs and benchmarks.
const Backend = "goccy/go-json"
