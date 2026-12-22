package mediaprotocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
	"github.com/tidwall/gjson"
)

// ThirdPartyVideo is the account protocol for asynchronous /v1/videos APIs.
const ThirdPartyVideo = "third_party_video"
const ThirdPartyVideoMaxSeconds = 30

var videoReferenceFields = [][]string{
	{"reference_image_urls", "images", "image", "reference_images", "image_urls", "first_frame"},
	{"reference_videos", "videos", "video", "video_urls"},
	{"reference_audios", "audios", "audio", "audio_urls"},
}

type thirdPartyVideo struct{}

func (thirdPartyVideo) Name() string { return ThirdPartyVideo }

func (thirdPartyVideo) URL(base string, op Operation, id string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return "", errors.New("invalid video provider base URL")
	}
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/v1") + "/v1/videos"
	u.RawPath = ""
	switch {
	case op == VideoGenerate:
	case op.IsVideoLookupRequest() && validTaskID(id):
		// This protocol has no content endpoint. Fetch the current signed
		// artifact URL from the owner's task, including on range requests.
		u.Path += "/" + id
	default:
		return "", unsupported("this video provider only supports video generation and retrieval")
	}
	return u.String(), nil
}

func (thirdPartyVideo) DecodeImages([]byte, string) ([]byte, error) {
	return nil, unsupported("image generation")
}

// ThirdPartyVideoRules are constraints encoded in the mapped upstream model.
// A channel prefix or a word containing "gz"/"15s" must not change pricing.
type ThirdPartyVideoRules struct {
	// SeedanceModel names a built-in price table. It never selects a driver.
	SeedanceModel    string
	HasDurationToken bool
	MinSeconds       int
	MaxSeconds       int
	Fixed            bool
	MinImages        int
	NoVideo          bool
	Resolution       string
}

func ParseThirdPartyVideoRules(model string) ThirdPartyVideoRules {
	return ThirdPartyVideoModelRules(model, model)
}

// ThirdPartyVideoModelRules keeps the provider's wire constraints on the
// mapped ID. A recognized target takes precedence over the public price name.
func ThirdPartyVideoModelRules(public, model string) ThirdPartyVideoRules {
	rules := ThirdPartyVideoRules{SeedanceModel: ThirdPartySeedancePriceModel(public, model)}
	lower := strings.ToLower(model)
	if last := strings.LastIndexByte(lower, '/'); last != -1 {
		lower = lower[last+1:]
	}
	for _, part := range strings.FieldsFunc(lower, func(r rune) bool {
		return r == '-' || unicode.IsSpace(r)
	}) {
		switch part {
		case "gz":
			rules.Fixed = true
		case "nv":
			rules.NoVideo = true
		case "480p", "720p", "1080p":
			rules.Resolution = part
		default:
			if n, ok := positiveToken(part, "s"); ok {
				rules.MaxSeconds = n
			} else if n, ok := positiveToken(part, "img"); ok {
				rules.MinImages = n
			}
		}
	}
	rules.Fixed = rules.Fixed && rules.MaxSeconds > 0
	rules.HasDurationToken = rules.MaxSeconds > 0
	rules.MinSeconds = 1
	limit := ThirdPartyVideoMaxSeconds
	switch {
	case SeedanceVersion(strings.TrimSpace(model)) != "":
		rules.MinSeconds, limit = 4, SeedanceMaxSeconds(strings.TrimSpace(model))
	case strings.Contains(lower, "seedance"):
		rules.MinSeconds = 4
		if !strings.Contains(lower, "seedance2.5") && !strings.Contains(lower, "seedance-2.5") && !strings.Contains(lower, "seedance-2-5") {
			limit = 15
		}
	case strings.Contains(lower, "hailuo"):
		rules.MinSeconds, limit = 5, 15
	}
	if !rules.HasDurationToken {
		rules.MaxSeconds = limit
	} else if !rules.Fixed {
		rules.MaxSeconds = min(rules.MaxSeconds, limit)
	} else {
		rules.MinSeconds = rules.MaxSeconds
	}
	return rules
}

// Only an exact known release may supply a default rate. A channel name or
// free-form provider suffix containing "seedance" is not a price identifier.
func ThirdPartySeedancePriceModel(public, mapped string) string {
	for _, id := range []string{mapped, public} {
		id = strings.TrimSpace(id)
		if SeedanceVersion(id) != "" {
			return id
		}
	}
	return ""
}

