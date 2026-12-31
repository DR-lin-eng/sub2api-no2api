package protocol

import (
	"bytes"
	"cmp"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	opsOpenAISafetyKey           = "ops_openai_safety"
	maxOpenAIRefusalDeltaMessage = 1024
)

// OpenAISafetyMark carries upstream evidence for a non-cyber OpenAI model
// safety/policy rejection or structured LLM refusal (e.g. invalid_prompt,
// content_policy_violation, content_filter, response.incomplete with
// moderation/content_filter, message.refusal, response.refusal.done).
type OpenAISafetyMark struct {
	UpstreamStatus    int
	ErrorType         string
	Code              string
	Category          string
	Message           string
	Body              string
	UpstreamRequestID string

	accumulatingDeltaRefusal bool
	remaining                int
}

// Store an immutable snapshot for readers. Accumulate only bounded refusal
// text, and let a final structured event replace an incomplete snapshot.
func MarkOpsOpenAISafety(c *gin.Context, mark OpenAISafetyMark) {
	if c == nil || GetOpsCyberPolicy(c) != nil {
		return
	}
	delta := mark.ErrorType == "delta_refusal"
	if prev := GetOpsOpenAISafety(c); prev != nil {
		if !prev.accumulatingDeltaRefusal || mark.Code != "refusal" {
			return
		}
		if delta {
			if prev.remaining == 0 || mark.Message == "" {
				return
			}
			next := *prev
			fragment := auditTrimRunes(mark.Message, prev.remaining)
			next.Message += fragment
			next.remaining -= utf8.RuneCountInString(fragment)
			c.Set(opsOpenAISafetyKey, &next)
			return
		}
		if mark.UpstreamRequestID == "" {
			mark.UpstreamRequestID = prev.UpstreamRequestID
		}
	}
	mark.ErrorType = strings.TrimSpace(mark.ErrorType)
	mark.Code = strings.TrimSpace(mark.Code)
	mark.Category = cmp.Or(strings.TrimSpace(mark.Category), domain.ContentModerationActionOpenAISafety)
	if delta {
		mark.ErrorType = "refusal"
		mark.accumulatingDeltaRefusal = true
		mark.Message = strings.Clone(auditTrimRunes(strings.TrimLeft(mark.Message, "\r\n"), maxOpenAIRefusalDeltaMessage))
		mark.remaining = maxOpenAIRefusalDeltaMessage - utf8.RuneCountInString(mark.Message)
	} else {
		mark.Message = strings.Clone(auditTrimRunes(strings.TrimSpace(mark.Message), domain.MaxFlaggedModerationExcerptRunes))
	}
	mark.Body = strings.TrimSpace(mark.Body)
	mark.UpstreamRequestID = strings.TrimSpace(mark.UpstreamRequestID)
	c.Set(opsOpenAISafetyKey, &mark)
}

// GetOpsOpenAISafety returns the OpenAI safety mark if present on c.
func GetOpsOpenAISafety(c *gin.Context) *OpenAISafetyMark {
	if c == nil {
		return nil
	}
	if v, ok := c.Get(opsOpenAISafetyKey); ok {
		if m, ok := v.(*OpenAISafetyMark); ok && m != nil {
			return m
		}
	}
	return nil
}

// ClearOpsOpenAISafety clears the OpenAI safety mark after a WS turn completes.
func ClearOpsOpenAISafety(c *gin.Context) {
	if c == nil {
		return
	}
	c.Set(opsOpenAISafetyKey, (*OpenAISafetyMark)(nil))
}

var openAISafetyRefusalMessageMarkers = []string{
	"flagged as potentially violating our usage policy",
	"violating our usage policy",
	"violates our usage policy",
	"violate our usage policy",
	"violate anthropic's usage policy",
	"violates anthropic's usage policy",
	"violating anthropic's usage policy",
	"rejected by the safety system",
	"as a result of our safety system",
	"blocked by our safety systems",
	"rejected by our safety systems",
	"flagged by our safety systems",
	"content management policy",
	"blocked by content filtering policy",
	"safeguards flagged this",
}

