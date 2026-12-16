package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type jsonFieldRemovalRange struct{ start, end int }

// removeJSONFields performs all selected object-field removals in one lexical
// pass. Repeated sjson.DeleteBytes calls copy the complete request for every
// removed breakpoint, which makes an attacker-controlled cache_control list
// quadratic in both CPU and allocation volume.
func removeJSONFields(body []byte, targets map[string]struct{}) ([]byte, bool) {
	if len(body) == 0 || len(targets) == 0 {
		return body, false
	}
	scanner := jsonFieldRemovalScanner{body: body, targets: targets, seen: make(map[string]struct{}, len(targets))}
	if !scanner.scanValue("", 0) {
		return body, false
	}
	ranges := make([]jsonFieldRemovalRange, 0, len(scanner.ranges))
	for _, r := range scanner.ranges {
		start, end := r.start, r.end
		left := start - 1
		for left >= 0 && isJSONWhitespace(body[left]) {
			left--
		}
		right := end
		for right < len(body) && isJSONWhitespace(body[right]) {
			right++
		}
		switch {
		case right < len(body) && body[right] == ',':
			end = right + 1
		case left >= 0 && body[left] == ',':
			start = left
		}
		ranges = append(ranges, jsonFieldRemovalRange{start: start, end: end})
	}
	if len(ranges) == 0 {
		return body, false
	}
	slices.SortFunc(ranges, func(a, b jsonFieldRemovalRange) int { return a.start - b.start })
	merged := ranges[:0]
	for _, r := range ranges {
		if len(merged) > 0 && r.start <= merged[len(merged)-1].end {
			if r.end > merged[len(merged)-1].end {
				merged[len(merged)-1].end = r.end
			}
			continue
		}
		merged = append(merged, r)
	}
	out := make([]byte, 0, len(body))
	last := 0
	for _, r := range merged {
		out = append(out, body[last:r.start]...)
		last = r.end
	}
	out = append(out, body[last:]...)
	return out, true
}

type jsonFieldRemovalScanner struct {
	body    []byte
	pos     int
	targets map[string]struct{}
	seen    map[string]struct{}
	ranges  []jsonFieldRemovalRange
}

