//go:build jsonx_std

package jsonx

import "encoding/json"

var (
	marshal         = json.Marshal
	unmarshal       = json.Unmarshal
	unmarshalNested = json.Unmarshal
	valid           = json.Valid
)