var openAISafetyInvalidPromptMessageMarkers = []string{
	"flagged as potentially violating",
	"usage policy violation",
	"violating our usage policies",
	"violates our usage policies",
	"violate our usage policies",
	"limited access to this content for safety reasons",
	"flagged by our safety system",
	"blocked by our safety system",
	"rejected by our safety system",
	"prompt was flagged",
	"request was flagged",
	"content policy",
	"safety policy",
}

func isOpenAIInvalidPromptSafetyMessage(lowerMsg string) bool {
	if lowerMsg == "" {
		return false
	}
	for _, marker := range openAISafetyRefusalMessageMarkers {
		if strings.Contains(lowerMsg, marker) {
			return true
		}
	}
	for _, marker := range openAISafetyInvalidPromptMessageMarkers {
		if strings.Contains(lowerMsg, marker) {
			return true
		}
	}
	return false
}

func isOpenAIInvalidPromptMessageFallback(lowerMsg string) bool {
	return strings.HasPrefix(lowerMsg, "invalid prompt:") ||
		strings.Contains(lowerMsg, "flagged as potentially violating") ||
		strings.Contains(lowerMsg, "limited access to this content for safety reasons")
}

// IsOpenAIRefusalStreamEvent reports whether a Responses SSE/WS event may carry
// a structured model refusal item/part so callers can invoke safety detection
// without scanning ordinary token delta frames.
func IsOpenAIRefusalStreamEvent(eventType string, payload []byte) bool {
	switch eventType {
	case "response.refusal.done",
		"response.content_part.done",
		"response.output_item.done",
		"response.completed",
		"response.done":
		return bytes.Contains(payload, claudeRefusalMarkerBytes)
	default:
		return false
	}
}

// MarkChatStreamSafety uses the existing SSE line without a []byte allocation
// for ordinary text deltas. A non-null finish reason can occur in any choice.
func MarkChatStreamSafety(c *gin.Context, payload, id string) {
	if !hasRefusalValue(payload) && !strings.Contains(payload, "error") &&
		!hasChatFinishReason(payload) {
		return
	}
	MarkOpenAIUpstreamSafetyEvent(c, http.StatusOK, []byte(payload), id)
}

func hasChatFinishReason(payload string) bool {
	for {
		_, rest, ok := strings.Cut(payload, "finish_reason\"")
		if !ok {
			return false
		}
		rest = strings.TrimSpace(rest)
		if len(rest) > 0 && rest[0] == ':' {
			rest = strings.TrimSpace(rest[1:])
			if len(rest) > 0 && rest[0] == '"' {
				return true
			}
		}
		payload = rest
	}
}

// Structured checks below distinguish actual rejections from plain text.
func payloadHasOpenAI200SafetyMarker(payload []byte) bool {
	return hasRefusalValue(RequestJSONReadOnlyString(payload)) || bytes.Contains(payload, []byte("error")) ||
		bytes.Contains(payload, []byte("incomplete_details")) || hasChatFinishReason(RequestJSONReadOnlyString(payload))
}

func extractResponsesMessageItemRefusal(item gjson.Result) (string, bool) {
	if !item.Exists() || !item.IsObject() {
		return "", false
	}
	if itemType := strings.ToLower(strings.TrimSpace(item.Get("type").String())); itemType != "" && itemType != "message" {
		return "", false
	}
	content := item.Get("content")
	if !content.IsArray() {
		return "", false
	}
	var refusalText string
	matched := false
	content.ForEach(func(_, part gjson.Result) bool {
		if strings.EqualFold(strings.TrimSpace(part.Get("type").String()), "refusal") {
			matched = true
			refusalText = strings.TrimSpace(part.Get("refusal").String())
			if refusalText == "" {
				refusalText = strings.TrimSpace(part.Get("text").String())
			}
			if refusalText == "" {
				refusalText = "Model declined request (type=refusal)"
			}
			return false
		}
		return true
	})
	return refusalText, matched
}