func positiveToken(token, suffix string) (int, bool) {
	digits, ok := strings.CutSuffix(token, suffix)
	if !ok || digits == "" {
		return 0, false
	}
	n, err := strconv.ParseUint(digits, 10, 31)
	return int(n), err == nil && n > 0
}

func (thirdPartyVideo) Encode(op Operation, fields map[string]any) ([]byte, error) {
	if op != VideoGenerate {
		return nil, unsupported(string(op))
	}
	model, _ := fields["model"].(string)
	prompt, _ := fields["prompt"].(string)
	if strings.TrimSpace(model) == "" || strings.TrimSpace(prompt) == "" {
		return nil, unsupported("prompt and model are required")
	}
	for name := range fields {
		switch name {
		case "model", "prompt", "aspect_ratio", "resolution", "duration", "size", "quality",
			"images", "image", "reference_images", "reference_image_urls", "image_urls", "first_frame",
			"videos", "video", "video_urls", "reference_videos", "audios", "audio", "audio_urls", "reference_audios",
			"client_request_id":
		case "stream":
			if _, ok := fields[name].(bool); !ok {
				return nil, unsupported("stream must be a boolean")
			}
		default:
			return nil, unsupported(name)
		}
	}

	rules := ParseThirdPartyVideoRules(model)
	duration, err := strconv.Atoi(fmt.Sprint(fields["duration"]))
	if err != nil || duration <= 0 {
		return nil, unsupported("duration must be a positive integer")
	}
	if rules.Fixed && duration != rules.MaxSeconds {
		return nil, unsupported(fmt.Sprintf("this model requires a duration of %d seconds", rules.MaxSeconds))
	}
	if _, _, err := rules.Settings(duration, ""); err != nil {
		return nil, err
	}
	out := map[string]any{"model": model, "prompt": prompt, "seconds": strconv.Itoa(duration)}
	if rules.HasDurationToken {
		out["seconds"], out["mySeconds"] = "1", strconv.Itoa(duration)
	}
	if err := encodeThirdPartyVideoSize(out, fields, rules); err != nil {
		return nil, err
	}
	if quality := fields["quality"]; quality != nil {
		switch quality {
		case "low", "medium", "high":
			out["quality"] = quality
		default:
			return nil, unsupported("quality")
		}
	}
	if id := fields["client_request_id"]; id != nil {
		value, ok := id.(string)
		if !ok || utf8.RuneCountInString(strings.TrimSpace(value)) > 191 {
			return nil, unsupported("client_request_id must be a string of at most 191 characters")
		}
		out["client_request_id"] = strings.TrimSpace(value)
	}
	for _, aliases := range videoReferenceFields {
		refs, err := thirdPartyVideoReferences(fields, aliases)
		if err != nil {
			return nil, err
		}
		if aliases[0] == "reference_image_urls" && len(refs) < rules.MinImages {
			return nil, unsupported(fmt.Sprintf("this model requires at least %d reference images", rules.MinImages))
		}
		if aliases[0] == "reference_videos" && rules.NoVideo && len(refs) != 0 {
			return nil, unsupported("this model does not accept reference videos")
		}
		if len(refs) > 0 {
			out[aliases[0]] = refs
		}
	}
	return json.Marshal(out)
}

// The provider takes a pixel size or a tier in the model name. Do not forward
// the gateway's resolution field or let size override the priced tier.
func encodeThirdPartyVideoSize(out, fields map[string]any, rules ThirdPartyVideoRules) error {
	aspect := "16:9"
	if raw, exists := fields["aspect_ratio"]; exists {
		aspect, _ = raw.(string)
		aspect = strings.TrimSpace(aspect)
	}
	width, height, ok := positivePair(aspect, ":")
	if !ok {
		return unsupported("aspect_ratio must be a pair of positive integers")
	}
	out["aspect_ratio"] = aspect
	tier, _ := fields["resolution"].(string)
	if rules.Resolution != "" && tier != rules.Resolution {
		return unsupported("resolution must match the model's " + rules.Resolution + " tier")
	}
	if fields["size"] != nil {
		size, _ := fields["size"].(string)
		w, h, valid := positivePair(size, "x")
		if !valid || strconv.Itoa(min(w, h))+"p" != tier || max(w, h) > 3*min(w, h) || w*height != h*width {
			return unsupported("size must match resolution and aspect_ratio")
		}
		out["size"] = size
	} else if rules.Resolution == "" && tier != "" && tier != "480p" {
		short, ok := positiveToken(tier, "p")
		if !ok || (tier != "720p" && tier != "1080p") || max(width, height) > 3*min(width, height) || short*max(width, height)%min(width, height) != 0 {
			return unsupported("unsupported resolution and aspect_ratio combination")
		}
		out["size"] = fmt.Sprintf("%dx%d", short*width/min(width, height), short*height/min(width, height))
	}
	return nil
}

