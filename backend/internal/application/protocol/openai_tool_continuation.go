package protocol

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

// ToolContinuationSignals 聚合工具续链相关信号，避免重复遍历 input。
type ToolContinuationSignals struct {
	HasFunctionCallOutput              bool
	HasFunctionCallOutputMissingCallID bool
	HasToolCallContext                 bool
	HasItemReference                   bool
	HasItemReferenceForAllCallIDs      bool
	FunctionCallOutputCallIDs          []string
}

func IsCodexToolCallContextItemType(typ string) bool {
	switch strings.TrimSpace(typ) {
	case "video_read_call", "video_metadata_call", "tool_call",
		"function_call",
		"local_shell_call",
		"tool_search_call",
		"custom_tool_call",
		"mcp_tool_call":
		return true
	default:
		return false
	}
}

func IsCodexToolCallOutputItemType(typ string) bool {
	switch strings.TrimSpace(typ) {
	case "video_read_call_output", "video_metadata_call_output", "function_call_output",
		"tool_search_output",
		"custom_tool_call_output",
		"mcp_tool_call_output":
		return true
	default:
		return false
	}
}

// ToolCallOutputContextCoverage 描述 input 中工具输出与可重建上下文的覆盖关系，
// 用于判断剥离 previous_response_id 后上游能否仅凭 input 重建工具续链。
type ToolCallOutputContextCoverage struct {
	HasFunctionCallOutput bool
	// ContextCoversAllCallIDs 表示每个工具输出的 call_id 都能在 input 内找到
	// 同 call_id 的工具调用上下文项或同 id 的 item_reference，且不存在缺失 call_id 的输出。
	// 任一输出无法由 input 自身重建时为 false，此时剥离 previous_response_id 会导致
	// 上游以 "No tool call found for function call output" 拒绝请求。
	ContextCoversAllCallIDs bool
}

// ToolPairKey separates opaque video IDs from ordinary tool IDs and from
// each other. Item references intentionally match the original unmodified ID.
type ToolPairKey struct {
	ID        string
	videoKind string
}

func ToolPair(typ, id string) ToolPairKey {
	key := ToolPairKey{ID: strings.TrimSpace(id)}
	switch strings.TrimSpace(typ) {
	case "video_read_call", "video_read_call_output":
		key.videoKind = "read"
	case "video_metadata_call", "video_metadata_call_output":
		key.videoKind = "metadata"
	}
	return key
}

// AnalyzeToolCallOutputContextCoverageBytes 全量扫描 input，按 call_id 精确匹配工具输出
// 与可重建上下文。不能复用 ValidateFunctionCallOutputContextBytes 的 HasToolCallContext：
// 该标志只代表"存在某一个上下文项"，部分覆盖的续链仍会被上游拒绝。
func AnalyzeToolCallOutputContextCoverageBytes(body []byte) ToolCallOutputContextCoverage {
	coverage := ToolCallOutputContextCoverage{}
	if len(body) == 0 {
		return coverage
	}
	input := jsonview.ParseRaw(body).Get("input")
	if !input.IsArray() {
		return coverage
	}

	missingCallID := false
	var outputCallIDs map[ToolPairKey]struct{}
	var contextIDs map[ToolPairKey]struct{}
	var refs map[string]struct{}
	input.ForEach(func(_, item gjson.Result) bool {
		if !item.IsObject() {
			return true
		}
		itemType := item.Get("type").String()
		switch {
		case IsCodexToolCallOutputItemType(itemType):
			callID := strings.TrimSpace(item.Get("call_id").String())
			if IsStandaloneNamedFunctionCallOutput(itemType, callID, item.Get("name").String()) {
				return true
			}
			coverage.HasFunctionCallOutput = true
			if callID == "" {
				missingCallID = true
				return true
			}
			if outputCallIDs == nil {
				outputCallIDs = make(map[ToolPairKey]struct{})
			}
			outputCallIDs[ToolPair(itemType, callID)] = struct{}{}
		case IsCodexToolCallContextItemType(itemType):
			callID := strings.TrimSpace(item.Get("call_id").String())
			if callID == "" {
				return true
			}
			if contextIDs == nil {
				contextIDs = make(map[ToolPairKey]struct{})
			}
			contextIDs[ToolPair(itemType, callID)] = struct{}{}
		case itemType == "item_reference":
			idValue := strings.TrimSpace(item.Get("id").String())
			if idValue == "" {
				return true
			}
			if refs == nil {
				refs = make(map[string]struct{})
			}
			refs[idValue] = struct{}{}
		}
		return true
	})

	if !coverage.HasFunctionCallOutput || missingCallID {
		return coverage
	}
	for callID := range outputCallIDs {
		if _, ok := contextIDs[callID]; !ok {
			if _, ref := refs[callID.ID]; !ref {
				return coverage
			}
		}
	}
	coverage.ContextCoversAllCallIDs = true
	return coverage
}

// hasNonEmptyString 判断字段是否为非空字符串。
func HasNonEmptyString(value any) bool {
	stringValue, ok := value.(string)
	return ok && strings.TrimSpace(stringValue) != ""
}

// IsStandaloneNamedFunctionCallOutput 判断是否为 Codex 注入的带名称、无 call_id 的独立输入（如任务派发 create_thread）。
// 此类项属于客户端注入的独立上下文而非需要前置工具调用配对的工具结果。
func IsStandaloneNamedFunctionCallOutput(itemType, callID, name string) bool {
	return strings.TrimSpace(callID) == "" &&
		strings.TrimSpace(itemType) == "function_call_output" &&
		strings.TrimSpace(name) != ""
}