func detectOpenAIResponsesStructuredRefusal(eventType string, payload []byte) (string, bool) {
	if !bytes.Contains(payload, claudeRefusalMarkerBytes) {
		return "", false
	}
	switch eventType {
	case "response.refusal.done":
		txt := strings.TrimSpace(gjson.GetBytes(payload, "refusal").String())
		if txt == "" {
			txt = "Model declined request (response.refusal.done)"
		}
		return txt, true
	case "response.content_part.done":
		part := jsonview.ParseRaw(payload).Get("part")
		if strings.EqualFold(strings.TrimSpace(part.Get("type").String()), "refusal") {
			txt := strings.TrimSpace(part.Get("refusal").String())
			if txt == "" {
				txt = strings.TrimSpace(part.Get("text").String())
			}
			if txt == "" {
				txt = "Model declined request (part.type=refusal)"
			}
			return txt, true
		}
	case "response.output_item.done":
		if txt, ok := extractResponsesMessageItemRefusal(jsonview.ParseRaw(payload).Get("item")); ok {
			return txt, true
		}
	}

	paths := [2]string{"output", "response.output"}
	if strings.HasPrefix(eventType, "response.") {
		paths[0], paths[1] = paths[1], paths[0]
	}
	for _, outputPath := range paths {
		output := jsonview.ParseRaw(payload).Get(outputPath)
		if !output.IsArray() {
			continue
		}
		var foundText string
		matched := false
		output.ForEach(func(_, item gjson.Result) bool {
			if txt, ok := extractResponsesMessageItemRefusal(item); ok {
				matched = true
				foundText = txt
				return false
			}
			return true
		})
		if matched {
			return foundText, true
		}
	}
	return "", false
}

func isImageSafetyFinishReason(finishReason string) bool {
	switch strings.ToUpper(strings.TrimSpace(finishReason)) {
	case "IMAGE_SAFETY", "IMAGE_PROHIBITED_CONTENT", "IMAGE_RECITATION":
		return true
	default:
		return false
	}
}

func isCompatSafetyFinishReason(finishReason string) bool {
	switch strings.ToUpper(strings.TrimSpace(finishReason)) {
	case "CONTENT_FILTER", "SAFETY", "PROHIBITED_CONTENT", "BLOCKLIST", "SPII":
		return true
	default:
		return false
	}
}

