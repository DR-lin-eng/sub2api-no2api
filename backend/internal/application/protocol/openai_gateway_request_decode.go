package protocol

import (
	"encoding/json"

	"github.com/tidwall/gjson"
)

// Keep the existing decoded types used by request transforms, while preserving
// numeric metadata before those transforms marshal the whole request again.
func DecodeOpenAIRequestObject(body []byte, reqBody *map[string]any) error {
	if err := json.Unmarshal(body, reqBody); err != nil {
		return err
	}
	if raw := gjson.GetBytes(body, "client_metadata"); raw.IsObject() {
		metadata, err := DecodeCodexMetadataObject(raw.Raw)
		if err != nil {
			return err
		}
		(*reqBody)["client_metadata"] = metadata
	}
	return nil
}
