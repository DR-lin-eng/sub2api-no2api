package domain

import (
	"encoding/json"
)

type UpstreamModelEntry struct {
	Slug         string          `json:"slug"`
	ID           string          `json:"id"`
	Model        string          `json:"model"`
	ModelID      string          `json:"modelId"`
	ModelIDSnake string          `json:"model_id"`
	Name         string          `json:"name"`
	Meta         json.RawMessage `json:"_meta"`
}
