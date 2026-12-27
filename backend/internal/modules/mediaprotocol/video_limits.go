package mediaprotocol

import (
	"fmt"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/tidwall/gjson"
)

// VideoReferenceLimits describes the accepted input, independent of the
// provider used for billing. A zero maximum disables that media kind.
type VideoReferenceLimits struct {
	MaxImages, MaxVideos, MaxAudios int
	MaxReferences, MaxPromptChars   int
	AudioRequiresVisual             bool
}

func SeedanceReferenceLimits(model string) VideoReferenceLimits {
	limits := VideoReferenceLimits{MaxImages: 30, MaxVideos: 10, MaxAudios: 10, MaxPromptChars: MaxVideoPromptChars}
	switch SeedanceVersion(model) {
	case "2-5-flash":
		limits.MaxImages, limits.MaxVideos, limits.MaxAudios = 10, 5, 5
	case "2-0", "2-0-fast", "2-0-mini":
		limits.MaxImages, limits.MaxVideos, limits.MaxAudios = 9, 3, 3
		limits.AudioRequiresVisual = true
	}
	limits.MaxReferences = limits.MaxImages + limits.MaxVideos + limits.MaxAudios
	return limits
}

// Duration defaults belong to the transport. Vendor-specific limits are
// selected explicitly in the channel, never inferred from marketing labels.
func (r *ThirdPartyVideoRules) applyVideoProfile(id string) {
	switch {
	case r.SeedanceModel != "":
		r.MinSeconds, r.MaxSeconds = 4, SeedanceMaxSeconds(r.SeedanceModel)
	case strings.Contains(id, "seedance"):
		r.MinSeconds = 4
		if !strings.Contains(id, "seedance2.5") && !strings.Contains(id, "seedance-2.5") && !strings.Contains(id, "seedance-2-5") && !strings.Contains(id, "seedance-2.6") && !strings.Contains(id, "seedance2.6") {
			r.MaxSeconds = 15
		}
	case strings.Contains(id, "hailuo"):
		r.MinSeconds, r.MaxSeconds = 5, 15
	}
}

func (r ThirdPartyVideoRules) checkReferences(chars int, counts [3]int) error {
	if chars > r.MaxPromptChars {
		return unsupported(fmt.Sprintf("prompt must contain at most %d characters", r.MaxPromptChars))
	}
	if counts[0] < r.MinImages {
		return unsupported(fmt.Sprintf("this model requires at least %d reference images", r.MinImages))
	}
	for i, limit := range [...]int{r.MaxImages, r.MaxVideos, r.MaxAudios} {
		if counts[i] <= limit {
			continue
		}
		kind := [...]string{"images", "videos", "audio clips"}[i]
		if limit == 0 {
			return unsupported("this model does not accept reference " + kind)
		}
		return unsupported(fmt.Sprintf("this model accepts at most %d reference %s", limit, kind))
	}
	if counts[0]+counts[1]+counts[2] > r.MaxReferences {
		return unsupported(fmt.Sprintf("this model accepts at most %d references in total", r.MaxReferences))
	}
	return nil
}

// Called only on normalized, URL-only input, before creating a balance hold.
func (r ThirdPartyVideoRules) validateNormalizedReferences(root gjson.Result) error {
	var counts [3]int
	for i, fields := range videoReferenceFields {
		root.Get(fields[1]).ForEach(func(_, _ gjson.Result) bool {
			counts[i]++
			return counts[i] <= MaxVideoImages
		})
	}
	return r.checkReferences(utf8.RuneCountInString(root.Get("prompt").Str), counts)
}

// A suffix can reveal an obvious mismatch but cannot authenticate remote
// content. Signed, extensionless links remain usable without fetching them.
func VideoReferenceMIME(ref, kind string) string {
	u, err := url.Parse(ref)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	extension := strings.ToLower(path.Ext(u.Path))
	if extension == ".webm" || extension == ".ogg" {
		if kind == "audio" {
			return "audio/" + extension[1:]
		}
		return "video/" + extension[1:]
	}
	return videoExtensions[extension]
}

var videoExtensions = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".avif": "image/avif", ".gif": "image/gif",
	".mp4": "video/mp4", ".mov": "video/quicktime", ".ogv": "video/ogg",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".m4a": "audio/mp4", ".flac": "audio/flac", ".aac": "audio/aac", ".oga": "audio/ogg",
	".pdf": "application/pdf", ".txt": "text/plain", ".html": "text/html", ".svg": "image/svg+xml",
}
