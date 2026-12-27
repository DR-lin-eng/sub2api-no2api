package gateway

import (
	"bytes"
	"fmt"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// normalizeOpenAIOAuthReplayHistoryForAccount prepares replayed output items
// for the ChatGPT Codex input schema. HTTP, compact and every native WS turn
// share the same policy; public API-key and non-OpenAI accounts are untouched.
func normalizeOpenAIOAuthReplayHistoryForAccount(body []byte, account *domain.Account, compact, lite bool) ([]byte, bool, error) {
	return normalizeOAuthReplay(body, account, compact, lite, false)
}

func normalizeOAuthReplay(body []byte, account *domain.Account, compact, lite, websocket bool) ([]byte, bool, error) {
	if websocket && officialResponsesKey(account) {
		return stripOpenAIOAuthReasoningContent(body)
	}
	if account == nil || !account.IsOpenAIOAuth() {
		return body, false, nil
	}
	if account.IsOpenAISIWC() {
		normalized, err := normalizeOpenAISIWCBody(body, compact, gjson.GetBytes(body, "type").String() == "response.create")
		return normalized, string(normalized) != string(body), err
	}
	normalized, idsChanged := body, false
	if !websocket {
		var err error
		normalized, idsChanged, err = normalizeCodexAdditionalToolsIDsBody(body)
		if err != nil {
			return body, false, err
		}
	}
	normalized, contentChanged, err := stripOpenAIOAuthReasoningContent(normalized)
	if err != nil {
		return body, false, err
	}
	normalized, toolsChanged, err := normalizeOpenAIOAuthWebSearchHistoryForAccount(normalized, account, compact, lite)
	if err != nil {
		return body, false, err
	}
	return normalized, idsChanged || contentChanged || toolsChanged, nil
}

// Reasoning content is response-only on Codex OAuth: a non-empty array is
// rejected as array_above_max_length (maximum zero). Keep the item, summary,
// encrypted_content and IDs, and leave message/tool content byte-exact.
func stripOpenAIOAuthReasoningContent(body []byte) ([]byte, bool, error) {
	if !bytes.Contains(body, []byte("reasoning")) && !bytes.Contains(body, []byte("\\u00")) {
		return body, false, nil
	}
	input := jsonview.ParseRaw(body).Get("input")
	needsStrip := func(item gjson.Result) bool {
		if !item.IsObject() || item.Get("type").String() != "reasoning" {
			return false
		}
		content := item.Get("content")
		return content.IsArray() && content.Get("#").Int() > 0
	}
	if !input.IsArray() {
		if !needsStrip(input) {
			return body, false, nil
		}
		normalized, err := sjson.Delete(input.Raw, "content")
		if err != nil {
			return body, false, fmt.Errorf("strip OAuth reasoning content: %w", err)
		}
		return replaceOpenAIRawValue(body, input, normalized), true, nil
	}
	changed := false
	input.ForEach(func(_, item gjson.Result) bool {
		changed = needsStrip(item)
		return !changed
	})
	if !changed {
		return body, false, nil
	}
	// Rebuild input once without decoding other items through float64. Large
	// integer extensions, image data and tool outputs retain their raw bytes.
	items := make([]string, 0, 16)
	var stripErr error
	input.ForEach(func(_, item gjson.Result) bool {
		raw := item.Raw
		if needsStrip(item) {
			raw, stripErr = sjson.Delete(raw, "content")
			if stripErr != nil {
				return false
			}
		}
		items = append(items, raw)
		return true
	})
	if stripErr != nil {
		return body, false, fmt.Errorf("strip OAuth reasoning content: %w", stripErr)
	}
	return replaceOpenAIRawInput(body, input, items), true, nil
}

func officialResponsesKey(a *domain.Account) bool {
	return a != nil && a.IsOpenAIApiKey() && !a.IsMultiProtocolAPIKey() && !domain.ShouldForwardOpenAIResponsesViaRawChatCompletions(a) && isOfficialOpenAIModelsBaseURL(a.GetOpenAIBaseURL())
}
