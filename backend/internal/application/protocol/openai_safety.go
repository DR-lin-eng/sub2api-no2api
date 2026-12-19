package protocol

import (
	"bytes"
	"cmp"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const opsOpenAISafetyKey = "ops_openai_safety"

var (
	openAIContentFilterMarkerBytes = []byte("content_filter")
	openAIIncompleteMarkerBytes    = []byte("incomplete")
	openAIErrorMarkerBytes         = []byte("error")
	openAIFailedMarkerBytes        = []byte("failed")
)

// OpenAISafetyMark carries upstream evidence for a non-cyber OpenAI model
// safety/policy rejection (e.g. invalid_prompt, content_policy_violation,
// content_filter, response.incomplete with moderation/content_filter).
type OpenAISafetyMark struct {
	UpstreamStatus    int
	ErrorType         string
	Code              string
	Category          string
	Message           string
	Body              string
	UpstreamRequestID string
}

// MarkOpsOpenAISafety records the first non-cyber OpenAI upstream safety hit on c.
func MarkOpsOpenAISafety(c *gin.Context, mark OpenAISafetyMark) {
	if c == nil {
		return
	}
	if GetOpsOpenAISafety(c) != nil || GetOpsCyberPolicy(c) != nil {
		return
	}
	mark.ErrorType = strings.TrimSpace(mark.ErrorType)
	mark.Code = strings.TrimSpace(mark.Code)
	mark.Category = strings.TrimSpace(mark.Category)
	if mark.Category == "" {
		mark.Category = domain.ContentModerationActionOpenAISafety
	}
	mark.Message = strings.TrimSpace(mark.Message)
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
	"rejected by the safety system",
	"as a result of our safety system",
	"content management policy",
}

// DetectOpenAIUpstreamSafetyRefusal checks whether an OpenAI/compatible upstream
// payload represents a deterministic safety/usage-policy rejection other than
// cyber_policy. It avoids parameter-validation errors (such as
// invalid_prompt_cache_key or 400s carrying error.param unless code is an
// explicit content-filter code).
func DetectOpenAIUpstreamSafetyRefusal(statusCode int, payload []byte) (hit bool, errType string, code string, category string, message string) {
	if len(payload) == 0 {
		return false, "", "", "", ""
	}
	if statusCode == http.StatusOK &&
		!bytes.Contains(payload, openAIContentFilterMarkerBytes) &&
		!bytes.Contains(payload, openAIIncompleteMarkerBytes) &&
		!bytes.Contains(payload, openAIErrorMarkerBytes) &&
		!bytes.Contains(payload, openAIFailedMarkerBytes) {
		return false, "", "", "", ""
	}
	if cyberHit, _, _ := DetectOpenAICyberPolicy(payload); cyberHit {
		return false, "", "", "", ""
	}

	// 1. Responses API incomplete due to content_filter / moderation.
	incompleteReason := strings.TrimSpace(gjson.GetBytes(payload, "incomplete_details.reason").String())
	if incompleteReason == "" {
		incompleteReason = strings.TrimSpace(gjson.GetBytes(payload, "response.incomplete_details.reason").String())
	}
	if strings.EqualFold(incompleteReason, "content_filter") || strings.EqualFold(incompleteReason, "moderation") {
		norm := strings.ToLower(incompleteReason)
		return true, "response_incomplete", norm, domain.ContentModerationActionOpenAISafety + ":" + norm, "Response incomplete due to " + norm
	}

	// 2. Chat Completions finish_reason == "content_filter".
	if bytes.Contains(payload, openAIContentFilterMarkerBytes) {
		choices := gjson.GetBytes(payload, "choices")
		if choices.IsArray() {
			matchedFilter := false
			choices.ForEach(func(_, ch gjson.Result) bool {
				if strings.EqualFold(strings.TrimSpace(ch.Get("finish_reason").String()), "content_filter") {
					matchedFilter = true
					return false
				}
				return true
			})
			if matchedFilter {
				return true, "content_filter", "content_filter", domain.ContentModerationActionOpenAISafety + ":content_filter", "Response filtered by upstream content_filter"
			}
		}
	}

	// 3. HTTP 400/403 or SSE/WS response.failed / error frames.
	eventType := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "type").String()))
	isErrorFrame := eventType == "response.failed" || eventType == "error" || gjson.GetBytes(payload, "error").Exists()
	isEligibleStatus := statusCode == http.StatusBadRequest ||
		statusCode == http.StatusForbidden ||
		(statusCode == http.StatusOK && isErrorFrame)
	if !isEligibleStatus {
		return false, "", "", "", ""
	}

	rawType := cmp.Or(
		strings.TrimSpace(gjson.GetBytes(payload, "error.type").String()),
		strings.TrimSpace(gjson.GetBytes(payload, "response.error.type").String()),
	)
	rawCode := cmp.Or(
		strings.TrimSpace(gjson.GetBytes(payload, "error.code").String()),
		strings.TrimSpace(gjson.GetBytes(payload, "response.error.code").String()),
	)
	rawParam := cmp.Or(
		strings.TrimSpace(gjson.GetBytes(payload, "error.param").String()),
		strings.TrimSpace(gjson.GetBytes(payload, "response.error.param").String()),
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
	case lowerCode == "invalid_prompt" || lowerType == "invalid_prompt":
		return true, rawType, cmp.Or(rawCode, "invalid_prompt"), domain.ContentModerationActionOpenAISafety + ":invalid_prompt", msg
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

	// Conservative message fallback: only on 400 / response.failed without error.param.
	if rawParam != "" || msg == "" {
		return false, "", "", "", ""
	}
	if statusCode != http.StatusBadRequest && eventType != "response.failed" {
		return false, "", "", "", ""
	}
	lowerMsg := strings.ToLower(msg)
	for _, marker := range claudeSafeguardExclusionMarkers {
		if strings.Contains(lowerMsg, marker) {
			return false, "", "", "", ""
		}
	}
	for _, marker := range openAISafetyRefusalMessageMarkers {
		if strings.Contains(lowerMsg, marker) {
			return true, rawType, rawCode, domain.ContentModerationActionOpenAISafety, msg
		}
	}
	return false, "", "", "", ""
}

// MarkOpenAIUpstreamSafetyEvent detects and marks a non-cyber OpenAI upstream
// safety rejection on c. Returns true when marked.
func MarkOpenAIUpstreamSafetyEvent(c *gin.Context, statusCode int, payload []byte, upstreamRequestID string) bool {
	hit, errType, code, category, msg := DetectOpenAIUpstreamSafetyRefusal(statusCode, payload)
	if !hit {
		return false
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