func positivePair(value, sep string) (int, int, bool) {
	left, right, ok := strings.Cut(value, sep)
	w, errW := strconv.ParseUint(left, 10, 16)
	h, errH := strconv.ParseUint(right, 10, 16)
	return int(w), int(h), ok && errW == nil && errH == nil && w > 0 && h > 0
}

func thirdPartyVideoReferences(fields map[string]any, aliases []string) ([]string, error) {
	var refs []string
	for _, key := range aliases {
		if fields[key] == nil {
			continue
		}
		values, ok := fields[key].([]any)
		if !ok {
			values = []any{fields[key]}
		}
		for _, value := range values {
			raw, _ := value.(string)
			if obj, ok := value.(map[string]any); ok {
				raw, _ = obj["url"].(string)
			}
			ref, err := urlvalidator.ValidatePublicHTTPURL(raw, true)
			if err != nil || strings.ContainsAny(ref, "#\\") {
				return nil, unsupported(key + " requires public HTTP(S) URLs")
			}
			refs = append(refs, ref)
		}
	}
	return refs, nil
}

func (thirdPartyVideo) DecodeTask(op Operation, body []byte, expectedID string) (Task, error) {
	if op != VideoGenerate && !op.IsVideoLookupRequest() {
		return Task{}, unsupported(string(op))
	}
	root := gjson.ParseBytes(body)
	if !gjson.ValidBytes(body) || !root.IsObject() {
		return Task{}, errors.New("invalid video task response")
	}
	if kind := root.Get("task_type").String(); kind != "" && kind != "video" {
		return Task{}, errors.New("unexpected media task type")
	}
	id := strings.TrimSpace(root.Get("id").String())
	if id == "" {
		id = strings.TrimSpace(root.Get("task_id").String())
	}
	if id == "" && op.IsVideoLookupRequest() {
		id = expectedID
	}
	if !validTaskID(id) || (expectedID != "" && id != expectedID) {
		return Task{}, errors.New("invalid video task ID")
	}
	task := Task{ID: id, Status: "queued", CreatedAt: root.Get("created_at").Int()}
	if op == VideoGenerate {
		// A submission is only an acknowledgement, even if the provider
		// unexpectedly includes a URL or a terminal status.
		return task, nil
	}
	task.Status = "in_progress"
	task.Progress = int(min(max(root.Get("progress").Int(), 0), 99))
	if seconds, err := strconv.Atoi(root.Get("mySeconds").String()); err == nil && seconds > 0 && seconds <= ThirdPartyVideoMaxSeconds {
		task.Seconds = seconds
	} else if seconds, err := strconv.Atoi(root.Get("seconds").String()); err == nil && seconds > 1 && seconds <= ThirdPartyVideoMaxSeconds {
		task.Seconds = seconds
	}
	// "1" alone can be the placeholder on -Ns models. Omit it so billing
	// falls back to the duration on the original hold.
	switch strings.ToLower(strings.TrimSpace(root.Get("status").String())) {
	case "queued":
		task.Status = "queued"
	case "completed", "succeeded":
		for _, path := range []string{"video_url", "url", "result_url", "metadata.url"} {
			if raw := strings.TrimSpace(root.Get(path).Str); raw != "" {
				task.Artifact, task.Status, task.Progress = raw, "completed", 100
				if usage := root.Get("usage.completion_tokens"); usage.Type == gjson.Number {
					if tokens, err := strconv.ParseInt(usage.Raw, 10, 32); err == nil && tokens > 0 {
						task.CompletionTokens = int(tokens)
					}
				}
				break
			}
		}
	case "failed", "error", "cancelled", "canceled":
		task.Status = "failed"
		task.Error = "Video generation failed"
	}
	return task, nil
}