// DetectOpenAIUpstreamSafetyRefusal checks whether an OpenAI/compatible upstream
// payload represents a deterministic safety/usage-policy rejection or structured
// LLM refusal other than cyber_policy. It avoids parameter-validation errors
// (such as invalid_prompt_cache_key or 400s carrying error.param unless code is
// an explicit content-filter code).
func DetectOpenAIUpstreamSafetyRefusal(statusCode int, payload []byte) (hit bool, errType string, code string, category string, message string) {
	if len(payload) == 0 {
		return false, "", "", "", ""
	}
	if statusCode == http.StatusOK && !payloadHasOpenAI200SafetyMarker(payload) {
		return false, "", "", "", ""
	}
	if statusCode != http.StatusOK || bytes.Contains(payload, []byte("error")) || bytes.Contains(payload, []byte("\\u00")) {
		if cyberHit, _, _ := DetectOpenAICyberPolicy(payload); cyberHit {
			return false, "", "", "", ""
		}
	}

	// 1. Responses API incomplete due to content_filter / moderation.
	var incompleteReason string
	if statusCode != http.StatusOK || bytes.Contains(payload, []byte("incomplete_details")) {
		incompleteReason = strings.TrimSpace(gjson.GetBytes(payload, "incomplete_details.reason").String())
		if incompleteReason == "" {
			incompleteReason = strings.TrimSpace(gjson.GetBytes(payload, "response.incomplete_details.reason").String())
		}
	}
	if isImageSafetyFinishReason(incompleteReason) {
		norm := strings.ToLower(incompleteReason)
		return true, "response_incomplete", norm, domain.ContentModerationActionImageSafety, "Image generation filtered by upstream " + norm
	}
	if strings.EqualFold(incompleteReason, "content_filter") || strings.EqualFold(incompleteReason, "moderation") {
		norm := strings.ToLower(incompleteReason)
		return true, "response_incomplete", norm, domain.ContentModerationActionOpenAISafety + ":" + norm, "Response incomplete due to " + norm
	}

	eventType := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "type").String()))

	// 2. Responses API structured LLM refusal (output content part type=="refusal" / response.refusal.done).
	if refusalMsg, ok := detectOpenAIResponsesStructuredRefusal(eventType, payload); ok {
		return true, "refusal", "refusal", domain.ContentModerationActionOpenAISafety + ":refusal", refusalMsg
	}

	// 3. Chat Completions finish_reason == content_filter / refusal / safety or message.refusal / delta.refusal.
	choices := jsonview.ParseRaw(payload).Get("choices")
	if choices.IsArray() {
		var (
			matchedType string
			matchedCode string
			matchedCat  string
			matchedMsg  string
		)
		choices.ForEach(func(_, ch gjson.Result) bool {
			if msgRefusal := ch.Get("message.refusal"); msgRefusal.Type == gjson.String {
				if txt := strings.TrimSpace(msgRefusal.String()); txt != "" {
					matchedType = "refusal"
					matchedCode = "refusal"
					matchedCat = domain.ContentModerationActionOpenAISafety + ":refusal"
					matchedMsg = txt
					return false
				}
			}
			if deltaRefusal := ch.Get("delta.refusal"); deltaRefusal.Type == gjson.String {
				if raw := deltaRefusal.String(); strings.TrimSpace(raw) != "" {
					matchedType = "delta_refusal"
					matchedCode = "refusal"
					matchedCat = domain.ContentModerationActionOpenAISafety + ":refusal"
					matchedMsg = raw
					return false
				}
			}
			fr := strings.TrimSpace(ch.Get("finish_reason").String())
			if strings.EqualFold(fr, "refusal") {
				txt := cmp.Or(
					strings.TrimSpace(ch.Get("message.content").String()),
					strings.TrimSpace(ch.Get("delta.content").String()),
					"Model declined request (finish_reason=refusal)",
				)
				matchedType = "refusal"
				matchedCode = "refusal"
				matchedCat = domain.ContentModerationActionOpenAISafety + ":refusal"
				matchedMsg = txt
				return false
			}
			if isImageSafetyFinishReason(fr) {
				norm := strings.ToLower(fr)
				matchedType = domain.ContentModerationActionImageSafety
				matchedCode = norm
				matchedCat = domain.ContentModerationActionImageSafety
				matchedMsg = "Image generation filtered by upstream " + norm
				return false
			}
			if isCompatSafetyFinishReason(fr) {
				matchedType = "content_filter"
				matchedCode = "content_filter"
				matchedCat = domain.ContentModerationActionOpenAISafety + ":content_filter"
				matchedMsg = "Response filtered by upstream " + strings.ToLower(fr)
				return false
			}
			return true
		})
		if matchedCode != "" {
			return true, matchedType, matchedCode, matchedCat, matchedMsg
		}
	}

	// 4. HTTP 400/403 or SSE/WS response.failed / error frames.
	root := jsonview.ParseRaw(payload)
	topErr, respErr := root.Get("error"), root.Get("response.error")
	isErrorFrame := eventType == "response.failed" || eventType == "error" || topErr.Type != gjson.Null || respErr.Type != gjson.Null
	isEligibleStatus := statusCode == http.StatusBadRequest ||
		statusCode == http.StatusForbidden ||
		(statusCode == http.StatusOK && isErrorFrame)
	if !isEligibleStatus {
		return false, "", "", "", ""
	}

	var topCode, topParam string
	if eventType == "error" || (statusCode != http.StatusOK && !topErr.IsObject()) {
		topCode = strings.TrimSpace(root.Get("code").String())
		topParam = strings.TrimSpace(root.Get("param").String())
	}
	rawType := cmp.Or(
		strings.TrimSpace(topErr.Get("type").String()),
		strings.TrimSpace(respErr.Get("type").String()),
	)
	rawCode := cmp.Or(
		strings.TrimSpace(topErr.Get("code").String()), strings.TrimSpace(respErr.Get("code").String()), topCode,
	)
	rawParam := cmp.Or(
		strings.TrimSpace(topErr.Get("param").String()), strings.TrimSpace(respErr.Get("param").String()), topParam,
	)
	msg := upstreamSafetyMessage(payload)

	lowerCode := strings.ToLower(rawCode)
	lowerType := strings.ToLower(rawType)

	switch lowerCode {
	case "invalid_api_key", "account_deactivated", "account_disabled", "token_expired", "token_revoked",
		"rate_limit_exceeded", "insufficient_quota", "insufficient_balance", "invalid_function_parameters", "context_length_exceeded":
		return false, "", "", "", ""
	}
	// Exact match for invalid_prompt so invalid_prompt_cache_key never matches.
	switch {
	case isImageSafetyFinishReason(lowerCode) || (lowerType == "image_generation_user_error" &&
		(lowerCode == "moderation_blocked" || lowerCode == "content_policy_violation" || lowerCode == "content_filter")):
		return true, rawType, rawCode, domain.ContentModerationActionImageSafety, msg
	case lowerCode == "moderation_blocked":
		return true, rawType, rawCode, domain.ContentModerationActionOpenAISafety + ":moderation_blocked", msg
	case lowerCode == "content_filter" || lowerCode == "contentfilter" || strings.Contains(lowerCode, "content_filter"):
		return true, rawType, rawCode, domain.ContentModerationActionOpenAISafety + ":content_filter", msg
	case lowerCode == "content_policy_violation" ||
		lowerType == "content_policy_violation" ||
		strings.Contains(lowerCode, "content_policy") ||
		strings.Contains(lowerCode, "policy_violation") ||
		strings.Contains(lowerCode, "safety_violation") ||
		strings.Contains(lowerCode, "responsibleaipolicyviolation"):
		return true, rawType, cmp.Or(rawCode, rawType), domain.ContentModerationActionOpenAISafety + ":content_policy", msg
	}

	// Conservative message fallback: only on 400 / response.failed / error without error.param.
	lowerMsg := strings.ToLower(msg)
	if rawParam != "" || isNonContentPolicyUpstreamError(lowerMsg) {
		return false, "", "", "", ""
	}
	if lowerCode == "invalid_prompt" || lowerType == "invalid_prompt" {
		if !isOpenAIInvalidPromptSafetyMessage(lowerMsg) {
			return false, "", "", "", ""
		}
		return true, rawType, cmp.Or(rawCode, "invalid_prompt"), domain.ContentModerationInvalidPromptCategory, msg
	}
	if lowerType == "refusal" || lowerCode == "refusal" {
		return true, rawType, "refusal", domain.ContentModerationActionOpenAISafety + ":refusal", msg
	}
	if lowerType == "policy_error" && isPolicyErrorContentSafetyMessage(lowerMsg) {
		return true, rawType, cmp.Or(rawCode, rawType), domain.ContentModerationActionOpenAISafety + ":content_policy", msg
	}
	if msg == "" {
		return false, "", "", "", ""
	}
	if statusCode != http.StatusBadRequest && eventType != "response.failed" && eventType != "error" {
		return false, "", "", "", ""
	}
	if isOpenAIInvalidPromptMessageFallback(lowerMsg) && isOpenAIInvalidPromptSafetyMessage(lowerMsg) {
		return true, rawType, cmp.Or(rawCode, "invalid_prompt"), domain.ContentModerationInvalidPromptCategory, msg
	}
	for _, marker := range openAISafetyRefusalMessageMarkers {
		if strings.Contains(lowerMsg, marker) {
			return true, rawType, rawCode, domain.ContentModerationActionOpenAISafety, msg
		}
	}
	return false, "", "", "", ""
}

