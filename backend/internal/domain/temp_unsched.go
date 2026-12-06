package domain

import (
	"strings"

	"github.com/tidwall/gjson"
)

func tempUnschedulableReasonHasStatusCode(reason string, statusCode int) bool {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return false
	}
	value := gjson.Get(reason, "status_code")
	return value.Exists() && value.Type == gjson.Number && int(value.Int()) == statusCode
}

// TempUnschedState 临时不可调度状态
type TempUnschedState struct {
	UntilUnix       int64  `json:"until_unix"`        // 解除时间（Unix 时间戳）
	TriggeredAtUnix int64  `json:"triggered_at_unix"` // 触发时间（Unix 时间戳）
	StatusCode      int    `json:"status_code"`       // 触发的错误码
	MatchedKeyword  string `json:"matched_keyword"`   // 匹配的关键词
	RuleIndex       int    `json:"rule_index"`        // 触发的规则索引
	ErrorMessage    string `json:"error_message"`     // 错误消息
	Scope           string `json:"scope,omitempty"`
	Model           string `json:"model,omitempty"`
}
