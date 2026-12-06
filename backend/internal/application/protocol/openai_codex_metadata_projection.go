package protocol

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Keep JSON ordinals intact while rewriting identity fields. float64 would
// round integers above 2^53, including values inside embedded turn metadata.
func DecodeCodexMetadataObject(raw string) (map[string]any, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var metadata map[string]any
	if err := decoder.Decode(&metadata); err != nil {
		return nil, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("unexpected trailing Codex metadata value")
	}
	return metadata, nil
}