// MarkOpenAIUpstreamSafetyEvent detects and marks a non-cyber OpenAI upstream
// safety rejection or structured LLM refusal on c. Returns true when marked.
func MarkOpenAIUpstreamSafetyEvent(c *gin.Context, statusCode int, payload []byte, upstreamRequestID string) bool {
	hit, errType, code, category, msg := DetectOpenAIUpstreamSafetyRefusal(statusCode, payload)
	if !hit {
		return false
	}
	if existing := GetOpsOpenAISafety(c); existing != nil && (!existing.accumulatingDeltaRefusal || (errType == "delta_refusal" && existing.remaining == 0)) {
		return true
	}
	MarkOpsOpenAISafety(c, OpenAISafetyMark{
		UpstreamStatus:    statusCode,
		ErrorType:         errType,
		Code:              code,
		Category:          category,
		Message:           msg,
		Body:              boundedAuditBody(payload),
		UpstreamRequestID: upstreamRequestID,
	})
	return true
}

// MarkOpenAIResponsesStructRefusal inspects an assembled apicompat.ResponsesResponse
// (used by non-stream Responses->ChatCompletions and Responses->Anthropic bridges)
// for output content parts of type=="refusal" and marks OpenAISafety on c.
func MarkOpenAIResponsesStructRefusal(c *gin.Context, resp *apicompat.ResponsesResponse, upstreamRequestID string) bool {
	if c == nil || resp == nil {
		return false
	}
	for _, item := range resp.Output {
		if item.Type != "" && item.Type != "message" {
			continue
		}
		for _, part := range item.Content {
			if strings.EqualFold(strings.TrimSpace(part.Type), "refusal") {
				msg := strings.TrimSpace(part.Refusal)
				if msg == "" {
					msg = strings.TrimSpace(part.Text)
				}
				if msg == "" {
					msg = "Model declined request (type=refusal)"
				}
				bodyBytes, _ := json.Marshal(map[string]string{"type": "refusal", "refusal": auditTrimRunes(msg, 1024)})
				MarkOpsOpenAISafety(c, OpenAISafetyMark{
					UpstreamStatus:    http.StatusOK,
					ErrorType:         "refusal",
					Code:              "refusal",
					Category:          domain.ContentModerationActionOpenAISafety + ":refusal",
					Message:           msg,
					Body:              boundedAuditBody(bodyBytes),
					UpstreamRequestID: upstreamRequestID,
				})
				return true
			}
		}
	}
	return false
}

