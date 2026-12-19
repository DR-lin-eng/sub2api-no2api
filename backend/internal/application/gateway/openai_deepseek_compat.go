package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// isDeepSeekModelName identifies DeepSeek semantics after account/channel model
// mapping. This is intentionally narrow so other OpenAI-compatible providers do
// not inherit DeepSeek's reasoning-history rules.
func isDeepSeekModelName(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndexByte(model, '/'); slash >= 0 {
		model = model[slash+1:]
	}
	return strings.HasPrefix(model, "deepseek-") || model == "deepseek"
}

func isDeepSeekAPIHost(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return false
	}
	return strings.EqualFold(parsed.Hostname(), "api.deepseek.com")
}

// isDeepSeekSemanticsChatUpstream covers native DeepSeek accounts and OpenAI
// aggregate accounts whose selected upstream model or base URL is DeepSeek.
func isDeepSeekSemanticsChatUpstream(account *domain.Account, upstreamModel string) bool {
	if account == nil {
		return false
	}
	return account.Platform == domain.PlatformDeepseek ||
		isDeepSeekAPIHost(account.GetOpenAIBaseURL()) ||
		isDeepSeekModelName(upstreamModel)
}

// DeepSeek's native Responses endpoint acknowledges input[].additional_tools
// but silently ignores the declarations. Route that specific Lite shape through
// the existing Responses -> Chat bridge, which promotes them to Chat tools.
func shouldForwardDeepSeekResponsesLiteViaChatCompletions(account *domain.Account, body []byte) bool {
	return shouldForwardDeepSeekResponsesLiteRequestViaChatCompletions(nil, account, body)
}

func shouldForwardDeepSeekResponsesLiteRequestViaChatCompletions(c *gin.Context, account *domain.Account, body []byte) bool {
	if !deepSeekNativeResponsesCandidate(c, account, body) {
		return false
	}
	if !openAIRequestBodyInputItemTypeMatches(c, body, func(itemType string) bool {
		return strings.TrimSpace(itemType) == "additional_tools"
	}) {
		return false
	}
	for _, item := range gjson.GetBytes(body, "input").Array() {
		if strings.TrimSpace(item.Get("type").String()) == "additional_tools" && len(item.Get("tools").Array()) > 0 {
			return true
		}
	}
	return false
}

// A native compaction trigger has no DeepSeek Responses equivalent. The Chat
// bridge summarizes the turn and wraps it in a Responses compaction item.
func shouldForwardDeepSeekResponsesCompactViaChatCompletions(account *domain.Account, body []byte) bool {
	return deepSeekNativeResponsesCandidate(nil, account, body) && HasCompactionTriggerInInput(body)
}

func deepSeekNativeResponsesCandidate(c *gin.Context, account *domain.Account, body []byte) bool {
	if account == nil || account.Type != domain.AccountTypeAPIKey || domain.ShouldForwardOpenAIResponsesViaRawChatCompletions(account) {
		return false
	}
	requestedModel := gatewayprotocol.OpenAIRequestBodyField(c, body, "model").String()
	return isDeepSeekSemanticsChatUpstream(account, account.GetMappedModel(requestedModel))
}

func shouldForwardDeepSeekCompatViaChatCompletions(c *gin.Context, account *domain.Account, body []byte) bool {
	return shouldForwardDeepSeekResponsesLiteRequestViaChatCompletions(c, account, body) ||
		(isOpenAINativeCompactionV2(c) && deepSeekNativeResponsesCandidate(c, account, body) && HasCompactionTriggerInRequestInput(c, body))
}

// deepSeekChatReasoningPlaceholderText is the smallest non-empty value accepted
// by DeepSeek thinking mode when a historical reasoning item has no plaintext.
const deepSeekChatReasoningPlaceholderText = " "

// ensureDeepSeekChatReasoningPlaceholders fills missing assistant reasoning
// fields before a Responses -> Chat Completions request is sent. Existing
// reasoning text is never overwritten and non-DeepSeek requests remain byte
// identical.
func stripDeepSeekUnsupportedChatResponseFormat(account *domain.Account, body []byte) []byte {
	if !isDeepSeekSemanticsChatUpstream(account, gjson.GetBytes(body, "model").String()) {
		return body
	}
	if strings.TrimSpace(gjson.GetBytes(body, "response_format.type").String()) != "json_schema" {
		return body
	}
	patched, err := sjson.DeleteBytes(body, "response_format")
	if err != nil {
		return body
	}
	return patched
}

