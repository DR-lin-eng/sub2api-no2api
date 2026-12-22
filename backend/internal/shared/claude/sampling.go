package claude

import "strings"

var temperatureRejectingFamilies = []string{
	"claude-opus-4-7",
	"claude-opus-4-8",
}

func RejectsTemperature(model string) bool {
	id := normalizeEffortModelID(model)
	switch id {
	case Opus56, Sonnet56, "claude-opus-5-5", "claude-fable-5-2", "claude-mythos-5-2":
		return true
	}
	for _, family := range temperatureRejectingFamilies {
		if id == family || strings.HasPrefix(id, family+"-") {
			return true
		}
	}
	return false
}
