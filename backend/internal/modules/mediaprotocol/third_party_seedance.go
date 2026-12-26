package mediaprotocol

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var thirdPartySeedanceAliasPattern = regexp.MustCompile(`^seedance-?(2\.[0-9]+)(.*)$`)

// thirdPartySeedanceAlias recognizes the provider's dotted version spelling
// and bounded wire constraints. It only selects a price identity. The exact
// upstream ID remains unchanged in the account mapping and outgoing request.
func thirdPartySeedanceAlias(model string) string {
	if len(model) > 256 {
		return ""
	}
	model = strings.ToLower(strings.TrimSpace(model))
	start := strings.Index(model, "seedance")
	if start < 0 {
		return ""
	}
	prefix := model[:start]
	if prefix != "" {
		for _, r := range prefix {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-_/", r) {
				return ""
			}
		}
		// Channel prefixes use a separator. These two labels are also used
		// immediately before the family in the supplied provider catalog.
		if !strings.ContainsRune("-_/", rune(prefix[len(prefix)-1])) &&
			prefix != "特价" && prefix != "特价v2" {
			return ""
		}
	}
	match := thirdPartySeedanceAliasPattern.FindStringSubmatch(model[start:])
	if match == nil {
		return ""
	}
	version := strings.ReplaceAll(match[1], ".", "-")
	suffix := match[2]
	suffix = strings.ReplaceAll(suffix, "特价fast", "-fast")
	if suffix != "" && !strings.ContainsRune("-_ ", rune(suffix[0])) {
		return ""
	}
	variant, resolution, seconds := "", "", 0
	seen := make(map[string]bool)
	for _, token := range strings.FieldsFunc(suffix, func(r rune) bool { return r == '-' || r == '_' || unicode.IsSpace(r) }) {
		if seen[token] {
			return ""
		}
		seen[token] = true
		switch token {
		case "fast", "mini", "flash":
			if variant != "" {
				return ""
			}
			variant = token
		case "480p", "720p", "1080p":
			if resolution != "" {
				return ""
			}
			resolution = token
		case "nv", "gz", "sr":
			// Input-reference and fixed-duration qualifiers do not change
			// the underlying release. Actual input modality is priced later.
		default:
			if n, ok := positiveToken(token, "s"); ok && n <= ThirdPartyVideoMaxSeconds {
				if seconds != 0 {
					return ""
				}
				seconds = n
			} else if n, ok := positiveToken(token, "img"); !ok || n > 9 {
				return ""
			}
		}
	}
	if variant != "" {
		version += "-" + variant
	}
	for _, release := range seedanceReleases {
		if release.version != version {
			continue
		}
		canonical := "doubao-seedance-" + release.version + "-" + release.date
		if seconds > SeedanceMaxSeconds(canonical) ||
			(resolution != "" && !slices.Contains(SeedanceResolutions(canonical), resolution)) {
			return ""
		}
		return canonical
	}
	return ""
}
