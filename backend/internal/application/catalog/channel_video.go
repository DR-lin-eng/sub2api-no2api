package catalog

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

const VideoRulesKey = "video_model_rules"

// ChannelVideoRules contains only the fields safe to use for video
// admission and Studio. An internal note never enters the public limits.
type ChannelVideoRules struct {
	platforms map[string]map[string]map[string]any
}

func invalidChannelRule() error {
	return infraerrors.BadRequest("INVALID_CHANNEL_VIDEO_RULE", "Invalid video model rule. Check the exact model name, attachment limits, duration and note.")
}

// Parse the JSONB representation at channel write/cache refresh, not once
// for every model. Do not modify the administrator's input or cached channel.
func ParseChannelVideoRules(features map[string]any) (ChannelVideoRules, error) {
	var result ChannelVideoRules
	raw, exists := features[VideoRulesKey]
	if !exists {
		return result, nil
	}
	platforms, ok := raw.(map[string]any)
	if !ok {
		return result, invalidChannelRule()
	}
	result.platforms = make(map[string]map[string]map[string]any, len(platforms))
	total := 0
	for platform, rawModels := range platforms {
		models, ok := rawModels.(map[string]any)
		total += len(models)
		if !ok || !domain.IsConcretePlatform(platform) || total > modelcatalog.MaxModels {
			return ChannelVideoRules{}, invalidChannelRule()
		}
		entries := make(map[string]map[string]any, len(models))
		for model, rawRule := range models {
			key := strings.ToLower(model)
			if !modelcatalog.ValidMediaID(model) || entries[key] != nil {
				return ChannelVideoRules{}, invalidChannelRule()
			}
			rule, ok := rawRule.(map[string]any)
			if !ok {
				return ChannelVideoRules{}, invalidChannelRule()
			}
			var note string
			var show bool
			var rawLimits map[string]any
			for field, value := range rule {
				switch field {
				case "note":
					note, ok = value.(string)
					if !ok || utf8.RuneCountInString(note) > 1000 || strings.ContainsRune(note, 0) {
						return ChannelVideoRules{}, invalidChannelRule()
					}
				case "show_note":
					show, ok = value.(bool)
					if !ok {
						return ChannelVideoRules{}, invalidChannelRule()
					}
				case "limits":
					rawLimits, ok = value.(map[string]any)
					if !ok {
						return ChannelVideoRules{}, invalidChannelRule()
					}
				default:
					return ChannelVideoRules{}, invalidChannelRule()
				}
			}
			limits, err := normalizeChannelLimits(rawLimits)
			if err != nil {
				return ChannelVideoRules{}, invalidChannelRule()
			}
			if show && strings.TrimSpace(note) != "" {
				limits["note"] = strings.TrimSpace(note)
			}
			entries[key] = limits
		}
		result.platforms[platform] = entries
	}
	return result, nil
}

func normalizeChannelLimits(raw map[string]any) (map[string]any, error) {
	input := maps.Clone(raw)
	if input == nil {
		input = map[string]any{}
	}
	for _, v := range input {
		if v == nil {
			return nil, invalidChannelRule()
		}
	}
	for _, key := range []string{"resolutions", "aspect_ratios", "reference_source"} {
		delete(input, key)
	}
	if _, has := input["allow_upload"]; !has {
		input["allow_upload"] = true
	}
	out, err := normalizeVideoLimits(input, customModelMediaMaxFiles)
	if err != nil {
		return nil, err
	}
	if _, has := raw["allow_upload"]; !has {
		delete(out, "allow_upload")
	}
	for _, kind := range []string{"image", "video", "audio"} {
		if n, ok := mediaStudioLimitCount(out, "max_files", kind); ok && n > videoKindCap(kind) {
			return nil, invalidChannelRule()
		}
		if n, ok := mediaStudioLimitCount(out, "max_file_size_mb", kind); ok && n > maxInlineVideoFileMB {
			return nil, invalidChannelRule()
		}
	}
	if value, has := raw["reference_source"]; has {
		if value != "url" && value != "inline" {
			return nil, invalidChannelRule()
		}
		out["reference_source"] = value
	}
	for field, allowed := range map[string][]string{
		"resolutions":   {"480p", "720p", "1080p", "4k"},
		"aspect_ratios": {"16:9", "9:16", "1:1", "4:3", "3:4", "21:9", "9:21"},
	} {
		value, has := raw[field]
		if !has {
			continue
		}
		items, ok := value.([]any)
		if !ok || len(items) == 0 || len(items) > len(allowed) {
			return nil, invalidChannelRule()
		}
		var list []string
		for _, v := range items {
			item, ok := v.(string)
			if !ok || !slices.Contains(allowed, item) || slices.Contains(list, item) {
				return nil, invalidChannelRule()
			}
			list = append(list, item)
		}
		out[field] = list
	}
	if _, hi, ok := customModelMediaDurationRange(out); ok {
		if hi > mediaprotocol.ThirdPartyVideoMaxSeconds {
			return nil, invalidChannelRule()
		}
		if hi > 30 {
			out["extended_duration"] = true
		}
	}
	return out, nil
}

