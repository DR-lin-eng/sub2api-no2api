package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"regexp"
	"strings"
)

// Only identifiers supplied by the upstream error select a rejected item.
var openAIInvalidEncryptedItemIDPattern = regexp.MustCompile(`(?i)\bfor\s+item(?:(?:_id|\s+id)\b)?(?:\s*[:=]\s*|\s+)["']?([a-zA-Z0-9][a-zA-Z0-9_-]*)["']?`)

func invalidEncryptedScope(c *gin.Context, account *domain.Account, body []byte) openaiws.InvalidEncryptedScope {
	session := explicitOpenAIRequestSessionID(c, body)
	if session == "" {
		session = deriveClaudeCodeMetadataRequestSessionSeed(c, body)
	}
	return invalidEncryptedScopeForSession(c, account, session, body)
}

func invalidEncryptedScopeForSession(c *gin.Context, account *domain.Account, session string, body []byte) openaiws.InvalidEncryptedScope {
	scope := openaiws.InvalidEncryptedScope{APIKeyID: gatewayprotocol.GetAPIKeyIDFromContext(c), GroupID: openaiws.GetOpenAIGroupIDFromContext(c)}
	if account != nil {
		scope.AccountID = account.ID
	}
	thread := codexInboundHeaderValue(c, "thread-id", "thread_id")
	if thread == "" {
		thread = codexBodyMetadataValue(body, "thread_id", "thread-id")
	}
	if session != "" || thread != "" {
		scope.Session = openAIEncryptedContentDigest(session + "\x00" + thread)
	}
	return scope
}

func (s *OpenAIGatewayService) markInvalidEncrypted(scope openaiws.InvalidEncryptedScope, digests []string, targeted bool) {
	if s == nil || scope.APIKeyID <= 0 || scope.AccountID <= 0 || len(digests) == 0 {
		return
	}
	if targeted {
		scope.Session = ""
	} else if scope.Session == "" {
		return
	}
	store := s.invalidEncryptedLineage.Load()
	if store == nil {
		created := &openaiws.InvalidEncryptedLineage{}
		if s.invalidEncryptedLineage.CompareAndSwap(nil, created) {
			store = created
		} else {
			store = s.invalidEncryptedLineage.Load()
		}
	}
	store.Mark(scope, digests, s.OpenAIWSSessionStickyTTL())
}

func (s *OpenAIGatewayService) stripKnownInvalidEncrypted(c *gin.Context, account *domain.Account, body []byte, scope openaiws.InvalidEncryptedScope) []byte {
	if s == nil || account == nil || !account.IsOpenAI() || codexContinuationRecoveryForbidden(c) {
		return body
	}
	store := s.invalidEncryptedLineage.Load()
	if store == nil {
		return body
	}
	if scope.APIKeyID == 0 {
		scope = invalidEncryptedScope(c, account, body)
	}
	invalid := store.Get(scope)
	if len(invalid) == 0 {
		return body
	}
	if next, count, err := stripOpenAIInvalidEncryptedContentRaw(body, invalid); err == nil && count > 0 {
		return next
	}
	return body
}

// Generic errors remain pending until the terminal event can identify an item.
// This prevents an early generic frame from invalidating healthy siblings.
type openAIInvalidEncryptedTurnTracker struct {
	service   *OpenAIGatewayService
	scope     openaiws.InvalidEncryptedScope
	c         *gin.Context
	account   *domain.Account
	session   string
	scopeBody []byte
	payload   []byte
	pending   []string
	targeted  bool
}

func (t *openAIInvalidEncryptedTurnTracker) record(message string) {
	if t == nil || t.targeted {
		return
	}
	digests, targeted := collectOpenAIEncryptedContentDigestsForErrorRaw(t.payload, message)
	if len(digests) == 0 {
		return
	}
	if t.scope.APIKeyID == 0 {
		if t.session != "" {
			t.scope = invalidEncryptedScopeForSession(t.c, t.account, t.session, t.payload)
		} else {
			t.scope = invalidEncryptedScope(t.c, t.account, t.scopeBody)
		}
	}
	if targeted {
		t.service.markInvalidEncrypted(t.scope, digests, true)
		t.targeted = true
		t.pending = nil
	} else if len(t.pending) == 0 {
		t.pending = digests
	}
}

func (t *openAIInvalidEncryptedTurnTracker) observe(payload []byte) {
	if t == nil {
		return
	}
	code := gatewayprotocol.OpenAIStreamFailedEventErrorCode(payload)
	message := extractOpenAISSEErrorMessage(payload)
	if code == "invalid_encrypted_content" || (code == "thinking_signature_invalid" && strings.Contains(message, "encrypted content")) {
		t.record(message)
	}
}

func (t *openAIInvalidEncryptedTurnTracker) flush() {
	if t != nil && !t.targeted && len(t.pending) > 0 {
		t.service.markInvalidEncrypted(t.scope, t.pending, false)
	}
}