func isJSONWhitespace(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\n' }

func (s *jsonFieldRemovalScanner) skipWhitespace() {
	for s.pos < len(s.body) && isJSONWhitespace(s.body[s.pos]) {
		s.pos++
	}
}

func (s *jsonFieldRemovalScanner) scanString() (int, bool) {
	if s.pos >= len(s.body) || s.body[s.pos] != '"' {
		return s.pos, false
	}
	start := s.pos
	s.pos++
	for s.pos < len(s.body) {
		switch s.body[s.pos] {
		case '\\':
			s.pos += 2
		case '"':
			s.pos++
			return start, s.pos <= len(s.body)
		default:
			s.pos++
		}
	}
	return start, false
}

func joinJSONPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

func (s *jsonFieldRemovalScanner) scanValue(path string, depth int) bool {
	if depth > 256 {
		return false
	}
	s.skipWhitespace()
	if s.pos >= len(s.body) {
		return false
	}
	switch s.body[s.pos] {
	case '"':
		_, ok := s.scanString()
		return ok
	case '{':
		s.pos++
		for {
			s.skipWhitespace()
			if s.pos >= len(s.body) {
				return false
			}
			if s.body[s.pos] == '}' {
				s.pos++
				return true
			}
			keyStart, ok := s.scanString()
			if !ok {
				return false
			}
			var key string
			if err := json.Unmarshal(s.body[keyStart:s.pos], &key); err != nil {
				return false
			}
			s.skipWhitespace()
			if s.pos >= len(s.body) || s.body[s.pos] != ':' {
				return false
			}
			s.pos++
			fieldPath := joinJSONPath(path, key)
			s.skipWhitespace()
			if !s.scanValue(fieldPath, depth+1) {
				return false
			}
			if _, wanted := s.targets[fieldPath]; wanted {
				if _, already := s.seen[fieldPath]; !already {
					s.seen[fieldPath] = struct{}{}
					s.ranges = append(s.ranges, jsonFieldRemovalRange{start: keyStart, end: s.pos})
				}
			}
			s.skipWhitespace()
			if s.pos >= len(s.body) {
				return false
			}
			if s.body[s.pos] == ',' {
				s.pos++
				continue
			}
			if s.body[s.pos] == '}' {
				s.pos++
				return true
			}
			return false
		}
	case '[':
		s.pos++
		index := 0
		for {
			s.skipWhitespace()
			if s.pos >= len(s.body) {
				return false
			}
			if s.body[s.pos] == ']' {
				s.pos++
				return true
			}
			if !s.scanValue(path+"."+strconv.Itoa(index), depth+1) {
				return false
			}
			index++
			s.skipWhitespace()
			if s.pos >= len(s.body) {
				return false
			}
			if s.body[s.pos] == ',' {
				s.pos++
				continue
			}
			if s.body[s.pos] == ']' {
				s.pos++
				return true
			}
			return false
		}
	default:
		start := s.pos
		for s.pos < len(s.body) && !strings.ContainsRune(" \t\r\n,]}", rune(s.body[s.pos])) {
			s.pos++
		}
		return s.pos > start
	}
}
func collectCacheControlPaths(body []byte) (invalidThinking []cacheControlPath, messagePaths []string, toolPaths []string, systemPaths []string) {
	// Borrow only during this synchronous scan. Returned paths/logs own their
	// strings; no result may retain the request body after this function returns.
	view := gatewayprotocol.RequestJSONReadOnlyString(body)
	system := gjson.Get(view, "system")
	if system.IsArray() {
		sysIndex := 0
		system.ForEach(func(_, item gjson.Result) bool {
			if item.Get("cache_control").Exists() {
				path := fmt.Sprintf("system.%d.cache_control", sysIndex)
				if item.Get("type").String() == "thinking" {
					invalidThinking = append(invalidThinking, cacheControlPath{
						path: path,
						log:  "[Warning] Removed illegal cache_control from thinking block in system",
					})
				} else {
					systemPaths = append(systemPaths, path)
				}
			}
			sysIndex++
			return true
		})
	}

	messages := gjson.Get(view, "messages")
	if messages.IsArray() {
		msgIndex := 0
		messages.ForEach(func(_, msg gjson.Result) bool {
			content := msg.Get("content")
			if content.IsArray() {
				contentIndex := 0
				content.ForEach(func(_, item gjson.Result) bool {
					if item.Get("cache_control").Exists() {
						path := fmt.Sprintf("messages.%d.content.%d.cache_control", msgIndex, contentIndex)
						if item.Get("type").String() == "thinking" {
							invalidThinking = append(invalidThinking, cacheControlPath{
								path: path,
								log:  fmt.Sprintf("[Warning] Removed illegal cache_control from thinking block in messages[%d].content[%d]", msgIndex, contentIndex),
							})
						} else {
							messagePaths = append(messagePaths, path)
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

	tools := gjson.Get(view, "tools")
	if tools.IsArray() {
		toolIndex := 0
		tools.ForEach(func(_, tool gjson.Result) bool {
			if tool.Get("cache_control").Exists() {
				toolPaths = append(toolPaths, fmt.Sprintf("tools.%d.cache_control", toolIndex))
			}
			toolIndex++
			return true
		})
	}

	return invalidThinking, messagePaths, toolPaths, systemPaths
}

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

// enforceCacheControlBlockLimit 强制执行 cache_control 块数量限制（最多 4 个）。
// 顶层 cache_control 对象计入该上限且始终保留；超限时优先移除工具断点，
// 再移除 messages 断点，最后才移除 system 断点。
func enforceCacheControlBlockLimit(body []byte) []byte {
	if len(body) == 0 {
		return body
	}

	invalidThinking, messagePaths, toolPaths, systemPaths := collectCacheControlPaths(body)
	deleteTargets := make(map[string]struct{}, len(invalidThinking))
	for _, item := range invalidThinking {
		deleteTargets[item.path] = struct{}{}
		logger.LegacyPrintf("service.gateway", "%s", item.log)
	}

	topLevelCount := 0
	if gjson.GetBytes(body, "cache_control").IsObject() {
		topLevelCount = 1
	}

	count := len(messagePaths) + len(toolPaths) + len(systemPaths) + topLevelCount
	if count > appbilling.MaxCacheControlBlocks {
		// 超限：优先从 tools 中移除，再从 messages 中移除，最后才移除 system。
		remaining := count - appbilling.MaxCacheControlBlocks
		for i := len(toolPaths) - 1; i >= 0 && remaining > 0; i-- {
			deleteTargets[toolPaths[i]] = struct{}{}
			remaining--
		}
		for _, path := range messagePaths {
			if remaining <= 0 {
				break
			}
			deleteTargets[path] = struct{}{}
			remaining--
		}
		for i := len(systemPaths) - 1; i >= 0 && remaining > 0; i-- {
			deleteTargets[systemPaths[i]] = struct{}{}
			remaining--
		}
	}
	if out, modified := removeJSONFields(body, deleteTargets); modified {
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
	_, messagePaths, toolPaths, systemPaths := collectCacheControlPaths(body)
	paths := make([]string, 0, len(toolPaths)+len(systemPaths)+len(messagePaths)+1)
	paths = append(paths, toolPaths...)
	paths = append(paths, systemPaths...)
	paths = append(paths, messagePaths...)
	// A top-level cache_control applies to the last cacheable block.
	if gjson.GetBytes(body, "cache_control").Exists() {
		paths = append(paths, "cache_control")
	}

	last1h := -1
	for i, path := range paths {
		if gjson.GetBytes(body, path+".ttl").String() == cacheTTLTarget1h {
			last1h = i
		}
	}

	out := body
	for _, path := range paths[:last1h+1] {
		cc := gjson.GetBytes(out, path)
		if cc.Get("type").String() != "ephemeral" || cc.Get("ttl").String() == cacheTTLTarget1h {
			continue
		}
		if next, err := sjson.SetBytes(out, path+".ttl", cacheTTLTarget1h); err == nil {
			out = next
		}
	}
	return out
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

// isClaudeCodeCompactionRequest reports whether the last user message is a compact
// prompt. When auto-compaction fires during a tool loop the prompt arrives as a text
// block merged into the user message that carries the tool_result.
func isClaudeCodeCompactionRequest(body []byte) bool {
	return claudeLastUserTextHasPrefix(body, claudeCodeCompactPreamble)
}

// claudeLastUserTextHasPrefix reports whether a text block (or the string content) of
// the last user message starts with any of prefixes.
func claudeLastUserTextHasPrefix(body []byte, prefixes ...string) bool {
	hasPrefix := func(s string) bool {
		for _, p := range prefixes {
			if strings.HasPrefix(s, p) {
				return true
			}
		}
		return false
	}
	var last gjson.Result
	gjson.GetBytes(body, "messages").ForEach(func(_, msg gjson.Result) bool {
		if msg.Get("role").String() == "user" {
			last = msg.Get("content")
		}
		return true
	})
	if last.Type == gjson.String {
		return hasPrefix(last.Str)
	}
	found := false
	last.ForEach(func(_, block gjson.Result) bool {
		found = block.Get("type").String() == "text" && hasPrefix(block.Get("text").String())
		return !found
	})
	return found
}

func forceEphemeralCacheControlTTL(body []byte, ttl string) []byte {
	if len(body) == 0 || ttl == "" {
		return body
	}
	out := body
	var paths []string
	addPath := func(path string, value gjson.Result) {
		cc := value.Get("cache_control")
		if !cc.Exists() || cc.Get("type").String() != "ephemeral" {
			return
		}
		if cc.Get("ttl").String() == ttl {
			return
		}
		paths = append(paths, path+".cache_control.ttl")
	}

	if topCC := gjson.GetBytes(body, "cache_control"); topCC.Exists() && topCC.Get("type").String() == "ephemeral" && topCC.Get("ttl").String() != ttl {
		paths = append(paths, "cache_control.ttl")
	}

	system := gjson.GetBytes(body, "system")
	if system.IsArray() {
		idx := -1
		system.ForEach(func(_, block gjson.Result) bool {
			idx++
			addPath(fmt.Sprintf("system.%d", idx), block)
			return true
		})
	}

	messages := gjson.GetBytes(body, "messages")
	if messages.IsArray() {
		msgIdx := -1
		messages.ForEach(func(_, msg gjson.Result) bool {
			msgIdx++
			content := msg.Get("content")
			if !content.IsArray() {
				return true
			}
			contentIdx := -1
			content.ForEach(func(_, block gjson.Result) bool {
				contentIdx++
				addPath(fmt.Sprintf("messages.%d.content.%d", msgIdx, contentIdx), block)
				return true
			})
			return true
		})
	}

	tools := gjson.GetBytes(body, "tools")
	if tools.IsArray() {
		idx := -1
		tools.ForEach(func(_, tool gjson.Result) bool {
			idx++
			addPath(fmt.Sprintf("tools.%d", idx), tool)
			return true
		})
	}

	for _, path := range paths {
		if next, err := sjson.SetBytes(out, path, ttl); err == nil {
			out = next
		}
	}
	return out
}
