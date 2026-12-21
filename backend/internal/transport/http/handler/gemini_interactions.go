package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appgemini "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"

	"github.com/tidwall/gjson"
)

func parseGeminiInteraction(body []byte) (string, error) {
	if !gjson.ValidBytes(body) {
		return "", errors.New("invalid JSON request body")
	}
	obj := gjson.Parse(gatewayprotocol.RequestJSONReadOnlyString(body))
	model := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(obj.Get("model").Str), "models/"))
	if !appgemini.IsSafeGeminiModelPathSegment(model) {
		return "", errors.New("missing or invalid model in request body")
	}
	// These fields govern transport, price and continuation selection. Reject
	// duplicate policy fields before the upstream can interpret a different value.
	var seen uint16
	var ambiguous bool
	obj.ForEach(func(k, _ gjson.Result) bool {
		var bit uint16
		switch k.Str {
		case "stream":
			bit = 1
		case "previous_interaction_id":
			bit = 2
		case "input":
			bit = 4
		case "responseFormat", "response_format":
			bit = 8
		case "imageConfig", "image_config":
			bit = 16
		case "generationConfig", "generation_config":
			bit = 32
		case "model":
			bit = 64
		default:
			return true
		}
		ambiguous = seen&bit != 0
		seen |= bit
		return !ambiguous
	})
	if ambiguous {
		return "", errors.New("duplicate Gemini Interactions field")
	}
	if stream := obj.Get("stream"); stream.Exists() && stream.Type != gjson.True && stream.Type != gjson.False {
		return "", errors.New("stream must be boolean")
	}
	return strings.Clone(model), nil
}

func buildGeminiInteractionSessionKey(apiKeyID int64, model string, body []byte) string {
	root := gjson.Parse(gatewayprotocol.RequestJSONReadOnlyString(body))
	if prev := strings.TrimSpace(root.Get("previous_interaction_id").Str); prev != "" {
		return geminiInteractionStickyKey(apiKeyID, prev)
	}
	input := root.Get("input")
	if !input.Exists() || input.Type == gjson.Null {
		return ""
	}
	// Avoid concatenating large inline attachments with the key and model.
	hash := sha256.New()
	_, _ = hash.Write([]byte(strconv.FormatInt(apiKeyID, 10) + ":" + model + ":"))
	_, _ = hash.Write(body[input.Index : input.Index+len(input.Raw)])
	return "gemini:interaction:" + hex.EncodeToString(hash.Sum(nil)[:16])
}
func geminiInteractionStickyKey(apiKeyID int64, interactionID string) string {
	sum := sha256.Sum256([]byte(strconv.FormatInt(apiKeyID, 10) + ":" + strings.TrimSpace(interactionID)))
	return "gemini:interaction:" + hex.EncodeToString(sum[:16])
}