func ensureDeepSeekChatReasoningPlaceholders(account *domain.Account, body []byte) []byte {
	if !isDeepSeekSemanticsChatUpstream(account, gjson.GetBytes(body, "model").String()) {
		return body
	}
	if !gjson.ValidBytes(body) {
		return body
	}
	messages := jsonview.ParseRaw(body).Get("messages")
	if !messages.IsArray() {
		return body
	}
	// Patch individual message objects, then splice once. Setting every path
	// against the full request repeatedly copied all history (quadratic in the
	// number of assistant turns).
	var updated []byte
	cursor := 0
	valid := true
	messages.ForEach(func(_, message gjson.Result) bool {
		if strings.TrimSpace(message.Get("role").String()) != "assistant" || message.Get("reasoning_content").String() != "" {
			return true
		}
		start, end := message.Index, message.Index+len(message.Raw)
		if start < cursor || end > len(body) || !bytes.Equal(body[start:end], []byte(message.Raw)) {
			valid = false
			return false
		}
		next, err := sjson.Set(message.Raw, "reasoning_content", deepSeekChatReasoningPlaceholderText)
		if err != nil {
			valid = false
			return false
		}
		if updated == nil {
			updated = make([]byte, 0, len(body)+64)
		}
		updated = append(updated, body[cursor:start]...)
		updated = append(updated, next...)
		cursor = end
		return true
	})
	if !valid || updated == nil {
		return body
	}
	return append(updated, body[cursor:]...)
}

// OpenAIChatReasoningContentExtraKey enables assistant tool-call reasoning_content
// backfill on raw Chat Completions for OpenAI API-key relays whose custom model IDs
// do not expose reasoning semantics automatically (e.g. kimi-for-coding).
const OpenAIChatReasoningContentExtraKey = "openai_chat_reasoning_content"

func shouldBackfillOpenAIChatReasoningContent(account *domain.Account) bool {
	if account == nil || account.Platform != domain.PlatformOpenAI || account.Type != domain.AccountTypeAPIKey || len(account.Extra) == 0 {
		return false
	}
	enabled, ok := account.Extra[OpenAIChatReasoningContentExtraKey].(bool)
	return ok && enabled
}

// ensureOpenAIChatReasoningContentOptIn sets reasoning_content: "" on assistant
// tool_calls turns that omit or null reasoning_content when the account opted in.
// Uses a single-pass byte splice after a cheap substring pre-check.
func EnsureOpenAIChatReasoningContentOptIn(account *domain.Account, body []byte) []byte {
	if !shouldBackfillOpenAIChatReasoningContent(account) || !bytes.Contains(body, []byte("tool_calls")) {
		return body
	}
	messages := gjson.GetBytes(body, "messages")
	if !messages.IsArray() {
		return body
	}
	var updated []byte
	cursor := 0
	valid := true
	messages.ForEach(func(_, message gjson.Result) bool {
		if strings.TrimSpace(message.Get("role").String()) != "assistant" {
			return true
		}
		toolCalls := message.Get("tool_calls")
		if !toolCalls.IsArray() || len(toolCalls.Array()) == 0 {
			return true
		}
		rc := message.Get("reasoning_content")
		if rc.Exists() && rc.Type != gjson.Null {
			return true
		}
		start, end := message.Index, message.Index+len(message.Raw)
		if start < cursor || end > len(body) || !bytes.Equal(body[start:end], []byte(message.Raw)) {
			valid = false
			return false
		}
		next, err := sjson.Set(message.Raw, "reasoning_content", "")
		if err != nil {
			valid = false
			return false
		}
		if updated == nil {
			updated = make([]byte, 0, len(body)+64)
		}
		updated = append(updated, body[cursor:start]...)
		updated = append(updated, next...)
		cursor = end
		return true
	})
	if !valid || updated == nil {
		return body
	}
	return append(updated, body[cursor:]...)
}

