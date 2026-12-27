package catalog

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
	"github.com/tidwall/gjson"
)

const maxInlineVideoFileMB = 20

var videoFormats = map[string][]string{
	"image": {"image/png", "image/jpeg", "image/webp", "image/gif", "image/avif"},
	"video": {"video/mp4", "video/webm", "video/quicktime", "video/ogg"},
	"audio": {"audio/mpeg", "audio/mp3", "audio/wav", "audio/x-wav", "audio/mp4", "audio/ogg", "audio/webm", "audio/aac", "audio/flac"},
}

func normalizeCustomModelMediaMIMETypes(value any) (map[string][]string, error) {
	if value == nil {
		return nil, nil
	}
	// Admin DTOs have JSON maps and runtime snapshots may hold typed slices.
	raw, err := json.Marshal(value)
	var items map[string][]string
	if err != nil || json.Unmarshal(raw, &items) != nil {
		return nil, domain.ErrCustomModelConfigInvalid
	}
	for kind, list := range items {
		if len(list) == 0 || len(list) > 32 {
			return nil, domain.ErrCustomModelConfigInvalid
		}
		normalized := make([]string, 0, len(list))
		for _, item := range list {
			item = strings.ToLower(strings.TrimSpace(item))
			if !slices.Contains(videoFormats[kind], item) {
				return nil, domain.ErrCustomModelConfigInvalid
			}
			if !slices.Contains(normalized, item) {
				normalized = append(normalized, item)
			}
		}
		items[kind] = normalized
	}
	return items, nil
}

func canonicalVideoMIME(value string) string {
	switch value {
	case "audio/mp3":
		return "audio/mpeg"
	case "audio/x-wav":
		return "audio/wav"
	}
	return value
}

func videoKindCap(kind string) int {
	switch kind {
	case "image":
		return mediaprotocol.MaxVideoImages
	case "video":
		return mediaprotocol.MaxVideoClips
	case "audio":
		return mediaprotocol.MaxVideoAudio
	}
	return 0
}

func videoLimitError(format string, args ...any) error {
	return infraerrors.BadRequest("CUSTOM_MODEL_MEDIA_LIMIT_EXCEEDED", fmt.Sprintf(format, args...))
}

// ValidateVideoRequest applies a public model's policy once per submitted
// request. The selected provider separately constrains the mapped release.
func (s *CustomModelConfigService) ValidateVideoRequest(ctx context.Context, model string, body []byte) error {
	limits, _, err := s.ResolveMediaLimits(ctx, model)
	if err != nil {
		return err
	}
	return ValidateVideoInput(limits, body, "application/json")
}

type videoInput struct {
	limits       map[string]any
	formats      map[string][]string
	counts       map[string]int
	total, bytes int
}

func (v *videoInput) cap(key string, maximum int) int {
	if n, ok := customModelJSONInt(v.limits[key]); ok {
		return min(n, maximum)
	}
	return maximum
}

func (v *videoInput) count(kind string) error {
	if allowed, ok := v.limits["allow_upload"].(bool); ok && !allowed {
		return videoLimitError("this model does not allow uploading reference files")
	}
	if allowed, declared := mediaStudioLimitFileType(v.limits, kind); declared && !allowed {
		return videoLimitError("this model does not accept %s files", kind)
	}
	limit := videoKindCap(kind)
	if n, ok := mediaStudioLimitCount(v.limits, "max_files", kind); ok {
		limit = min(limit, n)
	}
	v.counts[kind]++
	if v.counts[kind] > limit {
		return videoLimitError("this model allows at most %d %s file(s)", limit, kind)
	}
	v.total++
	if n := v.cap("max_total_files", mediaprotocol.MaxVideoReferences); v.total > n {
		return videoLimitError("this model allows at most %d reference files in total", n)
	}
	return nil
}

