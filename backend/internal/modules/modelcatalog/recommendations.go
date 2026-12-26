package modelcatalog

import (
	"regexp"
	"sort"
	"strings"
)

var (
	mediaFamilyPattern       = regexp.MustCompile(`(?i)(seedream|seedance|gpt[-_ ]image|nano[-_ ]banana|grok[-_ ]imagine|wan[-_ ]+[0-9])`)
	seedreamResolutionSuffix = regexp.MustCompile(`(?i)(pro[0-9]+)k$`)
)

// RecommendedMappings maps public request names to exact discovered upstream
// IDs. Ambiguous aliases and aliases already present upstream are omitted.
// Model variants such as fast, resolution, and duration remain distinct.
func RecommendedMappings(ids []string) map[string]string {
	present := make(map[string]bool, len(ids))
	for _, id := range ids {
		present[strings.ToLower(id)] = true
	}
	candidates := make(map[string][]string)
	names := make(map[string]string)
	for _, id := range ids {
		canonical := recommendedModelID(id)
		key := strings.ToLower(canonical)
		if canonical != "" && !present[key] {
			if names[key] == "" {
				names[key] = canonical
			}
			candidates[key] = append(candidates[key], id)
		}
	}
	out := make(map[string]string)
	for name, targets := range candidates {
		sort.Strings(targets)
		if targets[0] == targets[len(targets)-1] {
			out[names[name]] = targets[0]
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func recommendedModelID(id string) string {
	lower := strings.ToLower(id)
	if strings.HasPrefix(lower, "doubao-") || strings.HasPrefix(lower, "dreamina-") {
		return ""
	}
	match := mediaFamilyPattern.FindStringIndex(id)
	if match == nil {
		return ""
	}
	name := strings.ReplaceAll(id[match[0]:], " ", "-")
	if strings.HasPrefix(strings.ToLower(name), "seedream") {
		name = seedreamResolutionSuffix.ReplaceAllString(name, "$1")
	}
	if name == id || !ValidID(name) {
		return ""
	}
	return name
}
