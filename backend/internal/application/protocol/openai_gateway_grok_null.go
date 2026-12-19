package protocol

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

// xAI rejects null object fields even on ordinary messages. Most bodies
// need no work after reasoning normalization. Decode only affected items,
// preserving array positions, compaction payloads and exact numbers.
func stripGrokInputNullFields(body []byte) []byte {
	if !bytes.Contains(body, []byte("null")) {
		return body
	}
	input := jsonview.ParseRaw(body).Get("input")
	var edits []jsonview.Edit
	visit := func(_, item gjson.Result) bool {
		if (!item.IsObject() && !item.IsArray()) || !strings.Contains(item.Raw, "null") || IsOpenAICompactionType(item.Get("type").Str) {
			return true
		}
		var value any
		dec := json.NewDecoder(strings.NewReader(item.Raw))
		dec.UseNumber()
		if dec.Decode(&value) != nil || !removeGrokNullFields(value) {
			return true
		}
		if encoded, err := json.Marshal(value); err == nil {
			if edit, ok := jsonview.NewEdit(item, string(encoded)); ok {
				edits = append(edits, edit)
			}
		}
		return true
	}
	if input.IsArray() {
		input.ForEach(visit)
	} else if input.IsObject() {
		visit(gjson.Result{}, input)
	}
	if out, ok := jsonview.Apply(body, edits); ok {
		return out
	}
	return body
}

func removeGrokNullFields(value any) bool {
	changed := false
	switch node := value.(type) {
	case map[string]any:
		if IsOpenAICompactionType(StringValue(node["type"])) {
			return false
		}
		for k, v := range node {
			if v == nil {
				delete(node, k)
				changed = true
				continue
			}
			if removeGrokNullFields(v) {
				changed = true
			}
		}
	case []any:
		for _, child := range node {
			if removeGrokNullFields(child) {
				changed = true
			}
		}
	}
	return changed
}