func (v *videoInput) format(kind, mediaType string) error {
	if !slices.Contains(videoFormats[kind], mediaType) {
		return videoLimitError("unsupported %s reference format", kind)
	}
	list, ok := v.formats[kind]
	if !ok {
		return nil
	}
	for _, allowed := range list {
		if canonicalVideoMIME(mediaType) == canonicalVideoMIME(allowed) {
			return nil
		}
	}
	return videoLimitError("this model does not accept %s references with media type %s", kind, mediaType)
}

func (v *videoInput) checkSize(kind string, size int) error {
	limit := maxInlineVideoFileMB
	if n, ok := mediaStudioLimitCount(v.limits, "max_file_size_mb", kind); ok {
		limit = min(n, limit)
	}
	if size > limit<<20 {
		return videoLimitError("this model allows %s references up to %d MB each", kind, limit)
	}
	v.bytes += size
	if n := v.cap("max_total_file_size_mb", customModelMediaMaxTotalMB); v.bytes > n<<20 {
		return videoLimitError("inline reference media exceeds %d MB in total", n)
	}
	return nil
}

func (v *videoInput) reference(kind, ref string) error {
	if err := v.count(kind); err != nil {
		return err
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return videoLimitError("empty %s reference", kind)
	}
	if len(ref) < 5 || !strings.EqualFold(ref[:5], "data:") {
		if len(ref) > 16384 {
			return videoLimitError("reference URL is too long")
		}
		if v.limits["reference_source"] == "inline" {
			return videoLimitError("this model accepts only inline reference files")
		}
		if v.limits["reference_source"] == "url" || v.limits["min_files"] != nil {
			if _, err := urlvalidator.ValidatePublicHTTPURL(ref, true); err != nil || strings.ContainsAny(ref, "#\\") {
				return videoLimitError("this model requires public HTTP(S) reference URLs")
			}
		}
		if typ := mediaprotocol.VideoReferenceMIME(ref, kind); typ != "" {
			return v.format(kind, typ)
		}
		return nil
	}
	if v.limits["reference_source"] == "url" {
		return videoLimitError("this model requires public HTTP(S) reference URLs")
	}
	if len(ref) > base64.StdEncoding.EncodedLen(maxInlineVideoFileMB<<20)+134 {
		return videoLimitError("inline media exceeds the single file limit")
	}
	header, data, ok := strings.Cut(ref[5:], ",")
	if !ok || len(header) > 128 || len(data) == 0 || len(data)%4 != 0 || strings.ContainsAny(data, "\r\n") {
		return videoLimitError("invalid inline %s data", kind)
	}
	typ, ok := strings.CutSuffix(strings.ToLower(header), ";base64")
	if !ok {
		return videoLimitError("invalid inline %s format", kind)
	}
	if err := v.format(kind, typ); err != nil {
		return err
	}
	n := base64.StdEncoding.DecodedLen(len(data))
	if strings.HasSuffix(data, "==") {
		n -= 2
	} else if strings.HasSuffix(data, "=") {
		n--
	}
	if err := v.checkSize(kind, n); err != nil {
		return err
	}

	// Validate the complete payload without allocating a second copy of a
	// multi-megabyte attachment. Only the header is needed for type checks.
	reader := base64.NewDecoder(base64.StdEncoding.Strict(), strings.NewReader(data))
	var headerBytes [512]byte
	read, err := io.ReadFull(reader, headerBytes[:min(n, len(headerBytes))])
	if err != nil || read == 0 {
		return videoLimitError("invalid base64 %s reference", kind)
	}
	rest, err := io.Copy(io.Discard, reader)
	if err != nil || rest+int64(read) != int64(n) {
		return videoLimitError("invalid base64 %s reference", kind)
	}
	return checkVideoSignature(typ, headerBytes[:read])
}

