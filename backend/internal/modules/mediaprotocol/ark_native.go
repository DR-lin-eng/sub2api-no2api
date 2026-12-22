package mediaprotocol

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Seedance 2.5 and 2.6 allow up to 30 images, 10 videos and 10 audio clips.
const arkNativeMaxContentItems = 51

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
	"seed":              "seed",
	"camera_fixed":      "bool",
	"watermark":         "bool",
	"generate_audio":    "bool",
	"return_last_frame": "bool",
	"output_format":     "string",
}

var arkNativeContentRoles = map[string]map[string]struct{}{
	"image_url": {"": {}, "first_frame": {}, "last_frame": {}, "reference_image": {}},
	"video_url": {"reference_video": {}},
	"audio_url": {"reference_audio": {}},
}

// ArkNativeVideoPrompt validates native Ark content and returns its joined
// text prompt for moderation and routing.
func ArkNativeVideoPrompt(content any) (string, error) {
	return arkVideoPrompt(content, "")
}

func arkVideoPrompt(content any, model string) (string, error) {
	items, ok := content.([]any)
	if !ok || len(items) == 0 {
		return "", unsupported("content must be a non-empty array")
	}
	if len(items) > arkNativeMaxContentItems {
		return "", unsupported(fmt.Sprintf("content accepts at most %d items", arkNativeMaxContentItems))
	}
	var texts []string
	var first, last, images, videos, audios int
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
			if len(media) != 1 || ref == "" || ref != strings.TrimSpace(ref) {
				return "", unsupported(kind + " requires a url")
			}
			switch kind {
			case "image_url":
				if _, err := appendImageRefs(nil, ref); err != nil {
					return "", err
				}
				switch role {
				case "", "first_frame":
					first++
				case "last_frame":
					last++
				case "reference_image":
					images++
				}
			case "video_url":
				if !validArtifactURL(ref) {
					return "", unsupported("video_url requires an HTTPS URL")
				}
				videos++
			case "audio_url":
				if !validArtifactURL(ref) && !validArkInlineAudio(ref) {
					return "", unsupported("audio_url requires an HTTPS URL or base64 WAV/MP3 data")
				}
				audios++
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
	if first > 1 || last > first || (first != 0 && images+videos+audios != 0) {
		return "", unsupported("use a first frame with an optional last frame, or reference media")
	}
	maxImages, maxClips := 30, 10
	switch SeedanceVersion(model) {
	case "2-5-flash":
		maxImages, maxClips = 10, 5
	case "2-0", "2-0-fast", "2-0-mini":
		maxImages, maxClips = 9, 3
		if audios > 0 && videos+images == 0 {
			return "", unsupported("Seedance 2.0 audio requires a reference image or video")
		}
	}
	if images > maxImages || videos > maxClips || audios > maxClips {
		return "", unsupported("too many reference media items")
	}
	return strings.Join(texts, "\n"), nil
}

func validArkInlineAudio(ref string) bool {
	header, data, ok := strings.Cut(ref, ",")
	if !ok || data == "" || len(data) > base64.StdEncoding.EncodedLen(15<<20) {
		return false
	}
	switch header {
	case "data:audio/wav;base64", "data:audio/x-wav;base64", "data:audio/mp3;base64", "data:audio/mpeg;base64":
		n, err := io.Copy(io.Discard, base64.NewDecoder(base64.StdEncoding, strings.NewReader(data)))
		return err == nil && n > 0
	}
	return false
}

// ValidateArkNativeVideoTask checks a native Ark create body before
// admission and returns the text prompt that admission must moderate.
func ValidateArkNativeVideoTask(fields map[string]any) (string, error) {
	return validateArkVideoTask(fields, "")
}

// Before selection the request model may be a public alias. Only the encoder
// knows the provider release that determines reference limits.
func validateArkVideoTask(fields map[string]any, mappedModel string) (string, error) {
	model, _ := fields["model"].(string)
	if strings.TrimSpace(model) == "" {
		return "", unsupported("model is required")
	}
	prompt, err := arkVideoPrompt(fields["content"], mappedModel)
	if err != nil {
		return "", err
	}
	for field, value := range fields {
		switch field {
		case "model", "content":
			continue
		case "duration":
			if _, ok := arkInteger(value); !ok {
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
		if field == "output_format" && value != "mp4" && value != "mov" {
			return "", unsupported("output_format must be mp4 or mov")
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
	model, _ := rest["model"].(string)
	nativePrompt, err := validateArkVideoTask(rest, model)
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
	case "seed":
		seed, ok := arkInteger(value)
		return ok && seed >= -1 && seed <= 2147483647
	}
	return false
}

func arkInteger(value any) (int64, bool) {
	switch v := value.(type) {
	case int:
		return int64(v), true
	case int64:
		return v, true
	case float64:
		return int64(v), v == float64(int64(v))
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	}
	return 0, false
}
