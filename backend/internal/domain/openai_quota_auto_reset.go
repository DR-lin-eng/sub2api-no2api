package domain

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	OpenAIAutoResetCreditEnabledExtraKey     = "auto_reset_credit_enabled"
	OpenAIAutoResetCredit5hThresholdExtraKey = "auto_reset_credit_5h_threshold"
	OpenAIAutoResetCredit7dThresholdExtraKey = "auto_reset_credit_7d_threshold"
	OpenAIAutoResetCredit5hDisabledExtraKey  = "auto_reset_credit_5h_disabled"
	OpenAIAutoResetCredit7dDisabledExtraKey  = "auto_reset_credit_7d_disabled"
	OpenAIAutoResetCreditStateExtraKey       = "codex_auto_reset_credit_state"

	openAIAutoResetCreditDefaultThreshold = 1.0
	openAIAutoResetCreditMinimumThreshold = 0.001
)

// OpenAIAutoResetCreditConfig 是账号级自动用卡配置。阈值采用 0-1 比例，
// 避免后端调度与前端百分比展示混用同一数值语义。
type OpenAIAutoResetCreditConfig struct {
	Enabled     bool
	Threshold5h float64
	Threshold7d float64
	Disabled5h  bool
	Disabled7d  bool
}

// ResolveOpenAIAutoResetCreditConfig 只接受 OpenAI OAuth 母账号；历史账号未配置时
// 始终保持关闭，防止升级后产生意外消费。
func ResolveOpenAIAutoResetCreditConfig(account *Account) OpenAIAutoResetCreditConfig {
	config := OpenAIAutoResetCreditConfig{
		Threshold5h: openAIAutoResetCreditDefaultThreshold,
		Threshold7d: openAIAutoResetCreditDefaultThreshold,
	}
	if !IsOpenAIAutoResetCreditAccount(account) || account.Extra == nil {
		return config
	}
	// Historical strings and numbers do not grant consent to spend credits.
	config.Enabled, _ = account.Extra[OpenAIAutoResetCreditEnabledExtraKey].(bool)
	config.Disabled5h = resolveAutoResetBool(account.Extra, OpenAIAutoResetCredit5hDisabledExtraKey)
	config.Disabled7d = resolveAutoResetBool(account.Extra, OpenAIAutoResetCredit7dDisabledExtraKey)
	if value, ok := resolveAutoResetNumber(account.Extra, OpenAIAutoResetCredit5hThresholdExtraKey); ok && isValidOpenAIAutoResetThreshold(value) {
		config.Threshold5h = value
	}
	if value, ok := resolveAutoResetNumber(account.Extra, OpenAIAutoResetCredit7dThresholdExtraKey); ok && isValidOpenAIAutoResetThreshold(value) {
		config.Threshold7d = value
	}
	return config
}

func IsOpenAIAutoResetCreditAccount(account *Account) bool {
	return account != nil && account.Platform == PlatformOpenAI && account.Type == AccountTypeOAuth && !account.IsShadow()
}

func parseOpenAIAutoResetThreshold(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case json.Number:
		parsed, err := typed.Float64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func isValidOpenAIAutoResetThreshold(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= openAIAutoResetCreditMinimumThreshold && value <= 1
}

const (
	OpenAIAutoResetStatusChecking  = "checking"
	OpenAIAutoResetStatusAvailable = "available"
	OpenAIAutoResetStatusResetting = "resetting"
	OpenAIAutoResetStatusSuccess   = "success"
	OpenAIAutoResetStatusNoCredit  = "no_credit"
	OpenAIAutoResetStatusFailed    = "failed"
)

type OpenAIAutoResetCreditState struct {
	Status            string `json:"status"`
	TriggerWindow     string `json:"trigger_window,omitempty"`
	AvailableCount    int    `json:"available_count"`
	CheckedAt         string `json:"checked_at,omitempty"`
	LastResultAt      string `json:"last_result_at,omitempty"`
	ErrorCode         string `json:"error_code,omitempty"`
	AttemptCycleHash  string `json:"attempt_cycle_hash,omitempty"`
	AttemptCreditHash string `json:"attempt_credit_hash,omitempty"`
}

func resolveAutoResetBool(extra map[string]any, key string) bool {
	value, _ := extra[key].(bool)
	return value
}
func resolveAutoResetNumber(extra map[string]any, key string) (float64, bool) {
	return parseOpenAIAutoResetThreshold(extra[key])
}
func OpenAIAutoResetStateFromExtra(extra map[string]any) *OpenAIAutoResetCreditState {
	switch value := extra[OpenAIAutoResetCreditStateExtraKey].(type) {
	case *OpenAIAutoResetCreditState:
		if value != nil {
			copy := *value
			return &copy
		}
	case OpenAIAutoResetCreditState:
		return &value
	case map[string]any:
		str := func(key string) string { v, _ := value[key].(string); return v }
		n, _ := parseOpenAIAutoResetThreshold(value["available_count"])
		if status := str("status"); status != "" {
			return &OpenAIAutoResetCreditState{Status: status, TriggerWindow: str("trigger_window"), AvailableCount: int(n), CheckedAt: str("checked_at"), LastResultAt: str("last_result_at"), ErrorCode: str("error_code"), AttemptCycleHash: str("attempt_cycle_hash"), AttemptCreditHash: str("attempt_credit_hash")}
		}
	}
	return nil
}
func OpenAIAutoResetStateStale(state *OpenAIAutoResetCreditState, now time.Time) bool {
	if state == nil {
		return true
	}
	at, err := time.Parse(time.RFC3339, state.CheckedAt)
	return err != nil || at.After(now) || now.Sub(at) >= 10*time.Minute
}
