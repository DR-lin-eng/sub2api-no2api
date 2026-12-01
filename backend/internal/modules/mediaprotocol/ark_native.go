package mediaprotocol

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

const arkNativeMaxContentItems = 16

// Text parameter commands such as "--dur 10" override the priced top-level
// duration/resolution on Ark. The gateway must send exactly what it priced.
var arkNativeTextCommand = regexp.MustCompile(`(?i)(^|\s)--(dur|duration|rs|resolution|frames|fps)\b`)

// arkNativeVideoFields are native Ark task fields that do not change the
// gateway's per-second/resolution price or the task lifecycle. Fields such as
// callback_url, service_tier or execution_expires_after would let a task be
// delivered or outlive its hold without an owner status read, so they stay
// rejected.
var arkNativeVideoFields = map[string]string{
	"ratio":             "string",
	"seed":              "number",
	"camera_fixed":      "bool",
	"watermark":         "bool",
	"generate_audio":    "bool",
	"return_last_frame": "bool",
}

var arkNativeContentRoles = map[string]map[string]struct{}{
	"image_url": {"": {}, "first_frame": {}, "last_frame": {}, "reference_image": {}},
	"video_url": {"reference_video": {}},
	"audio_url": {"reference_audio": {}},
}

// ArkNativeVideoPrompt validates native Ark content and returns its joined
// text prompt for moderation and routing.
func ArkNativeVideoPrompt(content any) (string, error) {
	items, ok := content.([]any)
	if !ok || len(items) == 0 {
		return "", unsupported("content must be a non-empty array")
	}
	if len(items) > arkNativeMaxContentItems {
		return "", unsupported(fmt.Sprintf("content accepts at most %d items", arkNativeMaxContentItems))
	}
	var texts []string
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			return "", unsupported("content items must be objects")
		}
		kind, _ := item["type"].(string)
		role, _ := item["role"].(string)
		if value, exists := item["role"]; exists {
			if _, isString := value.(string); !isString {
				return "", unsupported("content role must be a string")
			}
		}
		switch kind {
		case "text":
			text, _ := item["text"].(string)
			if strings.TrimSpace(text) == "" || role != "" {
				return "", unsupported("text content requires non-empty text")
			}
			if arkNativeTextCommand.MatchString(text) {
				return "", unsupported("duration and resolution text commands; use the top-level fields")
			}
			texts = append(texts, text)
		case "image_url", "video_url", "audio_url":
			if _, allowed := arkNativeContentRoles[kind][role]; !allowed {
				return "", unsupported(kind + " role")
			}
			media, _ := item[kind].(map[string]any)
			ref, _ := media["url"].(string)
			if kind == "image_url" {
				if _, err := appendImageRefs(nil, ref); err != nil {
					return "", err
				}
			} else if !validArtifactURL(strings.TrimSpace(ref)) {
				return "", unsupported(kind + " requires an HTTPS URL")
			}
		default:
			return "", unsupported("content type " + kind)
		}
		for field := range item {
			switch field {
			case "type", "role", kind:
			default:
				return "", unsupported("content field " + field)
			}
		}
	}
	if len(texts) == 0 {
		return "", unsupported("content requires a text prompt")
	}
	return strings.Join(texts, "\n"), nil
}

// ValidateArkNativeVideoTask checks a native Ark create body before
// admission and returns the text prompt that admission must moderate.
func ValidateArkNativeVideoTask(fields map[string]any) (string, error) {
	model, _ := fields["model"].(string)
	if strings.TrimSpace(model) == "" {
		return "", unsupported("model is required")
	}
	prompt, err := ArkNativeVideoPrompt(fields["content"])
	if err != nil {
		return "", err
	}
	for field, value := range fields {
		switch field {
		case "model", "content":
			continue
		case "duration":
			if !arkNativeValueKind(value, "number") {
				return "", unsupported("duration must be an integer")
			}
			continue
		case "resolution":
			if !arkNativeValueKind(value, "string") {
				return "", unsupported("resolution must be a string")
			}
			continue
		}
		kind, ok := arkNativeVideoFields[field]
		if !ok || !arkNativeValueKind(value, kind) {
			return "", unsupported(field)
		}
	}
	return prompt, nil
}

// encodeNativeVideo keeps a native Ark task body: the gateway supplies the
// mapped model and priced duration/resolution, and every other field must be
// one whose semantics do not affect billing or task ownership. The gateway
// prompt must equal the content text so admission moderated what is sent.
func encodeNativeVideo(fields map[string]any) ([]byte, error) {
	prompt, _ := fields["prompt"].(string)
	rest := make(map[string]any, len(fields))
	for field, value := range fields {
		if field != "prompt" {
			rest[field] = value
		}
	}
	nativePrompt, err := ValidateArkNativeVideoTask(rest)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(prompt) != strings.TrimSpace(nativePrompt) {
		return nil, unsupported("prompt must match the native content text")
	}
	return json.Marshal(rest)
}

func arkNativeValueKind(value any, kind string) bool {
	switch kind {
	case "string":
		_, ok := value.(string)
		return ok
	case "bool":
		_, ok := value.(bool)
		return ok
	case "number":
		switch value.(type) {
		case float64, int, int64, json.Number:
			return true
		}
	}
	return false
}