func checkVideoSignature(typ string, head []byte) error {
	detected := http.DetectContentType(head)
	switch {
	case detected == "application/ogg" && (typ == "video/ogg" || typ == "audio/ogg"),
		detected == "video/webm" && typ == "audio/webm",
		detected == "video/mp4" && typ == "audio/mp4":
		return nil // container signature alone cannot distinguish tracks
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		brand := string(head[8:12])
		switch brand {
		case "avif", "avis":
			detected = "image/avif"
		case "qt  ":
			detected = "video/quicktime"
		case "M4A ", "M4B ":
			detected = "audio/mp4"
		}
	case bytes.HasPrefix(head, []byte("fLaC")):
		detected = "audio/flac"
	case detected != "image/jpeg" && len(head) >= 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0:
		detected = "audio/mpeg"
		if head[1]&0xf6 == 0xf0 {
			detected = "audio/aac"
		}
	}
	if canonicalVideoMIME(detected) != canonicalVideoMIME(typ) {
		return videoLimitError("reference file header does not match its declared MIME type")
	}
	return nil
}

func videoFieldKind(key string) string {
	switch key {
	case "images", "image", "reference_images", "reference_image_urls", "image_url", "image_urls", "first_frame", "last_frame", "referenceImages", "input_reference", "mask", "mask_image_url":
		return "image"
	case "videos", "video", "video_url", "reference_videos", "reference_video_urls", "video_urls", "referenceVideos":
		return "video"
	case "audios", "audio", "audio_url", "reference_audios", "reference_audio_urls", "audio_urls", "referenceAudios":
		return "audio"
	}
	return ""
}

func (v *videoInput) addJSON(kind string, value gjson.Result) error {
	if value.Type == gjson.Null {
		return nil
	}
	one := func(item gjson.Result) error {
		if item.IsObject() {
			var ref gjson.Result
			ambiguous := false
			item.ForEach(func(k, val gjson.Result) bool {
				if k.Str == "url" || k.Str == kind+"_url" {
					if ref.Exists() {
						ambiguous = true
						return false
					}
					ref = val
				}
				return true
			})
			if ambiguous {
				return videoLimitError("ambiguous %s reference", kind)
			}
			if ref.IsObject() {
				ref = ref.Get("url")
			}
			item = ref
		}
		if item.Type != gjson.String {
			return videoLimitError("invalid %s reference", kind)
		}
		return v.reference(kind, item.Str)
	}
	if !value.IsArray() {
		return one(value)
	}
	var err error
	value.ForEach(func(_, item gjson.Result) bool { err = one(item); return err == nil })
	return err
}

func (v *videoInput) prompt(text string) error {
	if n := v.cap("max_prompt_chars", mediaprotocol.MaxVideoPromptChars); utf8.RuneCountInString(text) > n {
		return videoLimitError("this model allows prompts up to %d characters", n)
	}
	return nil
}

func (v *videoInput) jsonBody(body []byte) error {
	root := gjson.ParseBytes(body)
	if !root.IsObject() || !gjson.ValidBytes(body) {
		return videoLimitError("expected a JSON video request")
	}
	seen := map[string]bool{}
	var err error
	root.ForEach(func(key, item gjson.Result) bool {
		field := key.Str
		kind := videoFieldKind(field)
		if kind == "" && field != "duration" && field != "prompt" && field != "content" && field != "model" && field != "aspect_ratio" && field != "ratio" && field != "resolution" && field != "seconds" && field != "mySeconds" {
			return true
		}
		if seen[field] {
			err = videoLimitError("duplicate video field %s", field)
			return false
		}
		seen[field] = true
		switch field {
		case "model":
			return true
		case "prompt":
			if item.Type != gjson.String {
				err = videoLimitError("prompt must be a string")
				return false
			}
			err = v.prompt(item.Str)
		case "seconds":
			if !root.Get("mySeconds").Exists() {
				err = v.duration(item.String())
			}
		case "duration", "mySeconds":
			err = v.duration(item.String())
		case "resolution", "aspect_ratio", "ratio":
			err = checkVideoOption(v.limits, field, item.String())
		case "content":
			if item.IsArray() {
				item.ForEach(func(_, part gjson.Result) bool {
					field := part.Get("type").Str
					if kind := videoFieldKind(field); kind != "" {
						err = v.addJSON(kind, part.Get(field))
					}
					return err == nil
				})
			}
		default:
			err = v.addJSON(kind, item)
		}
		return err == nil
	})
	return err
}

