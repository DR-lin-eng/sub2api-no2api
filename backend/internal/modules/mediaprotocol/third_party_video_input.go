package mediaprotocol

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// NormalizeVideoInput translates the JSON /v1/videos vocabulary before the
// gateway checks reference counts, moderation and the price of the request.
// Only a selected account can resolve constraints in a private model name.
func NormalizeVideoInput(body []byte) ([]byte, error) {
	normalized, _, err := NormalizeVideosClientInput(body)
	return normalized, err
}

// NormalizeVideosClientInput keeps first-frame intent alongside the canonical
// image array. Read both from the same decoded object before collapsing aliases.
func NormalizeVideosClientInput(body []byte) ([]byte, bool, error) {
	if len(body) > 2<<20 {
		return nil, false, unsupported("video JSON exceeds 2 MiB, supply public media URLs")
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, false, unsupported("expected a JSON video request")
	}
	if model, ok := fields["model"]; ok && gjson.GetBytes(body, "model").Str != model {
		return nil, false, unsupported("conflicting video model identifiers")
	}
	firstFrame := fields["first_frame"] != nil
	normalized, err := normalizeVideoFields(fields)
	return normalized, firstFrame, err
}

func normalizeVideoFields(fields map[string]any) ([]byte, error) {
	for _, aliases := range videoReferenceFields {
		refs, err := thirdPartyVideoReferences(fields, aliases)
		if err != nil {
			return nil, err
		}
		for _, key := range aliases {
			delete(fields, key)
		}
		if len(refs) > 0 {
			fields[aliases[1]] = refs
		}
	}
	if fields["seconds"] != nil || fields["mySeconds"] != nil {
		if fields["duration"] != nil {
			return nil, unsupported("use duration or seconds, not both")
		}
		value := fields["seconds"]
		if fields["mySeconds"] != nil {
			if fmt.Sprint(value) != "1" {
				return nil, unsupported("mySeconds requires seconds=1")
			}
			value = fields["mySeconds"]
		}
		fields["duration"] = value
	}
	delete(fields, "seconds")
	delete(fields, "mySeconds")
	if raw, ok := fields["duration"]; ok {
		duration, err := strconv.Atoi(fmt.Sprint(raw))
		if err != nil || duration < 1 || duration > ThirdPartyVideoMaxSeconds {
			return nil, unsupported(fmt.Sprintf("duration must be an integer between 1 and %d seconds", ThirdPartyVideoMaxSeconds))
		}
		fields["duration"] = duration
	}
	if size, ok := fields["size"].(string); ok && size != "" {
		w, h, ok := positivePair(size, "x")
		if !ok {
			return nil, unsupported("size must be expressed as width x height")
		}
		if fields["resolution"] == nil {
			fields["resolution"] = strconv.Itoa(min(w, h)) + "p"
		}
		if fields["aspect_ratio"] == nil {
			a, b := w, h
			for b != 0 {
				a, b = b, a%b
			}
			fields["aspect_ratio"] = fmt.Sprintf("%d:%d", w/a, h/a)
		}
	}
	return json.Marshal(fields)
}

// Settings resolves the effective duration and tier both for Media Studio
// estimates and after account selection, before reserving any balance.
func (rules ThirdPartyVideoRules) Settings(seconds int, tier string) (int, string, error) {
	if seconds == 0 {
		seconds = max(rules.MinSeconds, min(8, rules.MaxSeconds))
	}
	if rules.Fixed {
		seconds = rules.MaxSeconds
	}
	if seconds < rules.MinSeconds || seconds > rules.MaxSeconds || seconds > ThirdPartyVideoMaxSeconds {
		return 0, "", unsupported(fmt.Sprintf("duration must be between %d and %d seconds", rules.MinSeconds, rules.MaxSeconds))
	}
	if tier == "" {
		tier = rules.Resolution
		if tier == "" && rules.SeedanceModel != "" {
			tier = "720p"
		}
		if tier == "" {
			tier = "480p"
		}
	}
	resolution, valid := ClassifyVideoResolution(tier)
	if !valid || (rules.Resolution != "" && resolution != rules.Resolution) {
		return 0, "", unsupported("resolution must match the model's supported billing tier")
	}
	return seconds, resolution, nil
}

// PricedVideoInput adjusts only the two priceable fields on a normalized
// request. The public model stays intact until the gateway applies its mapping.
func PricedVideoInput(body []byte, model string) ([]byte, error) {
	return ThirdPartyVideoModelRules(gjson.GetBytes(body, "model").Str, model).PricedInput(body)
}

func (rules ThirdPartyVideoRules) CanExtendDuration() bool {
	return rules.SeedanceModel == "" && !rules.HasDurationToken && rules.MaxSeconds == 30 && rules.MinSeconds == 1
}

func (rules ThirdPartyVideoRules) PricedInput(body []byte) ([]byte, error) {
	root := gjson.ParseBytes(body)
	if !root.IsObject() || strings.TrimSpace(root.Get("model").Str) == "" {
		return nil, unsupported("model is required")
	}
	raw := root.Get("resolution")
	if raw.Exists() && strings.TrimSpace(raw.String()) == "" {
		return nil, unsupported("invalid video resolution")
	}
	if err := rules.validateNormalizedReferences(root); err != nil {
		return nil, err
	}
	duration, resolution, err := rules.Settings(int(root.Get("duration").Int()), raw.String())
	if err != nil {
		return nil, err
	}
	priced, err := sjson.SetBytes(body, "duration", duration)
	if err != nil {
		return nil, err
	}
	return sjson.SetBytes(priced, "resolution", resolution)
}

// ClassifyVideoResolution normalizes legacy media tier aliases shared by gateway pricing and the video adapter.
func ClassifyVideoResolution(resolution string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(resolution)) {
	case "480", "480p", "sd":
		return "480p", true
	case "720", "720p", "hd":
		return "720p", true
	case "1080", "1080p", "full_hd", "full-hd", "fhd":
		return "1080p", true
	default:
		return "", false
	}
}
