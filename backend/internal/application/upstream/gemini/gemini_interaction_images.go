package gemini

import (
	"strings"

	"github.com/tidwall/gjson"
)

type interactionImageKey struct {
	step, content int
	kind          geminiImagePartKind
}

const interactionMaxTrackedParts = 4096

// interactionStreamImageTracker tracks image outputs across incremental SSE events
// while skipping thought steps and deduplicating SVG + PNG preview pairs.
type interactionStreamImageTracker struct {
	thoughtSteps  map[int]bool
	deltaRaster   int
	deltaSVG      int
	snapshotMax   int
	seenDeltaKeys map[interactionImageKey]struct{}
}

func (t *interactionStreamImageTracker) count() int {
	return max(t.snapshotMax, t.deltaRaster, t.deltaSVG)
}
func (t *interactionStreamImageTracker) markStep(index int, typ string) {
	if typ != "thought" {
		delete(t.thoughtSteps, index)
		return
	}
	if t.thoughtSteps == nil {
		t.thoughtSteps = make(map[int]bool)
	}
	if len(t.thoughtSteps) < interactionMaxTrackedParts {
		t.thoughtSteps[index] = true
	}
}

func (t *interactionStreamImageTracker) Observe(root gjson.Result) int {
	// Track step types announced by step.start / content.start frames.
	if step := root.Get("step"); step.IsObject() {
		stepType := strings.ToLower(strings.TrimSpace(step.Get("type").String()))
		if stepType != "" {
			idx := int(root.Get("index").Int())
			if step.Get("index").Exists() {
				idx = int(step.Get("index").Int())
			}
			t.markStep(idx, stepType)
		}
	}
	if content := root.Get("content"); content.IsObject() {
		contentType := strings.ToLower(strings.TrimSpace(content.Get("type").String()))
		if contentType != "" && root.Get("index").Exists() {
			if idx := int(root.Get("index").Int()); !t.thoughtSteps[idx] {
				t.markStep(idx, contentType)
			}
		}
	}

	// Count complete snapshot frames (e.g. interaction.completed).
	if snap := interactionSnapshotImages(root); snap > t.snapshotMax {
		t.snapshotMax = snap
	}

	// Accumulate non-thought incremental image deltas when final frames omit outputs.
	if delta := root.Get("delta"); delta.IsObject() {
		idx := -1
		if root.Get("index").Exists() {
			idx = int(root.Get("index").Int())
		}
		if idx >= 0 && t.thoughtSteps[idx] {
			return t.count()
		}
		kind := interactionOutputImageKind(delta)
		if kind != geminiImagePartNone {
			dedupKey := interactionImageKey{}
			if idx >= 0 {
				contentIdx := -1
				if root.Get("content_index").Exists() {
					contentIdx = int(root.Get("content_index").Int())
				} else if root.Get("output_index").Exists() {
					contentIdx = int(root.Get("output_index").Int())
				}
				if contentIdx >= 0 {
					dedupKey = interactionImageKey{idx, contentIdx, kind}
				}
			}
			alreadySeen := false
			if dedupKey.kind != geminiImagePartNone {
				if t.seenDeltaKeys == nil {
					t.seenDeltaKeys = make(map[interactionImageKey]struct{})
				}
				if _, exists := t.seenDeltaKeys[dedupKey]; exists {
					alreadySeen = true
				} else {
					if len(t.seenDeltaKeys) >= interactionMaxTrackedParts {
						return t.count()
					}
					t.seenDeltaKeys[dedupKey] = struct{}{}
				}
			}
			if !alreadySeen {
				switch kind {
				case geminiImagePartRaster:
					t.deltaRaster++
				case geminiImagePartSVG:
					t.deltaSVG++
				}
			}
		}
	}

	return t.count()
}

func interactionSnapshotImages(root gjson.Result) int {
	if interaction := root.Get("interaction"); interaction.IsObject() {
		root = interaction
	}

	countList := func(outputs gjson.Result) int {
		rasterCount := 0
		svgCount := 0
		outputs.ForEach(func(_, item gjson.Result) bool {
			switch interactionOutputImageKind(item) {
			case geminiImagePartRaster:
				rasterCount++
			case geminiImagePartSVG:
				svgCount++
			}
			return true
		})
		return max(rasterCount, svgCount)
	}

	if outputs := root.Get("outputs"); outputs.IsArray() && outputs.Get("0").Exists() {
		return countList(outputs)
	}
	if steps := root.Get("steps"); steps.IsArray() {
		total := 0
		steps.ForEach(func(_, step gjson.Result) bool {
			if strings.EqualFold(strings.TrimSpace(step.Get("type").String()), "thought") {
				return true
			}
			if outputs := step.Get("outputs"); outputs.IsArray() && outputs.Get("0").Exists() {
				total += countList(outputs)
				return true
			}
			if content := step.Get("content"); content.IsArray() && content.Get("0").Exists() {
				total += countList(content)
			}
			return true
		})
		if total > 0 {
			return total
		}
	}
	if candidates := root.Get("candidates"); candidates.IsArray() {
		return countGeminiCandidates(candidates)
	}
	return 0
}

func interactionOutputImageKind(item gjson.Result) geminiImagePartKind {
	if !item.IsObject() {
		return geminiImagePartNone
	}
	itemType := strings.ToLower(strings.TrimSpace(item.Get("type").String()))
	if itemType == "thought" || item.Get("thought").Bool() {
		return geminiImagePartNone
	}
	mimeType := item.Get("mime_type")
	if !mimeType.Exists() {
		mimeType = item.Get("mimeType")
	}
	normalizedMIME := strings.ToLower(strings.TrimSpace(mimeType.String()))
	kind := geminiImageKindForMIME(normalizedMIME)
	if kind == geminiImagePartNone && itemType == "image" {
		kind = geminiImagePartRaster
	}
	if kind == geminiImagePartNone {
		return geminiPartImageKind(item)
	}
	for _, field := range []string{"data", "uri", "url", "file_uri", "fileUri"} {
		val := item.Get(field)
		if val.Type == gjson.String && strings.TrimSpace(val.String()) != "" {
			return kind
		}
	}
	return geminiImagePartNone
}
