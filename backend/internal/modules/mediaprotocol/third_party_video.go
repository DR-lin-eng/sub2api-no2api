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
const (
	ThirdPartyVideoMaxSeconds = 45
	MaxVideoImages            = 50
	MaxVideoClips             = 10
	MaxVideoAudio             = 10
	MaxVideoReferences        = MaxVideoImages + MaxVideoClips + MaxVideoAudio
	MaxVideoPromptChars       = 18000
)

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
	VideoReferenceLimits
}

func ParseThirdPartyVideoRules(model string) ThirdPartyVideoRules {
	return ThirdPartyVideoModelRules(model, model)
}

// ThirdPartyVideoModelRules keeps the provider's wire constraints on the
// mapped ID. A recognized target takes precedence over the public price name.
func ThirdPartyVideoModelRules(public, model string) ThirdPartyVideoRules {
	lower := strings.ToLower(strings.TrimSpace(model))
	lower = lower[strings.LastIndexByte(lower, '/')+1:]
	rules := ThirdPartyVideoRules{
		SeedanceModel: ThirdPartySeedancePriceModel(public, model),
		VideoReferenceLimits: VideoReferenceLimits{
			MaxImages: MaxVideoImages, MaxVideos: MaxVideoClips, MaxAudios: MaxVideoAudio,
			MaxReferences: MaxVideoReferences, MaxPromptChars: MaxVideoPromptChars,
		},
		MinSeconds: 1, MaxSeconds: 30,
	}
	rules.applyVideoProfile(lower)

	var seconds int
	for _, part := range strings.FieldsFunc(lower, func(r rune) bool { return r == '-' || r == '_' || unicode.IsSpace(r) }) {
		switch part {
		case "gz":
			rules.Fixed = true
		case "nv":
			rules.MaxVideos = 0
		case "480p", "720p", "1080p":
			rules.Resolution = part
		default:
			if n, ok := positiveToken(part, "s"); ok {
				seconds = n
			} else if n, ok := positiveToken(part, "img"); ok {
				rules.MinImages = n
			}
		}
	}
	rules.HasDurationToken = seconds > 0
	rules.Fixed = rules.Fixed && rules.HasDurationToken
	if rules.HasDurationToken {
		rules.MaxSeconds = min(rules.MaxSeconds, seconds)
		if rules.Fixed {
			// A fixed duration outside the supported range leaves no valid
			// interval. Never silently price such a model at a shorter length.
			rules.MinSeconds = max(rules.MinSeconds, seconds)
		}
	}
	rules.NoVideo = rules.MaxVideos == 0
	rules.MaxReferences = min(rules.MaxReferences, rules.MaxImages+rules.MaxVideos+rules.MaxAudios)
	return rules
}

// Known releases and validated provider aliases share the built-in price
// matrix. Unknown versions and modifiers remain unpriced. The mapped model
// takes precedence over the public request name without changing transport.
func ThirdPartySeedancePriceModel(public, mapped string) string {
	for _, id := range []string{mapped, public} {
		id = strings.ToLower(strings.TrimSpace(id))
		if SeedanceVersion(id) != "" {
			return id
		}
		if canonical := thirdPartySeedanceAlias(id); canonical != "" {
			return canonical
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
	return encodeThirdPartyVideo(op, fields, false)
}

func EncodeLongVideo(fields map[string]any) ([]byte, error) {
	return encodeThirdPartyVideo(VideoGenerate, fields, true)
}

func encodeThirdPartyVideo(op Operation, fields map[string]any, extended bool) ([]byte, error) {
	if op != VideoGenerate {
		return nil, unsupported(string(op))
	}
	model, _ := fields["model"].(string)
	prompt, _ := fields["prompt"].(string)
	if strings.TrimSpace(model) == "" || strings.TrimSpace(prompt) == "" {
		return nil, unsupported("prompt and model are required")
	}
	rules := ParseThirdPartyVideoRules(model)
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

	duration, err := strconv.Atoi(fmt.Sprint(fields["duration"]))
	if err != nil || duration <= 0 {
		return nil, unsupported("duration must be a positive integer")
	}
	if rules.Fixed && duration != rules.MaxSeconds {
		return nil, unsupported(fmt.Sprintf("this model requires a duration of %d seconds", rules.MaxSeconds))
	}
	if extended && duration > 30 && rules.CanExtendDuration() {
		// Admission checked the channel's explicit duration range. The
		// encoder only verifies the transport's absolute upper bound.
		rules.MaxSeconds = ThirdPartyVideoMaxSeconds
	}
	if _, _, err := rules.Settings(duration, ""); err != nil {
		return nil, err
	}
	out := map[string]any{"model": model, "prompt": prompt, "seconds": strconv.Itoa(duration)}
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
	var counts [3]int
	for i, aliases := range videoReferenceFields {
		refs, err := thirdPartyVideoReferences(fields, aliases)
		if err != nil {
			return nil, err
		}
		counts[i] = len(refs)
		if len(refs) > 0 {
			out[aliases[0]] = refs
		}
	}
	if err := rules.checkReferences(utf8.RuneCountInString(prompt), counts); err != nil {
		return nil, err
	}
	return json.Marshal(out)
}

// The documented provider contract requires a resolution tier on every
// submission. Client pixel sizes are validated against that priced tier and
// aspect ratio, then omitted from the upstream request.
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
	rawTier, _ := fields["resolution"].(string)
	if strings.TrimSpace(rawTier) == "" {
		rawTier = rules.Resolution
		if rawTier == "" {
			rawTier = "480p"
			if rules.SeedanceModel != "" {
				rawTier = "720p"
			}
		}
	}
	tier, valid := ClassifyVideoResolution(rawTier)
	if !valid || (rules.Resolution != "" && tier != rules.Resolution) {
		return unsupported("resolution must match the model's supported billing tier")
	}
	if fields["size"] != nil {
		size, _ := fields["size"].(string)
		w, h, valid := positivePair(size, "x")
		if !valid || strconv.Itoa(min(w, h))+"p" != tier || max(w, h) > 3*min(w, h) || w*height != h*width {
			return unsupported("size must match resolution and aspect_ratio")
		}
	}
	out["resolution"] = tier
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
		rawValue := fields[key]
		if typed, ok := rawValue.([]string); ok {
			if len(typed) > MaxVideoImages {
				return nil, unsupported("too many references")
			}
			values := make([]any, len(typed))
			for i, v := range typed {
				values[i] = v
			}
			rawValue = values
		}
		values, ok := rawValue.([]any)
		if !ok {
			values = []any{rawValue}
		}
		if len(values) > MaxVideoImages-len(refs) {
			return nil, unsupported("too many " + aliases[0])
		}
		for _, value := range values {
			raw, _ := value.(string)
			if obj, ok := value.(map[string]any); ok {
				raw, _ = obj["url"].(string)
			}
			if len(raw) > 16384 {
				return nil, unsupported(key + " URL is too long")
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