func upstreamSafetyMessage(payload []byte) string {
	if len(payload) == 0 {
		return ""
	}
	for _, path := range []string{"response.error.message", "error.message", "message"} {
		if msg := strings.TrimSpace(gjson.GetBytes(payload, path).String()); msg != "" {
			return upstreamerror.SanitizeUpstreamErrorMessage(msg)
		}
	}
	return upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(payload)))
}

var nonContentPolicyUpstreamErrorMarkers = []string{
	"ip address",
	"access policy",
	"network policy",
	"country, region, or territory not supported",
	"unsupported_country_region_territory",
	"region not supported",
	"not available in your country",
	"not available in your region",
	"data retention policy",
	"account policy",
	"organization policy",
}

func isNonContentPolicyUpstreamError(lowerMsg string) bool {
	if lowerMsg == "" {
		return false
	}
	for _, marker := range claudeSafeguardExclusionMarkers {
		if strings.Contains(lowerMsg, marker) {
			return true
		}
	}
	for _, marker := range nonContentPolicyUpstreamErrorMarkers {
		if strings.Contains(lowerMsg, marker) {
			return true
		}
	}
	return false
}

var policyErrorContentSafetyMarkers = []string{
	"usage policy",
	"acceptable use",
	"content policy",
	"content filter",
	"content management",
	"safety",
	"safeguard",
	"moderation",
	"guardrail",
	"harmful",
	"prohibited content",
	"illegal content",
	"aup",
}

func isPolicyErrorContentSafetyMessage(lowerMsg string) bool {
	if lowerMsg == "" {
		return false
	}
	for _, marker := range openAISafetyRefusalMessageMarkers {
		if strings.Contains(lowerMsg, marker) {
			return true
		}
	}
	for _, marker := range policyErrorContentSafetyMarkers {
		if strings.Contains(lowerMsg, marker) {
			return true
		}
	}
	return false
}

// Null or empty refusal fields are common on every token. Keep scanning after
// a placeholder because another choice may carry a real refusal.
func hasRefusalValue(payload string) bool {
	for {
		_, tail, ok := strings.Cut(payload, "refusal")
		if !ok {
			return false
		}
		if !strings.HasPrefix(tail, "\"") {
			return true
		}
		rest, field := strings.CutPrefix(strings.TrimLeft(tail[1:], " \r\t\n"), ":")
		if !field {
			return true
		}
		rest = strings.TrimLeft(rest, " \r\t\n")
		switch {
		case strings.HasPrefix(rest, "null"):
			payload = rest[4:]
		case strings.HasPrefix(rest, "\"\""):
			payload = rest[2:]
		default:
			return true
		}
	}
}