// Limits returns an independent copy of the exact public model rule. Dots,
// hyphens and whitespace within the model name distinguish provider variants.
func (r ChannelVideoRules) Limits(platform, model string) map[string]any {
	v := r.platforms[platform][strings.ToLower(strings.TrimSpace(model))]
	if len(v) == 0 {
		return nil
	}
	return cloneCustomModelJSONMap(v)
}

// IntersectVideoLimits never weakens a global restriction. Omitted fields
// inherit the other layer, including the explicit zero/empty-list cases.
func IntersectVideoLimits(base, channel map[string]any) map[string]any {
	if len(channel) == 0 {
		return base
	}
	if len(base) == 0 {
		return channel
	}
	out := maps.Clone(base)
	maps.Copy(out, channel)
	if base["allow_upload"] == false || channel["allow_upload"] == false {
		out["allow_upload"] = false
	}
	for _, field := range []string{"max_total_files", "max_total_file_size_mb", "max_prompt_chars"} {
		a, hasA := customModelJSONInt(base[field])
		if b, hasB := customModelJSONInt(channel[field]); hasA && hasB {
			out[field] = min(a, b)
		}
	}
	a, b, has := customModelMediaDurationRange(base)
	if c, d, ok := customModelMediaDurationRange(channel); ok && has {
		out["duration"] = map[string]int{"min": max(a, c), "max": min(b, d)}
	}
	for _, field := range []string{"max_files", "min_files", "max_file_size_mb"} {
		if base[field] == nil || channel[field] == nil {
			continue
		}
		merged := map[string]int{}
		for _, kind := range []string{"image", "video", "audio"} {
			left, l := mediaStudioLimitCount(base, field, kind)
			right, r := mediaStudioLimitCount(channel, field, kind)
			switch {
			case l && r && field == "min_files":
				merged[kind] = max(left, right)
			case l && r:
				merged[kind] = min(left, right)
			case l:
				merged[kind] = left
			case r:
				merged[kind] = right
			}
		}
		out[field] = merged
	}
	if base["file_types"] != nil && channel["file_types"] != nil {
		types := []string{}
		for _, kind := range []string{"image", "video", "audio"} {
			l, _ := mediaStudioLimitFileType(base, kind)
			r, _ := mediaStudioLimitFileType(channel, kind)
			if l && r {
				types = append(types, kind)
			}
		}
		out["file_types"] = types
	}
	return out
}

// Only an explicit channel setting may extend a generic third-party task
// beyond 30 seconds. Fixed provider tiers and native releases remain capped.
func ApplyVideoDuration(limits map[string]any, rules mediaprotocol.ThirdPartyVideoRules) mediaprotocol.ThirdPartyVideoRules {
	if limits["extended_duration"] == true && rules.CanExtendDuration() {
		if _, hi, ok := customModelMediaDurationRange(limits); ok && hi > 30 {
			rules.MaxSeconds = min(hi, mediaprotocol.ThirdPartyVideoMaxSeconds)
		}
	}
	return rules
}

// HasModel avoids loading composite account claims for unrelated public IDs
// and for rules that contain only private notes.
func (r ChannelVideoRules) HasModel(model string) bool {
	key := strings.ToLower(strings.TrimSpace(model))
	for _, models := range r.platforms {
		if len(models[key]) > 0 {
			return true
		}
	}
	return false
}
