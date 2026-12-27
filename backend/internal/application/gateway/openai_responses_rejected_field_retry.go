package gateway

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const maxOpenAIResponsesRejectedFieldRetries = 6

var (
	rejectedReasoningContent                        = regexp.MustCompile("^input\\[([0-9]+)\\]\\.content$")
	openAIResponsesRejectedNamespaceParamPattern    = regexp.MustCompile(`(?i)^input\[(\d+)\]\.namespace$`)
	openAIResponsesRejectedStatusParamPattern       = regexp.MustCompile(`(?i)^input\[(\d+)\]\.status$`)
	openAIResponsesRejectedCacheParamPattern        = regexp.MustCompile(`(?i)^input\[(\d+)\]\.prompt_cache_breakpoint$`)
	openAIResponsesRejectedContentCacheParamPattern = regexp.MustCompile(`(?i)^input\[(\d+)\]\.content\[(\d+)\]\.prompt_cache_breakpoint$`)
	openAIResponsesRejectedMessageParamPattern      = regexp.MustCompile(`(?i)(?:unknown|unsupported)[ _-]+parameter\s*(?::|=|is)?\s*["']?(max_output_tokens|max_tool_calls|truncation|prompt_cache_breakpoint|input\[\d+\]\.(?:namespace|status|prompt_cache_breakpoint|content\[\d+\]\.prompt_cache_breakpoint))(?:["']|\b)`)
	openAIResponsesCacheModelRejectionPattern       = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_.\[\]"'])["']?(input\[\d+\]\.content\[\d+\]\.prompt_cache_breakpoint|input\[\d+\]\.prompt_cache_breakpoint|prompt_cache_breakpoint)["']?\s+is\s+not\s+supported\s+on\s+this\s+model\b`)
)

// All account attempts for one client request share the same field-retry
// ceiling, but each keeps its own sent-body history. Charge only changed bodies.
func (s *openAIResponsesRejectedFieldRetryState) allowForRequest(c *gin.Context, next []byte) bool {
	const key = "gateway.openai.rejected_field_retries"
	if c == nil {
		return s.Allow(next)
	}
	count := c.GetInt(key)
	if count >= maxOpenAIResponsesRejectedFieldRetries || !s.Allow(next) {
		return false
	}
	c.Set(key, count+1)
	return true
}

// Chat and Messages use Responses on the wire. Only retry an uncommitted,
// complete 400 which reports no usage. The original error is otherwise retained.
func retryCompatResponsesField(ctx context.Context, c *gin.Context, body, reply []byte, complete bool, state **openAIResponsesRejectedFieldRetryState) ([]byte, bool, error) {
	if !complete || ctx.Err() != nil {
		return nil, false, nil
	}
	next, _, ok, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, reply)
	if err != nil || !ok {
		return nil, false, err
	}
	if *state == nil {
		*state = newOpenAIResponsesRejectedFieldRetryState(body)
	}
	if !(*state).allowForRequest(c, next) {
		return nil, false, nil
	}
	return next, true, nil
}

type openAIResponsesRejectedFieldRetryState struct {
	attempts int
	// pendingBodies are remembered bodies whose digest has not been needed yet.
	// Hashing is deferred to the first Allow call, so requests that never hit a
	// field rejection do not pay a full-body SHA-256.
	pendingBodies  [][]byte
	seenBodyHashes map[[sha256.Size]byte]struct{}
}

func newOpenAIResponsesRejectedFieldRetryState(initialBody []byte) *openAIResponsesRejectedFieldRetryState {
	state := &openAIResponsesRejectedFieldRetryState{}
	state.remember(initialBody)
	return state
}

func (s *openAIResponsesRejectedFieldRetryState) Allow(nextBody []byte) bool {
	if s == nil || len(nextBody) == 0 || s.attempts >= maxOpenAIResponsesRejectedFieldRetries {
		return false
	}
	s.hashPendingBodies()
	bodyHash := sha256.Sum256(nextBody)
	if _, seen := s.seenBodyHashes[bodyHash]; seen {
		return false
	}
	s.seenBodyHashes[bodyHash] = struct{}{}
	s.attempts++
	return true
}

// remember records a body that was already sent upstream. The caller must not
// mutate body afterwards.
func (s *openAIResponsesRejectedFieldRetryState) remember(body []byte) {
	if s == nil || len(body) == 0 {
		return
	}
	s.pendingBodies = append(s.pendingBodies, body)
}

func (s *openAIResponsesRejectedFieldRetryState) hashPendingBodies() {
	if s.seenBodyHashes == nil {
		s.seenBodyHashes = make(map[[sha256.Size]byte]struct{}, maxOpenAIResponsesRejectedFieldRetries+1)
	}
	for _, body := range s.pendingBodies {
		s.seenBodyHashes[sha256.Sum256(body)] = struct{}{}
	}
	s.pendingBodies = nil
}

func normalizeOpenAIResponsesRejectedFieldRetryBody(statusCode int, body, responseBody []byte) ([]byte, string, bool, error) {
	if statusCode != http.StatusBadRequest || len(body) == 0 || !gjson.ValidBytes(responseBody) {
		return nil, "", false, nil
	}

	if usage, ok := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(responseBody); ok && openAIResponseHasReportedUsage(&usage) {
		return nil, "", false, nil
	}
	code := strings.ToLower(strings.TrimSpace(gatewayprotocol.ExtractUpstreamErrorCode(responseBody)))
	message := strings.ToLower(strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(responseBody)))
	param := strings.ToLower(strings.TrimSpace(gjson.GetBytes(responseBody, "error.param").String()))
	if code == "array_above_max_length" && strings.Contains(message, "maximum length 0") {
		if match := rejectedReasoningContent.FindStringSubmatch(param); len(match) == 2 {
			item := jsonview.ParseRaw(body).Get("input." + match[1])
			if item.Get("type").Str == "reasoning" && item.Get("content").IsArray() && item.Get("content.#").Int() > 0 {
				next, changed, err := stripOpenAIOAuthReasoningContent(body)
				return next, "reasoning.content rejection", changed, err
			}
		}
	}
	explicit := isExplicitOpenAIResponsesFieldRejection(code, message)
	cacheMessage := openAIResponsesCacheModelRejectionParamFromMessage(message)
	if !explicit && code != "invalid_parameter" && cacheMessage == "" {
		return nil, "", false, nil
	}
	for _, hint := range []string{cacheMessage, openAIResponsesRejectedParamFromMessage(message)} {
		if hint == "" {
			continue
		}
		if param != "" && param != hint {
			return nil, "", false, nil
		}
		param = hint
	}
	if strings.HasSuffix(param, responseBreakpoint) {
		return removeOpenAIResponsesRejectedCacheParam(body, param)
	}
	if !explicit {
		return nil, "", false, nil
	}
	if index, ok := openAIResponsesRejectedNamespaceIndex(param); ok {
		return removeOpenAIResponsesRejectedNamespaceAtIndex(body, index)
	}
	if index, ok := openAIResponsesRejectedStatusIndex(param); ok {
		return removeOpenAIResponsesRejectedStatusAtIndex(body, index)
	}
	switch param {
	case "max_output_tokens", "max_tool_calls", "truncation":
		if jsonview.ParseRaw(body).Get(param).Exists() {
			retryBody, err := sjson.DeleteBytes(body, param)
			if err != nil {
				return nil, "", false, fmt.Errorf("delete rejected %s: %w", param, err)
			}
			return retryBody, param + " parameter rejection", true, nil
		}
	}
	return nil, "", false, nil
}

func openAIResponsesRejectedStatusIndex(param string) (int, bool) {
	match := openAIResponsesRejectedStatusParamPattern.FindStringSubmatch(strings.TrimSpace(param))
	if len(match) != 2 {
		return 0, false
	}
	index, err := strconv.Atoi(match[1])
	return index, err == nil && index >= 0
}

// removeOpenAIResponsesRejectedStatusAtIndex clears the rejected status from
// every input item of the same type. The provider reports one offending index,
// but replayed turns commonly contain many siblings; clearing one per retry
// would exhaust the bounded retry budget and add avoidable upstream round trips.
func removeOpenAIResponsesRejectedStatusAtIndex(body []byte, index int) ([]byte, string, bool, error) {
	root := jsonview.ParseRaw(body)
	itemPath := fmt.Sprintf("input.%d", index)
	rejected := root.Get(itemPath)
	if !rejected.IsObject() {
		return nil, "", false, nil
	}
	if !rejected.Get("status").Exists() {
		return nil, "", false, nil
	}

	retryBody := body
	cleared := 0
	rejectedType := strings.TrimSpace(rejected.Get("type").String())
	if input := root.Get("input"); rejectedType != "" && input.IsArray() {
		var edits []jsonview.Edit
		var editErr error
		itemIndex := 0
		input.ForEach(func(_, item gjson.Result) bool {
			idx := itemIndex
			itemIndex++
			if !item.IsObject() || strings.TrimSpace(item.Get("type").String()) != rejectedType {
				return true
			}
			if !item.Get("status").Exists() {
				return true
			}
			cleaned, err := sjson.Delete(item.Raw, "status")
			if err != nil {
				editErr = fmt.Errorf("delete rejected status at input[%d]: %w", idx, err)
				return false
			}
			edit, ok := jsonview.NewEdit(item, cleaned)
			if !ok {
				editErr = fmt.Errorf("locate rejected status at input[%d]", idx)
				return false
			}
			edits = append(edits, edit)
			cleared++
			return true
		})
		if editErr != nil {
			return nil, "", false, editErr
		}
		if len(edits) > 0 {
			next, ok := jsonview.Apply(body, edits)
			if !ok {
				return nil, "", false, fmt.Errorf("apply rejected status edits on input")
			}
			retryBody = next
		}
	}
	if cleared == 0 {
		// The rejected item carries no type to match on; fall back to clearing
		// just the index the upstream named.
		next, err := sjson.DeleteBytes(retryBody, itemPath+".status")
		if err != nil {
			return nil, "", false, fmt.Errorf("delete rejected status at input[%d]: %w", index, err)
		}
		retryBody = next
	}
	return retryBody, "indexed status parameter rejection", true, nil
}

func isExplicitOpenAIResponsesFieldRejection(code, message string) bool {
	switch strings.TrimSpace(code) {
	case "unknown_parameter", "unsupported_parameter":
		return true
	}
	return strings.Contains(message, "unknown parameter") ||
		strings.Contains(message, "unsupported parameter")
}

func openAIResponsesRejectedParamFromMessage(message string) string {
	match := openAIResponsesRejectedMessageParamPattern.FindStringSubmatch(strings.TrimSpace(message))
	if len(match) != 2 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(match[1]))
}

func openAIResponsesRejectedNamespaceIndex(param string) (int, bool) {
	match := openAIResponsesRejectedNamespaceParamPattern.FindStringSubmatch(strings.TrimSpace(param))
	if len(match) != 2 {
		return 0, false
	}
	index, err := strconv.Atoi(match[1])
	if err == nil && index >= 0 {
		return index, true
	}
	return 0, false
}

func removeOpenAIResponsesRejectedNamespaceAtIndex(body []byte, index int) ([]byte, string, bool, error) {
	itemPath := fmt.Sprintf("input.%d", index)
	item := gjson.GetBytes(body, itemPath)
	itemType := strings.ToLower(strings.TrimSpace(item.Get("type").String()))
	switch itemType {
	case "function_call", "tool_call", "custom_tool_call", "mcp_tool_call":
	case "function_call_output":
		if !isCodexExternalMessageOutputItem(item) {
			return nil, "", false, nil
		}
	default:
		return nil, "", false, nil
	}

	namespacePath := itemPath + ".namespace"
	if !gjson.GetBytes(body, namespacePath).Exists() {
		return nil, "", false, nil
	}
	retryBody, err := sjson.DeleteBytes(body, namespacePath)
	if err != nil {
		return nil, "", false, fmt.Errorf("delete rejected namespace at input[%d]: %w", index, err)
	}
	return retryBody, "indexed namespace parameter rejection", true, nil
}

func openAIResponsesCacheModelRejectionParamFromMessage(message string) string {
	match := openAIResponsesCacheModelRejectionPattern.FindStringSubmatch(strings.TrimSpace(message))
	if len(match) != 2 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(match[1]))
}

func openAIResponsesRejectedInputIndex(pattern *regexp.Regexp, param string) (int, bool) {
	match := pattern.FindStringSubmatch(strings.TrimSpace(param))
	if len(match) != 2 {
		return 0, false
	}
	index, err := strconv.Atoi(match[1])
	if err == nil && index >= 0 {
		return index, true
	}
	return 0, false
}

func openAIResponsesRejectedCacheIndex(param string) (int, bool) {
	return openAIResponsesRejectedInputIndex(openAIResponsesRejectedCacheParamPattern, param)
}

func openAIResponsesRejectedContentCacheIndex(param string) (int, int, bool) {
	match := openAIResponsesRejectedContentCacheParamPattern.FindStringSubmatch(strings.TrimSpace(param))
	if len(match) != 3 {
		return 0, 0, false
	}
	itemIndex, err := strconv.Atoi(match[1])
	if err != nil || itemIndex < 0 {
		return 0, 0, false
	}
	contentIndex, err := strconv.Atoi(match[2])
	if err != nil || contentIndex < 0 {
		return 0, 0, false
	}
	return itemIndex, contentIndex, true
}

func removeOpenAIResponsesRejectedCacheParam(body []byte, cacheParam string) ([]byte, string, bool, error) {
	if cacheParam == "prompt_cache_breakpoint" {
		retryBody, changed, err := stripResponseHints(body, allResponseBreakpoints)
		if err != nil {
			return nil, "", false, err
		}
		if changed {
			return retryBody, "prompt_cache_breakpoint parameter rejection", true, nil
		}
		return nil, "", false, nil
	}
	if itemIndex, contentIndex, ok := openAIResponsesRejectedContentCacheIndex(cacheParam); ok {
		return removeOpenAIResponsesRejectedContentCaches(body, itemIndex, contentIndex)
	}
	if index, ok := openAIResponsesRejectedCacheIndex(cacheParam); ok {
		return removeOpenAIResponsesRejectedCacheAtIndex(body, index)
	}
	return nil, "", false, nil
}

func removeOpenAIResponsesRejectedContentCaches(body []byte, itemIndex, contentIndex int) ([]byte, string, bool, error) {
	rejectedPart := jsonview.ParseRaw(body).Get(fmt.Sprintf("input.%d.content.%d", itemIndex, contentIndex))
	if !rejectedPart.IsObject() || !rejectedPart.Get("prompt_cache_breakpoint").Exists() {
		return nil, "", false, nil
	}
	retryBody, changed, err := stripResponseHints(body, contentBreakpoints)
	if err != nil {
		return nil, "", false, fmt.Errorf("delete rejected content prompt_cache_breakpoint: %w", err)
	}
	if !changed {
		return nil, "", false, nil
	}
	return retryBody, "indexed content prompt_cache_breakpoint parameter rejection", true, nil
}

func removeOpenAIResponsesRejectedCacheAtIndex(body []byte, index int) ([]byte, string, bool, error) {
	itemPath := fmt.Sprintf("input.%d", index)
	if !gjson.GetBytes(body, itemPath).IsObject() {
		return nil, "", false, nil
	}
	cachePath := itemPath + ".prompt_cache_breakpoint"
	if !gjson.GetBytes(body, cachePath).Exists() {
		return nil, "", false, nil
	}
	retryBody, err := sjson.DeleteBytes(body, cachePath)
	if err != nil {
		return nil, "", false, fmt.Errorf("delete rejected prompt_cache_breakpoint at input[%d]: %w", index, err)
	}
	return retryBody, "indexed prompt_cache_breakpoint parameter rejection", true, nil
}
