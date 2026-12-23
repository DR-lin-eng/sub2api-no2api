package protocol

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

// EnsureGeminiFunctionCallIDs repairs SDK histories without decoding media or
// tool arguments. Edits share the original offsets and copy the body once.
// Explicit IDs on either side take precedence; id-less responses consume calls
// in FIFO order by name within the latest model turn.
func EnsureGeminiFunctionCallIDs(body []byte) []byte {
	if !bytes.Contains(body, []byte(`"functionCall"`)) && !bytes.Contains(body, []byte(`\u`)) {
		return body
	}
	if !gjson.ValidBytes(body) {
		return body
	}
	contents := jsonview.ParseRaw(body).Get("contents")
	if !contents.IsArray() {
		return body
	}
	reserved, callIDs := make(map[string]struct{}), make(map[string]struct{})
	needsID := false
	contents.ForEach(func(_, content gjson.Result) bool {
		content.Get("parts").ForEach(func(_, part gjson.Result) bool {
			for _, kind := range [...]string{"functionCall", "functionResponse"} {
				obj := part.Get(kind)
				if !obj.IsObject() {
					continue
				}
				id := obj.Get("id").String()
				if strings.TrimSpace(id) == "" {
					needsID = true
					continue
				}
				reserved[id] = struct{}{}
				if kind == "functionCall" {
					callIDs[id] = struct{}{}
				}
			}
			return true
		})
		return true
	})
	if !needsID {
		return body
	}
	type call struct {
		id, base string
		obj      gjson.Result
		used     bool
	}
	type callQueue struct {
		calls             []call
		byID              map[string]int
		head, missingHead int
	}
	pending := make(map[string]*callQueue)
	var edits []jsonview.Edit
	valid := true
	addID := func(obj gjson.Result, id string) {
		target := obj.Get("id")
		replacement := strconv.Quote(id)
		if !target.Exists() {
			target = gjson.Result{Index: obj.Index, Raw: "{"}
			replacement = `{"id":` + replacement
			if strings.TrimSpace(obj.Raw[1:len(obj.Raw)-1]) != "" {
				replacement += ","
			}
		}
		edit, ok := jsonview.NewEdit(target, replacement)
		valid = valid && ok
		edits = append(edits, edit)
	}
	ensureID := func(queue *callQueue, index int, preferred string) string {
		item := &queue.calls[index]
		if item.id != "" {
			return item.id
		}
		id := preferred
		if id == "" {
			id = item.base
			for suffix := 1; ; suffix++ {
				if _, exists := reserved[id]; !exists {
					break
				}
				id = item.base + "_" + strconv.Itoa(suffix)
			}
		}
		item.id = id
		reserved[id], callIDs[id] = struct{}{}, struct{}{}
		queue.byID[id] = index
		addID(item.obj, id)
		return id
	}
	flush := func() {
		for _, queue := range pending {
			for i := range queue.calls {
				ensureID(queue, i, "")
			}
		}
	}
	contents.ForEach(func(ci, content gjson.Result) bool {
		if content.Get("role").Str == "model" {
			flush()
			clear(pending)
		}
		content.Get("parts").ForEach(func(pi, part gjson.Result) bool {
			if fc := part.Get("functionCall"); fc.IsObject() {
				id := fc.Get("id").String()
				if strings.TrimSpace(id) == "" {
					id = ""
				}
				name := fc.Get("name").String()
				queue := pending[name]
				if queue == nil {
					queue = &callQueue{byID: make(map[string]int)}
					pending[name] = queue
				}
				if id != "" {
					queue.byID[id] = len(queue.calls)
				}
				queue.calls = append(queue.calls, call{id: id, base: fmt.Sprintf("call_%d_%d", ci.Int(), pi.Int()), obj: fc})
			} else if fr := part.Get("functionResponse"); fr.IsObject() {
				name, id := fr.Get("name").String(), fr.Get("id").String()
				queue := pending[name]
				if queue == nil {
					return true
				}
				if strings.TrimSpace(id) != "" {
					if index, ok := queue.byID[id]; ok {
						queue.calls[index].used = true
						return true
					}
					// An SDK may lose only the call ID. Reuse its explicit response ID,
					// unless that ID already belongs to another call in the history.
					if _, exists := callIDs[id]; exists {
						return true
					}
					for queue.missingHead < len(queue.calls) && (queue.calls[queue.missingHead].used || queue.calls[queue.missingHead].id != "") {
						queue.missingHead++
					}
					if queue.missingHead < len(queue.calls) {
						ensureID(queue, queue.missingHead, id)
						queue.calls[queue.missingHead].used = true
						queue.missingHead++
					}
					return valid
				}
				for queue.head < len(queue.calls) && queue.calls[queue.head].used {
					queue.head++
				}
				if queue.head < len(queue.calls) {
					addID(fr, ensureID(queue, queue.head, ""))
					queue.calls[queue.head].used = true
					queue.head++
				}
			}
			return valid
		})
		return valid
	})
	flush()
	if !valid || len(edits) == 0 {
		return body
	}
	if out, ok := jsonview.Apply(body, edits); ok {
		return out
	}
	return body
}