func (v *videoInput) duration(raw string) error {
	lo, hi, configured := customModelMediaDurationRange(v.limits)
	if configured {
		n, err := strconv.Atoi(raw)
		if err != nil || n < lo || n > hi {
			return videoLimitError("this model allows duration between %d and %d seconds", lo, hi)
		}
	}
	return nil
}

// ValidateVideoInput works on the submitted fields only. Never probe remote
// references or trust user-supplied length metadata.
func ValidateVideoInput(limits map[string]any, body []byte, contentType string) error {
	formats, err := normalizeCustomModelMediaMIMETypes(limits["mime_types"])
	if err != nil {
		return err
	}
	v := videoInput{limits: limits, formats: formats, counts: make(map[string]int, 3)}
	if typ, params, _ := mime.ParseMediaType(contentType); typ == "multipart/form-data" {
		err = v.multipartBody(body, params["boundary"])
	} else {
		err = v.jsonBody(body)
	}
	if err != nil {
		return err
	}
	for _, kind := range []string{"image", "video", "audio"} {
		if n, ok := mediaStudioLimitCount(limits, "min_files", kind); ok && v.counts[kind] < n {
			return videoLimitError("this model requires at least %d %s file(s)", n, kind)
		}
	}
	return nil
}

func (v *videoInput) multipartBody(body []byte, boundary string) error {
	if boundary == "" {
		return videoLimitError("missing multipart boundary")
	}
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	seen := map[string]bool{}
	for i := 0; ; i++ {
		part, err := reader.NextPart()
		if err == io.EOF {
			if !seen["duration"] {
				if err := v.duration(strconv.Itoa(domain.VideoBillingDefaultDurationSeconds)); err != nil {
					return err
				}
			}
			if v.limits["resolutions"] != nil && !seen["resolution"] {
				return videoLimitError("resolution is required by this channel")
			}
			if v.limits["aspect_ratios"] != nil && !seen["aspect_ratio"] && !seen["ratio"] {
				return videoLimitError("aspect_ratio is required by this channel")
			}
			return nil
		}
		if err != nil || i >= domain.OpenAIImageMaxMultipartParts {
			return videoLimitError("invalid multipart video request")
		}
		name, _, _ := strings.Cut(part.FormName(), "[")
		kind := videoFieldKind(name)
		if kind == "" && (name == "model" || name == "prompt" || name == "duration" || name == "resolution" || name == "ratio" || name == "aspect_ratio") {
			if seen[name] {
				return videoLimitError("duplicate video field %s", name)
			}
			seen[name] = true
		}
		if part.FileName() != "" {
			if v.limits["reference_source"] == "url" {
				return videoLimitError("this model requires public HTTP(S) reference URLs")
			}
			if kind == "" {
				return videoLimitError("unsupported reference field")
			}
			if err = v.count(kind); err != nil {
				return err
			}
			var head [512]byte
			n, err := io.ReadFull(part, head[:])
			if n == 0 || (err != nil && err != io.ErrUnexpectedEOF) {
				return videoLimitError("invalid reference file")
			}
			typ, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
			if typ == "" || typ == "application/octet-stream" {
				typ = http.DetectContentType(head[:n])
			}
			if err = v.format(kind, typ); err != nil {
				return err
			}
			if err = checkVideoSignature(typ, head[:n]); err != nil {
				return err
			}
			more, err := io.Copy(io.Discard, io.LimitReader(part, maxInlineVideoFileMB<<20))
			if err != nil {
				return videoLimitError("invalid reference file")
			}
			if err = v.checkSize(kind, n+int(more)); err != nil {
				return err
			}
			continue
		}
		if kind == "" && name != "prompt" && name != "duration" && name != "resolution" && name != "aspect_ratio" && name != "ratio" && name != "seconds" {
			continue
		}
		const maxText = 4 * mediaprotocol.MaxVideoPromptChars
		raw, err := io.ReadAll(io.LimitReader(part, maxText+1))
		if err != nil || len(raw) > maxText {
			return videoLimitError("video field is too large")
		}
		switch name {
		case "prompt":
			err = v.prompt(string(raw))
		case "duration", "seconds":
			err = v.duration(strings.TrimSpace(string(raw)))
		case "resolution", "aspect_ratio", "ratio":
			err = checkVideoOption(v.limits, name, strings.TrimSpace(string(raw)))
		default:
			if gjson.ValidBytes(raw) {
				err = v.addJSON(kind, gjson.ParseBytes(raw))
			} else {
				err = v.reference(kind, string(raw))
			}
		}
		if err != nil {
			return err
		}
	}
}

