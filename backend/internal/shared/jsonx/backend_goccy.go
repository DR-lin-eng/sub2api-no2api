//go:build !jsonx_std

package jsonx

import (
	"bytes"
	"encoding/json"
	"reflect"

	gojson "github.com/goccy/go-json"
)

var valid = gojson.Valid

func unmarshalNested(data []byte, v any) error {
	if err := gojson.Unmarshal(data, v); err != nil {
		if !valid(data) {
			return json.Unmarshal(data, v)
		}
		return err
	}
	return nil
}

func marshal(v any) ([]byte, error) {
	data, err := gojson.Marshal(v)
	if err != nil {
		return json.Marshal(v)
	}
	return data, nil
}

func unmarshal(data []byte, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || !rv.Elem().IsZero() {
		return json.Unmarshal(data, v)
	}

	// Content fields commonly probe for a string before decoding an array.
	if _, ok := v.(*string); ok {
		trimmed := bytes.TrimLeft(data, " \t\r\n")
		if len(trimmed) == 0 || (trimmed[0] != '"' && trimmed[0] != 'n') {
			return json.Unmarshal(data, v)
		}
	}
	if err := gojson.Unmarshal(data, v); err != nil {
		rv.Elem().SetZero()
		return json.Unmarshal(data, v)
	}
	return nil
}
