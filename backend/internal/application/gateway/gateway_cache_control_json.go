package gateway

import (
	"bytes"
	"fmt"
	"strings"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// enforceCacheControlLimit 让出站 cache_control 满足上游约束：
// 先执行块数量限制，再修正 TTL 顺序。
func enforceCacheControlLimit(body []byte) []byte {
	if len(body) == 0 {
		return body
	}
	escaped := bytes.Contains(body, []byte(`\u`))
	if !escaped {
		if !bytes.Contains(body, []byte(`"cache_control"`)) {
			return body
		}
		hasLongTTL := bytes.Contains(body, []byte(`"1h"`))
		if bytes.Count(body, []byte(`"cache_control"`)) <= appbilling.MaxCacheControlBlocks &&
			!bytes.Contains(body, []byte(`"thinking"`)) && !hasLongTTL {
			return body
		}
		if !hasLongTTL {
			return enforceCacheControlBlockLimit(body)
		}
	}
	return normalizeCacheControlTTLOrder(enforceCacheControlBlockLimit(body))
}

type cacheControlTarget struct {
	parent gjson.Result
	cc     gjson.Result
	log    string
}

func collectCacheControlTargets(root gjson.Result) (invalidThinking, messageTargets, toolTargets, systemTargets []cacheControlTarget) {
	system := root.Get("system")
	if system.IsArray() {
		system.ForEach(func(_, item gjson.Result) bool {
			if cc := item.Get("cache_control"); cc.Exists() {
				if item.Get("type").String() == "thinking" {
					invalidThinking = append(invalidThinking, cacheControlTarget{
						parent: item,
						cc:     cc,
						log:    "[Warning] Removed illegal cache_control from thinking block in system",
					})
				} else {
					systemTargets = append(systemTargets, cacheControlTarget{parent: item, cc: cc})
				}
			}
			return true
		})
	}

	messages := root.Get("messages")
	if messages.IsArray() {
		msgIndex := 0
		messages.ForEach(func(_, msg gjson.Result) bool {
			content := msg.Get("content")
			if content.IsArray() {
				contentIndex := 0
				content.ForEach(func(_, item gjson.Result) bool {
					if cc := item.Get("cache_control"); cc.Exists() {
						if item.Get("type").String() == "thinking" {
							invalidThinking = append(invalidThinking, cacheControlTarget{
								parent: item,
								cc:     cc,
								log:    fmt.Sprintf("[Warning] Removed illegal cache_control from thinking block in messages[%d].content[%d]", msgIndex, contentIndex),
							})
						} else {
							messageTargets = append(messageTargets, cacheControlTarget{parent: item, cc: cc})
						}
					}
					contentIndex++
					return true
				})
			}
			msgIndex++
			return true
		})
	}

	tools := root.Get("tools")
	if tools.IsArray() {
		tools.ForEach(func(_, tool gjson.Result) bool {
			if cc := tool.Get("cache_control"); cc.Exists() {
				toolTargets = append(toolTargets, cacheControlTarget{parent: tool, cc: cc})
			}
			return true
		})
	}

	return invalidThinking, messageTargets, toolTargets, systemTargets
}

// enforceCacheControlBlockLimit 强制执行 cache_control 块数量限制（最多 4 个）。
// 顶层 cache_control 对象计入该上限且始终保留；超限时优先移除工具断点，
// 再移除 messages 断点，最后才移除 system 断点。
func enforceCacheControlBlockLimit(body []byte) []byte {
	if len(body) == 0 {
		return body
	}

	root := jsonview.ParseRaw(body)
	invalidThinking, messageTargets, toolTargets, systemTargets := collectCacheControlTargets(root)
	var edits []jsonview.Edit

	deleteParentCacheControl := func(parent gjson.Result) bool {
		if !parent.IsObject() {
			return false
		}
		cleaned, err := sjson.Delete(parent.Raw, "cache_control")
		if err != nil || cleaned == parent.Raw {
			return false
		}
		edit, ok := jsonview.NewEdit(parent, cleaned)
		if !ok {
			return false
		}
		edits = append(edits, edit)
		return true
	}

	// 先清理 thinking 块中的非法 cache_control（thinking 块不支持该字段）
	for _, item := range invalidThinking {
		if deleteParentCacheControl(item.parent) {
			logger.LegacyPrintf("service.gateway", "%s", item.log)
		}
	}

	topLevelCount := 0
	if root.Get("cache_control").IsObject() {
		topLevelCount = 1
	}

	count := len(messageTargets) + len(toolTargets) + len(systemTargets) + topLevelCount
	if count > appbilling.MaxCacheControlBlocks {
		// 超限：优先从 tools 中移除，再从 messages 中移除，最后才从 system 中移除。
		remaining := count - appbilling.MaxCacheControlBlocks
		for i := len(toolTargets) - 1; i >= 0 && remaining > 0; i-- {
			if deleteParentCacheControl(toolTargets[i].parent) {
				remaining--
			}
		}
		for _, item := range messageTargets {
			if remaining <= 0 {
				break
			}
			if deleteParentCacheControl(item.parent) {
				remaining--
			}
		}
		for i := len(systemTargets) - 1; i >= 0 && remaining > 0; i-- {
			if deleteParentCacheControl(systemTargets[i].parent) {
				remaining--
			}
		}
	}

	if len(edits) == 0 {
		return body
	}
	if out, ok := jsonview.Apply(body, edits); ok {
		return out
	}
	return body
}

// normalizeCacheControlTTLOrder raises earlier ephemeral breakpoints to 1h when
// a later breakpoint uses 1h. Anthropic processes tools, system, then messages,
// and rejects a ttl=1h breakpoint that follows a 5m one; an omitted ttl means 5m.
// The mimic path adds its own 5m breakpoints to tools and system, so a client
// 1h breakpoint in messages would otherwise turn a valid request into a 400.
//
// Raising keeps the client's choice. Tokens before a 1h breakpoint are already
// written at the 1h rate, so the earlier breakpoints add no cache write cost.
// Requests with a valid order are returned unchanged.
func normalizeCacheControlTTLOrder(body []byte) []byte {
	if len(body) == 0 {
		return body
	}
	root := jsonview.ParseRaw(body)
	_, messageTargets, toolTargets, systemTargets := collectCacheControlTargets(root)
	targets := make([]gjson.Result, 0, len(toolTargets)+len(systemTargets)+len(messageTargets)+1)
	for _, group := range [][]cacheControlTarget{toolTargets, systemTargets, messageTargets} {
		for _, target := range group {
			targets = append(targets, target.cc)
		}
	}
	if cc := root.Get("cache_control"); cc.Exists() {
		targets = append(targets, cc)
	}

	last1h := -1
	for i, target := range targets {
		if target.Get("ttl").String() == cacheTTLTarget1h {
			last1h = i
		}
	}
	if last1h < 0 {
		return body
	}

	var edits []jsonview.Edit
	for _, cc := range targets[:last1h] {
		if cc.Get("type").String() != "ephemeral" || cc.Get("ttl").String() == cacheTTLTarget1h {
			continue
		}
		if rewritten, err := sjson.Set(cc.Raw, "ttl", cacheTTLTarget1h); err == nil && rewritten != cc.Raw {
			if edit, ok := jsonview.NewEdit(cc, rewritten); ok {
				edits = append(edits, edit)
			}
		}
	}
	if out, ok := jsonview.Apply(body, edits); ok {
		return out
	}
	return body
}

// injectAnthropicCacheControlTTL1h 将已有 ephemeral cache_control 块的 ttl 强制写为 1h。
// 仅修改已经存在的 cache_control，不新增缓存断点。
//
// Claude Code compaction requests are written at 5m instead: the conversation is
// replaced by the summary afterwards, so nothing reads the extra tokens again,
// and a 5m breakpoint still reads the prefix the main thread wrote at 1h.
func injectAnthropicCacheControlTTL1h(body []byte) []byte {
	if (bytes.Contains(body, []byte("CRITICAL:")) || bytes.Contains(body, []byte(`\u`))) && isClaudeCodeCompactionRequest(body) {
		return forceEphemeralCacheControlTTL(body, cacheTTLTarget5m)
	}
	return forceEphemeralCacheControlTTL(body, cacheTTLTarget1h)
}

// claudeCodeCompactPreamble opens the compact prompt of Claude Code 2.1.282 in
// its full, partial-from and partial-up-to variants, and no other prompt it sends.
const claudeCodeCompactPreamble = "CRITICAL: Respond with TEXT ONLY. Do NOT call any tools.\n\n"

// Check only the last user and subsequent system prompts. Reset on each
// user instead of allocating a slice for every trailing system message.
func isClaudeCodeCompactionRequest(body []byte) bool {
	var user, matched bool
	jsonview.ParseRaw(body).Get("messages").ForEach(func(_, msg gjson.Result) bool {
		switch msg.Get("role").Str {
		case "user":
			user, matched = true, false
		case "system":
			if !user || matched {
				return true
			}
		default:
			return true
		}
		if !strings.Contains(msg.Raw, "CRITICAL:") && !strings.Contains(msg.Raw, "\\u") {
			return true
		}
		content := msg.Get("content")
		if content.Type == gjson.String {
			matched = strings.HasPrefix(content.Str, claudeCodeCompactPreamble)
		} else if content.IsArray() {
			content.ForEach(func(_, block gjson.Result) bool {
				matched = block.Get("type").Str == "text" && strings.HasPrefix(block.Get("text").Str, claudeCodeCompactPreamble)
				return !matched
			})
		}
		return true
	})
	return matched
}

func forceEphemeralCacheControlTTL(body []byte, ttl string) []byte {
	if len(body) == 0 || ttl == "" {
		return body
	}
	root := jsonview.ParseRaw(body)
	var edits []jsonview.Edit
	collectCC := func(cc gjson.Result) {
		if !cc.Exists() || cc.Get("type").String() != "ephemeral" || cc.Get("ttl").String() == ttl {
			return
		}
		if rewritten, err := sjson.Set(cc.Raw, "ttl", ttl); err == nil && rewritten != cc.Raw {
			if edit, ok := jsonview.NewEdit(cc, rewritten); ok {
				edits = append(edits, edit)
			}
		}
	}

	collectCC(root.Get("cache_control"))

	if system := root.Get("system"); system.IsArray() {
		system.ForEach(func(_, block gjson.Result) bool {
			collectCC(block.Get("cache_control"))
			return true
		})
	}

	if messages := root.Get("messages"); messages.IsArray() {
		messages.ForEach(func(_, msg gjson.Result) bool {
			content := msg.Get("content")
			if !content.IsArray() {
				return true
			}
			content.ForEach(func(_, block gjson.Result) bool {
				collectCC(block.Get("cache_control"))
				return true
			})
			return true
		})
	}

	if tools := root.Get("tools"); tools.IsArray() {
		tools.ForEach(func(_, tool gjson.Result) bool {
			collectCC(tool.Get("cache_control"))
			return true
		})
	}

	if out, ok := jsonview.Apply(body, edits); ok {
		return out
	}
	return body
}