// normalizeDeepSeekResponsesRequestBody adapts the stateless native DeepSeek
// Responses endpoint and its image serde. DeepSeek accepts the standard
// Responses shape but requires store=false, no previous_response_id, and an
// image part carrying both image_url and url strings.
func normalizeDeepSeekResponsesRequestBody(account *domain.Account, body []byte) []byte {
	if account == nil {
		return body
	}
	applyStateless := account.UsesNativeCNResponses()
	applyImages := account.Platform == domain.PlatformDeepseek || isDeepSeekAPIHost(account.GetOpenAIBaseURL())
	if !applyStateless && !applyImages {
		return body
	}

	normalized := body
	if applyStateless {
		patched, err := sjson.SetBytes(normalized, "store", false)
		if err != nil {
			return body
		}
		normalized = patched
		if stripped, err := sjson.DeleteBytes(normalized, "previous_response_id"); err == nil {
			normalized = stripped
		}
	}

	requestBody, err := decodeOpenAIJSONMap(normalized)
	if err != nil {
		return normalized
	}
	input, exists := requestBody["input"]
	if !exists {
		return normalized
	}
	changed := false
	if lifted, did := apicompat.LiftResponsesToolOutputMedia(input); did {
		requestBody["input"] = lifted
		input = lifted
		changed = true
	}
	if applyImages {
		if aliased, did := aliasDeepSeekResponsesInputImages(input); did {
			requestBody["input"] = aliased
			changed = true
		}
	}
	if !changed {
		return normalized
	}
	rebuilt, err := gatewayprotocol.MarshalOpenAIUpstreamJSON(requestBody)
	if err != nil {
		return normalized
	}
	return rebuilt
}

func aliasDeepSeekResponsesInputImages(input any) (any, bool) {
	items, ok := asDeepSeekResponsesSlice(input)
	if !ok {
		return input, false
	}
	changed := false
	for i, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if aliasDeepSeekResponsesInputItem(item) {
			items[i] = item
			changed = true
		}
	}
	return items, changed
}

func aliasDeepSeekResponsesInputItem(item map[string]any) bool {
	changed := aliasDeepSeekResponsesImagePart(item)
	for _, key := range []string{"content", "output"} {
		if content, exists := item[key]; exists {
			if rewritten, did := aliasDeepSeekResponsesContent(content); did {
				item[key] = rewritten
				changed = true
			}
		}
	}
	return changed
}

func aliasDeepSeekResponsesContent(content any) (any, bool) {
	parts, ok := asDeepSeekResponsesSlice(content)
	if !ok {
		return content, false
	}
	changed := false
	for i, raw := range parts {
		part, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if aliasDeepSeekResponsesImagePart(part) {
			parts[i] = part
			changed = true
		}
	}
	return parts, changed
}

func aliasDeepSeekResponsesImagePart(part map[string]any) bool {
	partType := strings.TrimSpace(gatewayprotocol.StringValue(part["type"]))
	switch partType {
	case "input_image", "image_url", "image":
	default:
		return false
	}
	imageURL := extractDeepSeekResponsesImageURL(part)
	if imageURL == "" {
		return false
	}
	changed := false
	if partType != "input_image" {
		part["type"] = "input_image"
		changed = true
	}
	if current, ok := part["image_url"].(string); !ok || strings.TrimSpace(current) != imageURL {
		part["image_url"] = imageURL
		changed = true
	}
	if _, exists := part["url"]; exists {
		delete(part, "url")
		changed = true
	}
	return changed
}

func extractDeepSeekResponsesImageURL(part map[string]any) string {
	if imageURL := deepSeekResponsesURLValue(part["image_url"]); imageURL != "" {
		return imageURL
	}
	if imageURL := deepSeekResponsesURLValue(part["url"]); imageURL != "" {
		return imageURL
	}
	if imageURL := deepSeekResponsesURLValue(part["image"]); imageURL != "" {
		return imageURL
	}
	source, ok := part["source"].(map[string]any)
	if !ok {
		return ""
	}
	if imageURL := deepSeekResponsesURLValue(source["url"]); imageURL != "" {
		return imageURL
	}
	data := strings.TrimSpace(gatewayprotocol.StringValue(source["data"]))
	if data == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(data), "data:") {
		return data
	}
	mediaType := strings.TrimSpace(gatewayprotocol.StringValue(source["media_type"]))
	if mediaType == "" {
		mediaType = "image/png"
	}
	return "data:" + mediaType + ";base64," + data
}

