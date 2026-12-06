package protocol

import (
	"encoding/json"
	"strings"
)

func NormalizeCompatSeedJSON(v json.RawMessage) string {
	if len(v) == 0 {
		return ""
	}
	var canonical strings.Builder
	canonical.Grow(len(v))
	if WriteCanonicalSeedJSON(&canonical, string(v)) {
		return canonical.String()
	}
	return NormalizeCompatSeedJSONDecoded(v)
}

// normalizeCompatSeedJSONDecoded is the encoding/json reference used when the
// streaming canonicalizer cannot prove byte equivalence.
func NormalizeCompatSeedJSONDecoded(v json.RawMessage) string {
	var tmp any
	if err := json.Unmarshal(v, &tmp); err != nil {
		return string(v)
	}
	out, err := json.Marshal(tmp)
	if err != nil {
		return string(v)
	}
	return string(out)
}