func extractOpenAIInvalidEncryptedItemIDs(errMessage string) []string {
	matches := openAIInvalidEncryptedItemIDPattern.FindAllStringSubmatch(errMessage, 32)
	if len(matches) == 0 {
		return nil
	}
	ids := make([]string, 0, len(matches))
	seen := make(map[string]struct{}, len(matches))
	for _, match := range matches {
		id := match[1]
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func openAIEncryptedContentDigest(encrypted string) string {
	sum := sha256.Sum256([]byte(encrypted))
	return hex.EncodeToString(sum[:])
}

// openAIEncryptedLineageItemType 限定 lineage 覆盖的项类型，与剥离端
// sanitizeEncryptedReasoningInputItem 能处理的类型对称；其他类型即使携带
// encrypted_content 也不收摘要，避免记入永远剥不掉的摘要后每轮空转解码。

func openAIEncryptedLineageItemType(itemType string) bool {
	switch strings.TrimSpace(itemType) {
	case "reasoning", "compaction", "compaction_summary":
		return true
	default:
		return false
	}
}

// collectOpenAIEncryptedContentDigestsRaw 收集 input 中 lineage 覆盖类型所携
// 密文的摘要。payload 须遵守 replay 所有权不变式（零拷贝视图解析）。

func collectOpenAIEncryptedContentDigestsForErrorRaw(payload []byte, errMessage string) ([]string, bool) {
	if len(payload) == 0 {
		return nil, false
	}
	raw := jsonview.ParseRaw(payload).Raw
	input := gjson.Get(raw, "input")
	if !input.Exists() {
		return nil, false
	}
	candidateIDs := extractOpenAIInvalidEncryptedItemIDs(errMessage)
	var targetItemIDs map[string]struct{}
	if len(candidateIDs) > 0 {
		targetItemIDs = make(map[string]struct{}, len(candidateIDs))
		for _, id := range candidateIDs {
			targetItemIDs[id] = struct{}{}
		}
	}

	var allDigests []string
	var matchedDigests []string
	seenAll := make(map[string]struct{})
	seenMatched := make(map[string]struct{})
	appendItem := func(item gjson.Result) {
		if !openAIEncryptedLineageItemType(item.Get("type").String()) {
			return
		}
		encrypted := item.Get("encrypted_content")
		if encrypted.Type != gjson.String || encrypted.String() == "" {
			return
		}
		digest := openAIEncryptedContentDigest(encrypted.String())
		if _, dup := seenAll[digest]; !dup {
			seenAll[digest] = struct{}{}
			allDigests = append(allDigests, digest)
		}
		if len(targetItemIDs) > 0 {
			if _, ok := targetItemIDs[strings.TrimSpace(item.Get("id").String())]; ok {
				if _, dup := seenMatched[digest]; !dup {
					seenMatched[digest] = struct{}{}
					matchedDigests = append(matchedDigests, digest)
				}
			}
		}
	}
	if input.IsArray() {
		input.ForEach(func(_, item gjson.Result) bool {
			appendItem(item)
			return true
		})
	} else if input.IsObject() {
		appendItem(input)
	}
	if len(matchedDigests) > 0 {
		return matchedDigests, true
	}
	if len(allDigests) == 0 {
		return nil, false
	}
	hasPreviousResponseID := strings.TrimSpace(gjson.Get(raw, "previous_response_id").String()) != ""
	unambiguousSingle := len(allDigests) == 1 && len(targetItemIDs) == 0 && !hasPreviousResponseID
	return allDigests, unambiguousSingle
}

func openAIEncryptedDigestSet(digests []string) map[string]struct{} {
	set := make(map[string]struct{}, len(digests))
	for _, digest := range digests {
		if digest != "" {
			set[digest] = struct{}{}
		}
	}
	return set
}

// stripOpenAIInvalidEncryptedContentItems 剥离 input 中摘要命中 invalid 的密文
// 项，剥离语义与 trimOpenAIEncryptedReasoningItems 对齐：reasoning 仅剥
// encrypted_content（连带 content:null 清理与空骨架删除），compaction/
// compaction_summary 整项删除。返回被改写的项数。

func stripOpenAIInvalidEncryptedContentItems(reqBody map[string]any, invalid map[string]struct{}) int {
	if len(reqBody) == 0 || len(invalid) == 0 {
		return 0
	}
	inputValue, has := reqBody["input"]
	if !has {
		return 0
	}
	stripped := 0
	stripItem := func(item any) (next any, changed bool, keep bool) {
		inputItem, ok := item.(map[string]any)
		if !ok {
			return item, false, true
		}
		encrypted, ok := inputItem["encrypted_content"].(string)
		if !ok || encrypted == "" {
			return item, false, true
		}
		if _, hit := invalid[openAIEncryptedContentDigest(encrypted)]; !hit {
			return item, false, true
		}
		return sanitizeEncryptedReasoningInputItem(item)
	}
	switch input := inputValue.(type) {
	case []any:
		filtered := input[:0]
		for _, item := range input {
			nextItem, changed, keep := stripItem(item)
			if changed {
				stripped++
			}
			if !keep {
				continue
			}
			filtered = append(filtered, nextItem)
		}
		if stripped == 0 {
			return 0
		}
		if len(filtered) == 0 {
			delete(reqBody, "input")
			return stripped
		}
		reqBody["input"] = filtered
		return stripped
	case []map[string]any:
		filtered := input[:0]
		for _, item := range input {
			nextItem, changed, keep := stripItem(item)
			if changed {
				stripped++
			}
			if !keep {
				continue
			}
			nextMap, ok := nextItem.(map[string]any)
			if !ok {
				filtered = append(filtered, item)
				continue
			}
			filtered = append(filtered, nextMap)
		}
		if stripped == 0 {
			return 0
		}
		if len(filtered) == 0 {
			delete(reqBody, "input")
			return stripped
		}
		reqBody["input"] = filtered
		return stripped
	case map[string]any:
		nextItem, changed, keep := stripItem(input)
		if !changed {
			return 0
		}
		if !keep {
			delete(reqBody, "input")
			return 1
		}
		nextMap, ok := nextItem.(map[string]any)
		if !ok {
			return 0
		}
		reqBody["input"] = nextMap
		return 1
	default:
		return 0
	}
}

// openAIRawPayloadHasInvalidEncryptedContent 探测 raw payload 是否携带命中
// invalid 摘要的密文项；零命中的常态路径不做任何改写。payload 须遵守 replay
// 所有权不变式（零拷贝视图解析）。

func openAIRawPayloadHasInvalidEncryptedContent(payload []byte, invalid map[string]struct{}) bool {
	if len(payload) == 0 || len(invalid) == 0 {
		return false
	}
	input := gjson.Get(jsonview.ParseRaw(payload).Raw, "input")
	if !input.Exists() {
		return false
	}
	hit := false
	checkItem := func(item gjson.Result) bool {
		encrypted := item.Get("encrypted_content")
		if encrypted.Type != gjson.String || encrypted.String() == "" {
			return false
		}
		_, matched := invalid[openAIEncryptedContentDigest(encrypted.String())]
		return matched
	}
	if input.IsArray() {
		input.ForEach(func(_, item gjson.Result) bool {
			if checkItem(item) {
				hit = true
				return false
			}
			return true
		})
		return hit
	}
	if input.IsObject() {
		return checkItem(input)
	}
	return false
}

// stripOpenAIInvalidEncryptedContentRaw rewrites only matching items. Raw
// siblings, tool payloads and media are copied once without JSON decoding.
func stripOpenAIInvalidEncryptedContentRaw(payload []byte, invalid map[string]struct{}) ([]byte, int, error) {
	if !openAIRawPayloadHasInvalidEncryptedContent(payload, invalid) {
		return payload, 0, nil
	}
	input := jsonview.ParseRaw(payload).Get("input")
	if !input.IsArray() && !input.IsObject() {
		return payload, 0, nil
	}
	stripped := 0
	var parts []string
	size := 0
	var rewriteErr error
	appendItem := func(item gjson.Result) bool {
		raw := item.Raw
		encrypted := item.Get("encrypted_content")
		if openAIEncryptedLineageItemType(item.Get("type").Str) && encrypted.Type == gjson.String && encrypted.Str != "" {
			if _, matched := invalid[openAIEncryptedContentDigest(encrypted.Str)]; matched {
				var decoded map[string]any
				if err := gatewayprotocol.DecodeOpenAIRequestObject([]byte(raw), &decoded); err != nil {
					rewriteErr = err
					return false
				}
				next, changed, keep := sanitizeEncryptedReasoningInputItem(decoded)
				if changed {
					stripped++
					if !keep {
						return true
					}
					encoded, err := gatewayprotocol.MarshalOpenAIUpstreamJSON(next)
					if err != nil {
						rewriteErr = err
						return false
					}
					raw = string(encoded)
				}
			}
		}
		parts = append(parts, raw)
		size += len(raw)
		return true
	}
	if input.IsArray() {
		input.ForEach(func(_, item gjson.Result) bool { return appendItem(item) })
	} else {
		appendItem(input)
	}
	if rewriteErr != nil {
		return payload, 0, rewriteErr
	}
	if stripped == 0 {
		return payload, 0, nil
	}
	if input.Index <= 0 || input.Index+len(input.Raw) > len(payload) {
		return payload, 0, fmt.Errorf("invalid input JSON range")
	}
	array := input.IsArray() || len(parts) == 0
	replacementSize := size
	if array {
		replacementSize += 2 + max(0, len(parts)-1)
	}
	out := make([]byte, 0, len(payload)-len(input.Raw)+replacementSize)
	out = append(out, payload[:input.Index]...)
	if array {
		out = append(out, '[')
	}
	for i, part := range parts {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, part...)
	}
	if array {
		out = append(out, ']')
	}
	out = append(out, payload[input.Index+len(input.Raw):]...)
	return out, stripped, nil
}