func checkVideoOption(limits map[string]any, field, raw string) error {
	key := "aspect_ratios"
	value := strings.TrimSpace(raw)
	if field == "resolution" {
		key = "resolutions"
		if tier, ok := mediaprotocol.ClassifyVideoResolution(value); ok {
			value = tier
		} else {
			value = strings.ToLower(value)
		}
	}
	switch items := limits[key].(type) {
	case []any:
		for _, item := range items {
			if item == value {
				return nil
			}
		}
	case []string:
		if slices.Contains(items, value) {
			return nil
		}
	default:
		return nil
	}
	return videoLimitError("the channel does not support this %s", field)
}

// ValidateVideoDimensions checks actual priced defaults as well as supplied
// values. This runs before a hold and does not read the attachment bytes.
func ValidateVideoDimensions(limits map[string]any, seconds int, resolution, ratio string) error {
	if len(limits) == 0 {
		return nil
	}
	v := videoInput{limits: limits}
	if err := v.duration(strconv.Itoa(seconds)); err != nil {
		return err
	}
	if err := checkVideoOption(limits, "resolution", resolution); err != nil {
		return err
	}
	if ratio == "" {
		ratio = "16:9"
	}
	return checkVideoOption(limits, "aspect_ratio", ratio)
}

func ValidateVideoEstimate(limits map[string]any, seconds int, resolution string, hasVideo bool) error {
	if len(limits) == 0 {
		return nil
	}
	v := videoInput{limits: limits, counts: map[string]int{}}
	if hasVideo {
		if err := v.count("video"); err != nil {
			return err
		}
	}
	if err := v.duration(strconv.Itoa(seconds)); err != nil {
		return err
	}
	return checkVideoOption(limits, "resolution", resolution)
}

// Legacy video endpoints do not use the multimodal balance-hold path.
// Require an explicit tier/ratio if the channel restricts it and the provider
// has no reliable default. The gateway's default priced duration is 8s.
func ValidateLegacyVideoDefaults(limits map[string]any, body []byte, contentType string) error {
	if len(limits) == 0 {
		return nil
	}
	if typ, _, _ := mime.ParseMediaType(contentType); typ == "multipart/form-data" {
		return nil
	}
	root := gjson.ParseBytes(body)
	if !root.Get("duration").Exists() {
		if err := (&videoInput{limits: limits}).duration(strconv.Itoa(domain.VideoBillingDefaultDurationSeconds)); err != nil {
			return err
		}
	}
	if limits["resolutions"] != nil && !root.Get("resolution").Exists() {
		return videoLimitError("resolution is required by this channel")
	}
	if limits["aspect_ratios"] != nil && !root.Get("aspect_ratio").Exists() && !root.Get("ratio").Exists() {
		return videoLimitError("aspect_ratio is required by this channel")
	}
	return nil
}
