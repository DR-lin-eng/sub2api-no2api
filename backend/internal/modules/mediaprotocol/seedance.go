package mediaprotocol

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

const (
	ArkProtocol       = "ark"
	volcengineArkHost = "ark.cn-beijing.volces.com"
	bytePlusArkHost   = "ark.ap-southeast.bytepluses.com"
	Seedance4K        = "4k"
)

var seedanceReleases = [...]struct{ version, date string }{
	{"2-6", "261215"},
	{"2-5", "260628"},
	{"2-5-flash", "261115"},
	{"2-0", "260128"},
	{"2-0-fast", "260128"},
	{"2-0-mini", "260615"},
}

// SeedanceModels is a local catalog for the two official inference endpoints.
// It is not evidence of entitlement. Custom endpoints need their own mapping.
func SeedanceModels(base string) []string {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.User != nil || u.Scheme != "https" {
		return nil
	}
	var prefix string
	switch strings.ToLower(u.Hostname()) {
	case volcengineArkHost:
		prefix = "doubao-seedance-"
	case bytePlusArkHost:
		prefix = "dreamina-seedance-"
	default:
		return nil
	}
	models := make([]string, 0, len(seedanceReleases))
	for _, release := range seedanceReleases {
		models = append(models, prefix+release.version+"-"+release.date)
	}
	return models
}

// SeedanceVersion uses an exact allowlist. An arbitrary endpoint ID, private
// alias or new release must never silently inherit a different model's price.
func SeedanceVersion(model string) string {
	for _, prefix := range []string{"doubao-seedance-", "dreamina-seedance-"} {
		if suffix, ok := strings.CutPrefix(model, prefix); ok {
			for _, release := range seedanceReleases {
				if suffix == release.version || suffix == release.version+"-"+release.date {
					return release.version
				}
			}
			break
		}
	}
	return ""
}

// SeedanceMaxSeconds is the documented limit for both generated duration and
// total input video duration. Unknown models have no automatic duration.
func SeedanceMaxSeconds(model string) int {
	switch SeedanceVersion(model) {
	case "2-6", "2-5", "2-5-flash":
		return 30
	case "2-0", "2-0-fast", "2-0-mini":
		return 15
	}
	return 0
}

func seedanceAdaptiveFrames(model string) bool {
	return SeedanceMaxSeconds(model) == 30
}

func SeedanceResolutions(model string) []string {
	switch SeedanceVersion(model) {
	case "2-6":
		return []string{"720p", "1080p", Seedance4K}
	case "2-5", "2-0":
		return []string{"480p", "720p", "1080p", Seedance4K}
	case "2-5-flash", "2-0-fast", "2-0-mini":
		return []string{"480p", "720p"}
	}
	return nil
}

func ValidateSeedanceSettings(model string, seconds int, resolution string) error {
	maxSeconds := SeedanceMaxSeconds(model)
	if maxSeconds == 0 {
		return nil
	}
	if seconds != -1 && (seconds < 4 || seconds > maxSeconds) {
		return unsupported(fmt.Sprintf("Seedance duration must be -1 or between 4 and %d seconds", maxSeconds))
	}
	tiers := SeedanceResolutions(model)
	if !slices.Contains(tiers, resolution) {
		return unsupported("this Seedance model supports " + strings.Join(tiers, ", "))
	}
	return nil
}

func validateSeedanceSettings(model string, fields map[string]any) error {
	seconds, supplied := arkInteger(fields["duration"])
	if !supplied {
		seconds = -1
	}
	tier, _ := fields["resolution"].(string)
	if tier == "" {
		tier = "720p"
	}
	return ValidateSeedanceSettings(model, int(seconds), tier)
}

// encodeSeedanceVideo maps the media studio and /v1/videos/generations
// fields to the native contract. Use the same allowlist as the SDK route,
// including the ban on prompt commands that override the priced duration.
func encodeSeedanceVideo(fields map[string]any) ([]byte, error) {
	model, _ := fields["model"].(string)
	prompt, _ := fields["prompt"].(string)
	out := map[string]any{"model": model}
	for key, value := range fields {
		switch key {
		case "model", "prompt", "image", "images", "reference_images", "videos", "audios":
			continue
		case "stream":
			if _, ok := value.(bool); !ok {
				return nil, unsupported("stream must be a boolean")
			}
		case "aspect_ratio":
			if _, duplicate := fields["ratio"]; duplicate {
				return nil, unsupported("use either ratio or aspect_ratio")
			}
			out["ratio"] = value
		default:
			out[key] = value
		}
	}
	content := []any{map[string]any{"type": "text", "text": prompt}}
	var images, videos, audios []string
	for _, key := range []string{"image", "images", "reference_images", "videos", "audios"} {
		value, ok := fields[key]
		if !ok {
			continue
		}
		target := &images
		switch key {
		case "videos":
			target = &videos
		case "audios":
			target = &audios
		}
		refs, err := seedanceReferences(value)
		if err != nil || len(content)+len(images)+len(videos)+len(audios)+len(refs) > arkNativeMaxContentItems {
			return nil, unsupported(key + " must contain a bounded list of media URLs")
		}
		*target = append(*target, refs...)
	}
	add := func(kind, role, ref string) {
		content = append(content, map[string]any{
			"type": kind, "role": role, kind: map[string]any{"url": strings.TrimSpace(ref)},
		})
	}
	_, explicitReferences := fields["reference_images"]
	frames := !explicitReferences && len(images) <= 2 && len(videos) == 0 && len(audios) == 0
	for i, ref := range images {
		role := "reference_image"
		if frames {
			role = []string{"first_frame", "last_frame"}[i]
		}
		add("image_url", role, ref)
	}
	for _, ref := range videos {
		add("video_url", "reference_video", ref)
	}
	for _, ref := range audios {
		// Browser FileReader reports MP3 as audio/mpeg and some WAV files
		// as audio/x-wav. Ark documents the format names mp3 and wav.
		if tail, ok := strings.CutPrefix(ref, "data:audio/mpeg;"); ok {
			ref = "data:audio/mp3;" + tail
		} else if tail, ok := strings.CutPrefix(ref, "data:audio/x-wav;"); ok {
			ref = "data:audio/wav;" + tail
		}
		add("audio_url", "reference_audio", ref)
	}
	out["content"] = content
	if _, err := validateArkVideoTask(out, model); err != nil {
		return nil, err
	}
	// Newer Seedance models require the aspect ratio of the first frame.
	// The studio always supplies its current aspect ratio, even for frames.
	if frames && len(images) != 0 && seedanceAdaptiveFrames(model) {
		out["ratio"] = "adaptive"
	}
	return json.Marshal(out)
}

func seedanceReferences(value any) ([]string, error) {
	switch refs := value.(type) {
	case string:
		return []string{refs}, nil
	case []string:
		return refs, nil
	case []any:
		if len(refs) > arkNativeMaxContentItems {
			return nil, unsupported("too many references")
		}
		out := make([]string, 0, len(refs))
		for _, ref := range refs {
			s, ok := ref.(string)
			if !ok {
				return nil, unsupported("reference URL")
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, unsupported("reference URL")
	}
}
