package modelcatalog

import (
	"bytes"
	"encoding/json"
	"strings"
)

// IntersectServiceTiers matches object-valued tiers by ID and retains the first
// declaration's order and labels. A missing or malformed candidate vetoes tiers.
func IntersectServiceTiers(candidates []json.RawMessage) (json.RawMessage, bool) {
	declared := false
	for _, raw := range candidates {
		declared = declared || len(raw) > 0
	}
	if !declared {
		return nil, false
	}
	identical := len(candidates) > 0 && validServiceTiers(candidates[0])
	for _, raw := range candidates[1:] {
		if !bytes.Equal(bytes.TrimSpace(candidates[0]), bytes.TrimSpace(raw)) {
			identical = false
			break
		}
	}
	if identical {
		return append(json.RawMessage(nil), bytes.TrimSpace(candidates[0])...), true
	}
	var shared []json.RawMessage
	for i, raw := range candidates {
		var tiers []json.RawMessage
		if !validServiceTiers(raw) || json.Unmarshal(raw, &tiers) != nil {
			return json.RawMessage("[]"), true
		}
		ids := make(map[string]struct{}, len(tiers))
		for _, tier := range tiers {
			var entry struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(tier, &entry)
			ids[strings.TrimSpace(entry.ID)] = struct{}{}
		}
		if i == 0 {
			seen := make(map[string]bool, len(tiers))
			for _, tier := range tiers {
				var entry struct {
					ID string `json:"id"`
				}
				_ = json.Unmarshal(tier, &entry)
				id := strings.TrimSpace(entry.ID)
				if !seen[id] {
					shared = append(shared, tier)
					seen[id] = true
				}
			}
			continue
		}
		kept := shared[:0]
		for _, tier := range shared {
			var entry struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(tier, &entry)
			if _, ok := ids[strings.TrimSpace(entry.ID)]; ok {
				kept = append(kept, tier)
			}
		}
		shared = kept
	}
	if len(shared) == 0 {
		return json.RawMessage("[]"), true
	}
	if len(candidates) == 1 {
		return append(json.RawMessage(nil), bytes.TrimSpace(candidates[0])...), true
	}
	out, _ := json.Marshal(shared)
	return out, true
}

func validServiceTiers(raw json.RawMessage) bool {
	if len(raw) == 0 || len(raw) > 8192 {
		return false
	}
	var tiers []map[string]json.RawMessage
	if json.Unmarshal(raw, &tiers) != nil || tiers == nil || len(tiers) > 16 {
		return false
	}
	for _, tier := range tiers {
		var id string
		if json.Unmarshal(tier["id"], &id) != nil || !ValidID(id) || len(id) > 64 {
			return false
		}
		for _, key := range []string{"name", "description"} {
			if value, ok := tier[key]; ok {
				var text string
				if json.Unmarshal(value, &text) != nil || len(text) > 4096 {
					return false
				}
			}
		}
	}
	return true
}
