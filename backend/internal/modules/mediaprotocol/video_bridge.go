package mediaprotocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// The Videos API treats a submission as an acknowledgement only. Never
// publish an artifact or a provider's error detail from an Ark receipt.
func (d arkVideos) DecodeTask(op Operation, body []byte, expectedID string) (Task, error) {
	if op == VideoGenerate {
		var receipt struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(body, &receipt) != nil || !validTaskID(receipt.ID) {
			return Task{}, errors.New("invalid Ark video receipt")
		}
		return Task{ID: receipt.ID, Status: "queued"}, nil
	}
	task, err := d.ark.DecodeTask(op, body, expectedID)
	if task.Status == "failed" {
		task.Error = "Video generation failed"
	}
	return task, err
}

// ArkToVideoInput converts an already-normalized Ark request into the same
// public input used by /v1/videos. Keep the public model for policy and pricing.
// The selected account's model constrains reference counts and fixed duration.
func ArkToVideoInput(body []byte, mappedModel string) ([]byte, error) {
	if len(body) > 2<<20 {
		return nil, unsupported("third-party video requires up to 2 MiB of JSON and public media URLs")
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, unsupported("expected a normalized Ark task")
	}
	prompt, _ := fields["prompt"].(string)
	delete(fields, "prompt")
	text, err := validateArkVideoTask(fields, mappedModel)
	if err != nil {
		return nil, err
	}
	if prompt != text {
		return nil, unsupported("prompt must match the native content text")
	}

	// Do not silently drop native controls or change a caller's explicit
	// duration to a fixed-length provider variant.
	for key, value := range fields {
		switch key {
		case "model", "content", "resolution":
		case "duration":
			seconds, _ := arkInteger(value)
			rules := ParseThirdPartyVideoRules(mappedModel)
			if seconds <= 0 || (rules.Fixed && seconds != int64(rules.MaxSeconds)) {
				return nil, unsupported("duration cannot be represented by this third-party model")
			}
		case "ratio":
			ratio, _ := value.(string)
			if _, _, ok := positivePair(ratio, ":"); !ok {
				return nil, unsupported("ratio must be a numeric aspect ratio for third-party video")
			}
		default:
			return nil, unsupported(key + " is not supported by third-party video")
		}
	}

	refs := make(map[string][]any, 3)
	// validateArkVideoTask has checked the structure, role combinations
	// and bounds. normalizeVideoFields below also enforces public URLs.
	items, _ := fields["content"].([]any)
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		kind, _ := item["type"].(string)
		if kind == "text" {
			continue
		}
		if item["role"] == "last_frame" {
			return nil, unsupported("last_frame has no third-party video equivalent")
		}
		key := strings.TrimSuffix(kind, "_url") + "s"
		refs[key] = append(refs[key], item[kind])
	}
	delete(fields, "content")
	fields["prompt"] = prompt
	if ratio, ok := fields["ratio"]; ok {
		fields["aspect_ratio"] = ratio
		delete(fields, "ratio")
	}
	for key, urls := range refs {
		fields[key] = urls
	}
	return normalizeVideoFields(fields)
}

// VideoInputToArk prepares normalized /v1/videos input for the existing
// Seedance encoder. Only first_frame requests opt into frame conditioning.
// Other image arrays denote reference images, even when there are only two.
func VideoInputToArk(body []byte, firstFrame bool) ([]byte, error) {
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, unsupported("expected a normalized video request")
	}
	for key := range fields {
		switch key {
		case "model", "prompt", "stream", "duration", "resolution", "aspect_ratio", "size", "images", "videos", "audios":
		default:
			return nil, unsupported(key + " is not supported by Ark video tasks")
		}
	}
	if raw, ok := fields["resolution"]; ok {
		resolution, valid := ClassifyVideoResolution(fmt.Sprint(raw))
		if !valid {
			return nil, unsupported("resolution must be a supported video tier")
		}
		fields["resolution"] = resolution
	}
	// size was expanded by NormalizeVideoInput. Check explicit dimensions
	// against both the billed tier and the ratio before removing the pixels.
	if err := encodeThirdPartyVideoSize(map[string]any{}, fields, ThirdPartyVideoRules{}); err != nil {
		return nil, err
	}
	delete(fields, "size")
	if fields["aspect_ratio"] == nil {
		fields["aspect_ratio"] = "16:9"
	}
	if firstFrame {
		images, _ := fields["images"].([]any)
		if len(images) != 1 || fields["videos"] != nil || fields["audios"] != nil {
			return nil, unsupported("first_frame must be a single image without other references")
		}
	} else if images, ok := fields["images"]; ok {
		fields["reference_images"] = images
		delete(fields, "images")
	}
	return json.Marshal(fields)
}
