package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

type CodexContinuationBodyKind string

const (
	CodexContinuationFull        CodexContinuationBodyKind = "full"
	CodexContinuationIncremental CodexContinuationBodyKind = "incremental"
)

type CodexContinuationClassification struct {
	Kind               CodexContinuationBodyKind `json:"-" yaml:"-"`
	PreviousResponseID string                    `json:"-" yaml:"-"`
	Reasons            []string                  `json:"-" yaml:"-"`
	ParseErr           error                     `json:"-" yaml:"-"`
}

func CodexContinuationAccountIDFromConnID(connID string) int64 {
	remainder, ok := strings.CutPrefix(strings.TrimSpace(connID), "oa_ws_")
	if !ok {
		return 0
	}
	rawAccountID, rawSequence, ok := strings.Cut(remainder, "_")
	if !ok || rawAccountID == "" || rawSequence == "" {
		return 0
	}
	accountID, accountErr := strconv.ParseInt(rawAccountID, 10, 64)
	sequence, sequenceErr := strconv.ParseUint(rawSequence, 10, 64)
	if accountErr != nil || sequenceErr != nil || accountID <= 0 || sequence == 0 {
		return 0
	}
	return accountID
}

func ClassifyCodexContinuationBody(body []byte) CodexContinuationClassification {
	result := CodexContinuationClassification{Kind: CodexContinuationFull}
	result.PreviousResponseID = strings.TrimSpace(gjson.GetBytes(body, "previous_response_id").String())
	if result.PreviousResponseID != "" {
		result.Kind = CodexContinuationIncremental
		result.Reasons = append(result.Reasons, "previous_response_id")
	}

	var decoded map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		result.ParseErr = fmt.Errorf("decode continuation body: %w", err)
		return result
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			err = fmt.Errorf("multiple JSON values")
		}
		result.ParseErr = fmt.Errorf("decode continuation body: %w", err)
		return result
	}

	items := CodexContinuationInputItems(decoded["input"])
	fullItemIDs := make(map[string]struct{}, len(items))
	callIDs := make(map[ToolPairKey]struct{})
	for _, item := range items {
		itemMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		itemType := strings.TrimSpace(FirstNonEmptyString(itemMap["type"]))
		if itemType != "item_reference" {
			if id := strings.TrimSpace(FirstNonEmptyString(itemMap["id"])); id != "" {
				fullItemIDs[id] = struct{}{}
			}
		}
		if IsCodexToolCallContextItemType(itemType) {
			if callID := strings.TrimSpace(FirstNonEmptyString(itemMap["call_id"])); callID != "" {
				callIDs[ToolPair(itemType, callID)] = struct{}{}
			}
		}
	}
	for _, item := range items {
		itemMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		itemType := strings.TrimSpace(FirstNonEmptyString(itemMap["type"]))
		switch {
		case itemType == "item_reference":
			id := strings.TrimSpace(FirstNonEmptyString(itemMap["id"]))
			if _, found := fullItemIDs[id]; id == "" || !found {
				result.Kind = CodexContinuationIncremental
				result.Reasons = append(result.Reasons, "unresolved_item_reference")
			}
		case IsCodexToolCallOutputItemType(itemType):
			callID := strings.TrimSpace(FirstNonEmptyString(itemMap["call_id"]))
			if _, found := callIDs[ToolPair(itemType, callID)]; callID == "" || !found {
				result.Kind = CodexContinuationIncremental
				result.Reasons = append(result.Reasons, "orphan_tool_output")
			}
		}
	}
	return result
}

func CodexContinuationInputItems(value any) []any {
	switch input := value.(type) {
	case []any:
		return input
	case map[string]any:
		return []any{input}
	default:
		return nil
	}
}