func deepSeekResponsesURLValue(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		if url := strings.TrimSpace(gatewayprotocol.StringValue(typed["url"])); url != "" {
			return url
		}
		return strings.TrimSpace(gatewayprotocol.StringValue(typed["image_url"]))
	default:
		return ""
	}
}

func asDeepSeekResponsesSlice(value any) ([]any, bool) {
	switch typed := value.(type) {
	case []any:
		return typed, true
	default:
		return nil, false
	}
}

func decodeOpenAIJSONUseNumber(body []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values")
		}
		return err
	}
	return nil
}

func decodeOpenAIJSONMap(body []byte) (map[string]any, error) {
	var value map[string]any
	if err := decodeOpenAIJSONUseNumber(body, &value); err != nil {
		return nil, fmt.Errorf("decode JSON object: %w", err)
	}
	if value == nil {
		return nil, fmt.Errorf("JSON body is not an object")
	}
	return value, nil
}

// buildDeepSeekCompactChatBody rewrites a native remote-compaction request into
// an ordinary, non-streaming summary turn for the DeepSeek Chat endpoint.
func buildDeepSeekCompactChatBody(body []byte) ([]byte, error) {
	payload, err := decodeOpenAIJSONMap(body)
	if err != nil {
		return nil, fmt.Errorf("decode deepseek compact body: %w", err)
	}
	input, _ := payload["input"].([]any)
	filtered := make([]any, 0, len(input)+1)
	for _, raw := range input {
		if item, ok := raw.(map[string]any); ok && strings.TrimSpace(gatewayprotocol.StringValue(item["type"])) == "compaction_trigger" {
			continue
		}
		filtered = append(filtered, raw)
	}
	filtered = append(filtered, map[string]any{
		"type": "message", "role": "user",
		"content": []any{map[string]any{"type": "input_text", "text": grokCompactSummaryPrompt}},
	})
	payload["input"] = filtered
	payload["stream"] = false
	return gatewayprotocol.MarshalOpenAIUpstreamJSON(payload)
}

func compactSummaryTextFromResponses(output []apicompat.ResponsesOutput) string {
	var parts []string
	for _, item := range output {
		if item.Type != "message" {
			continue
		}
		for _, part := range item.Content {
			if text := strings.TrimSpace(part.Text); text != "" {
				parts = append(parts, text)
			}
		}
	}
	return strings.Join(parts, "\n")
}

func buildDeepSeekCompactResponse(resp *apicompat.ResponsesResponse, summary string) *apicompat.ResponsesResponse {
	out := *resp
	out.Status = "completed"
	out.Output = []apicompat.ResponsesOutput{{
		Type: "compaction", ID: "cmp_" + strings.ReplaceAll(uuid.NewString(), "-", ""), Status: "completed",
		EncryptedContent: strings.TrimSpace(summary),
		Summary:          []apicompat.ResponsesSummary{{Type: "summary_text", Text: strings.TrimSpace(summary)}},
	}}
	return &out
}

// Values below zero and values at or above 2 are rejected by some
// DeepSeek-compatible providers. Keep every other value byte-identical.
const deepSeekChatTemperatureMax = 1.99

func clampDeepSeekChatTemperature(account *domain.Account, body []byte) []byte {
	if !isDeepSeekSemanticsChatUpstream(account, gjson.GetBytes(body, "model").String()) {
		return body
	}
	temperature := gjson.GetBytes(body, "temperature")
	if temperature.Type != gjson.Number {
		return body
	}
	value := temperature.Float()
	clamped := value
	if value < 0 {
		clamped = 0
	} else if value >= 2 {
		clamped = deepSeekChatTemperatureMax
	}
	if clamped == value {
		return body
	}
	if updated, err := sjson.SetBytes(body, "temperature", clamped); err == nil {
		return updated
	}
	return body
}
