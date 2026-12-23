package gateway

import (
	"errors"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// The Codex model picker calls this level persistent. Its Responses client
// serializes it as disabled, while usage records retain the persistent label.
func isGPT63PersistentEffort(value string) bool {
	value = strings.TrimSpace(value)
	return strings.EqualFold(value, "disabled") || strings.EqualFold(value, "persistent")
}

func hasGPT63PublicPersistentReasoning(reasoning map[string]any) bool {
	experimental, _ := reasoning["experimental"].(map[string]any)
	_, ok := experimental["persistent"].(map[string]any)
	return ok
}

// Inspect the current request, including any active in-band update.
func usesGPT63PersistentReasoning(body []byte, model string) bool {
	root := jsonview.ParseRaw(body)
	if model == "" {
		model = root.Get("model").Str
	}
	if !openai.IsGPT63AstraModelSpelling(model) {
		return false
	}
	idx, settings := latestInputReasoning(root.Get("input"), true)
	if idx < 0 {
		settings = root.Get("reasoning")
		if isGPT63PersistentEffort(root.Get("reasoning_effort").Str) {
			return true
		}
	}
	return settings.Get("experimental.persistent").IsObject() || isGPT63PersistentEffort(settings.Get("effort").Str)
}

// normalizeGPT63PersistentResponses runs only for API-key Astra Responses,
// after group policy. Keep updates in place: appending or moving one could
// renew a deadline on every tool result. Do not rewrite opaque history items.
// https://developers.openai.com/api/docs/guides/persistent-reasoning
func normalizeGPT63PersistentResponses(body []byte, websocket bool) ([]byte, error) {
	root := jsonview.ParseRaw(body)
	var out []byte
	var cursor int
	var persistent bool
	var err error
	var tools, truncation, conversation, multiAgent, flatEffort, background gjson.Result
	var hasStream bool
	visit := func(reasoning gjson.Result) bool {
		var replacement string
		var enabled bool
		replacement, enabled, err = publicGPT63Reasoning(reasoning)
		if err != nil {
			return false
		}
		persistent = persistent || enabled
		if replacement != "" {
			// Visit settings in wire order so even a long sequence of updates
			// needs only one copy of the transcript.
			if out == nil {
				out = make([]byte, 0, len(body)+64)
			}
			out = append(out, body[cursor:reasoning.Index]...)
			out = append(out, replacement...)
			cursor = reasoning.Index + len(reasoning.Raw)
		}
		return true
	}
	root.ForEach(func(key, value gjson.Result) bool {
		switch key.Str {
		case "tools":
			tools = value
		case "stream":
			hasStream = true
		case "background":
			background = value
		case "truncation":
			truncation = value
		case "conversation":
			conversation = value
		case "multi_agent":
			multiAgent = value
		case "reasoning_effort":
			flatEffort = value
		case "reasoning":
			return visit(value)
		case "input":
			if value.IsArray() && (strings.Contains(value.Raw, "_update") || strings.Contains(value.Raw, `\u00`)) {
				value.ForEach(func(_, item gjson.Result) bool {
					return item.Get("type").Str != "configuration_update" || visit(item.Get("reasoning"))
				})
			}
		}
		return err == nil
	})
	if err != nil || (!persistent && !isGPT63PersistentEffort(flatEffort.Str)) {
		return body, err
	}
	if conversation.Type != gjson.Null {
		return body, errors.New("GPT-6.3 persistent reasoning does not support conversation")
	}
	if multiAgent.Get("enabled").Bool() {
		return body, errors.New("GPT-6.3 persistent reasoning does not support multi_agent.enabled")
	}
	if truncation.Type != gjson.Null && truncation.Str != "disabled" {
		return body, errors.New("GPT-6.3 persistent reasoning does not support truncation")
	}
	if tools.Type != gjson.Null && !tools.IsArray() {
		return body, errors.New("GPT-6.3 persistent reasoning requires tools to be an array")
	}
	if websocket && background.Bool() {
		return body, errors.New("background is not supported on Responses WebSocket")
	}
	view := openAIRequestView{body: body}
	if flatEffort.Exists() {
		if flatEffort.Type != gjson.Null && (!isGPT63PersistentEffort(flatEffort.Str) || root.Get("reasoning.effort").Type != gjson.Null) {
			return body, errors.New("omit reasoning_effort when using persistent reasoning")
		}
		if !persistent {
			view.MarkPatchSet("reasoning.experimental.persistent.deadline", "24h")
		}
		view.MarkPatchDelete("reasoning_effort")
	}
	// response.create streams implicitly. The HTTP bridge sets stream=true
	// on its own POST after the WS envelope is removed.
	if websocket && hasStream {
		view.MarkPatchDelete("stream")
	}
	if websocket && background.Exists() {
		view.MarkPatchDelete("background")
	}
	if truncation.Exists() {
		view.MarkPatchDelete("truncation")
	}
	// A private namespace named clock (e.g. clock.sleep) is not this tool.
	if tools.Type == gjson.Null {
		view.MarkPatchSet("tools", []map[string]string{{"type": "clock"}})
	} else if !tools.Get(`#(type=="clock")`).Exists() {
		view.MarkPatchSet("tools.-1", map[string]string{"type": "clock"})
	}
	if out != nil {
		view.body = append(out, body[cursor:]...)
	}
	if !view.HasPatches() {
		return view.body, nil
	}
	return view.ApplyPatches()
}

// An empty replacement leaves the original JSON, including key order, intact.
func publicGPT63Reasoning(reasoning gjson.Result) (replacement string, enabled bool, err error) {
	effort := reasoning.Get("effort")
	persistent := reasoning.Get("experimental.persistent")
	codex := isGPT63PersistentEffort(effort.Str)
	if persistent.Exists() {
		if persistent.Get("deadline").Str != "24h" {
			return "", false, errors.New(`reasoning.experimental.persistent.deadline must be "24h"`)
		}
		if !codex && effort.Type != gjson.Null {
			return "", false, errors.New("omit reasoning.effort when using reasoning.experimental.persistent")
		}
	}
	if !codex {
		return "", persistent.Exists(), nil
	}
	replacement, err = sjson.Delete(reasoning.Raw, "effort")
	if err == nil && !persistent.Exists() {
		replacement, err = sjson.Set(replacement, "experimental.persistent.deadline", "24h")
	}
	return replacement, true, err
}
