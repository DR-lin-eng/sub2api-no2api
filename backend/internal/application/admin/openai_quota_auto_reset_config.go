package admin

import (
	"encoding/json"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"math"
	"net/http"
	"strconv"
	"strings"
)

const (
	openAIAutoResetCreditDefaultThreshold = 1.0
	openAIAutoResetCreditMinimumThreshold = 0.001
)

func NormalizeOpenAIAutoResetCreditExtra(platform, accountType string, isShadow bool, extra map[string]any) (map[string]any, error) {
	if extra == nil {
		return nil, nil
	}
	normalized := cloneOpenAIAutoResetExtra(extra)
	delete(normalized, domain.OpenAIAutoResetCreditStateExtraKey)

	_, hasEnabled := normalized[domain.OpenAIAutoResetCreditEnabledExtraKey]
	_, has5h := normalized[domain.OpenAIAutoResetCredit5hThresholdExtraKey]
	_, has7d := normalized[domain.OpenAIAutoResetCredit7dThresholdExtraKey]
	_, hasDisabled5h := normalized[domain.OpenAIAutoResetCredit5hDisabledExtraKey]
	_, hasDisabled7d := normalized[domain.OpenAIAutoResetCredit7dDisabledExtraKey]
	if !hasEnabled && !has5h && !has7d && !hasDisabled5h && !hasDisabled7d {
		return normalized, nil
	}
	if platform != domain.PlatformOpenAI || accountType != domain.AccountTypeOAuth || isShadow {
		return nil, infraerrors.New(http.StatusBadRequest, "OPENAI_AUTO_RESET_CREDIT_ACCOUNT_INVALID", "automatic reset credits are only supported for OpenAI OAuth parent accounts")
	}

	enabled := false
	if hasEnabled {
		value, ok := normalized[domain.OpenAIAutoResetCreditEnabledExtraKey].(bool)
		if !ok {
			return nil, infraerrors.New(http.StatusBadRequest, "OPENAI_AUTO_RESET_CREDIT_ENABLED_INVALID", "auto_reset_credit_enabled must be a boolean")
		}
		enabled = value
	}
	for _, key := range []string{
		domain.OpenAIAutoResetCredit5hDisabledExtraKey,
		domain.OpenAIAutoResetCredit7dDisabledExtraKey,
	} {
		if value, ok := normalized[key]; ok {
			if _, valid := value.(bool); !valid {
				return nil, infraerrors.Newf(http.StatusBadRequest, "OPENAI_AUTO_RESET_CREDIT_CONDITION_INVALID", "%s must be a boolean", key)
			}
		}
	}
	if enabled && normalized[domain.OpenAIAutoResetCredit5hDisabledExtraKey] == true && normalized[domain.OpenAIAutoResetCredit7dDisabledExtraKey] == true {
		return nil, infraerrors.New(http.StatusBadRequest, "OPENAI_AUTO_RESET_CREDIT_CONDITION_REQUIRED", "at least one automatic reset credit condition must be selected")
	}
	for _, key := range []string{
		domain.OpenAIAutoResetCredit5hThresholdExtraKey,
		domain.OpenAIAutoResetCredit7dThresholdExtraKey,
	} {
		raw, ok := normalized[key]
		if !ok {
			if enabled {
				normalized[key] = openAIAutoResetCreditDefaultThreshold
			}
			continue
		}
		value, valid := parseOpenAIAutoResetThreshold(raw)
		if !valid || !isValidOpenAIAutoResetThreshold(value) {
			return nil, infraerrors.Newf(http.StatusBadRequest, "OPENAI_AUTO_RESET_CREDIT_THRESHOLD_INVALID", "%s must be between 0.001 and 1.0", key)
		}
		normalized[key] = value
	}
	return normalized, nil
}

func stripOpenAIAutoResetCreditManagedExtra(extra map[string]any, stripConfig bool) map[string]any {
	if extra == nil {
		return nil
	}
	delete(extra, domain.OpenAIAutoResetCreditStateExtraKey)
	if stripConfig {
		delete(extra, domain.OpenAIAutoResetCreditEnabledExtraKey)
		delete(extra, domain.OpenAIAutoResetCredit5hThresholdExtraKey)
		delete(extra, domain.OpenAIAutoResetCredit7dThresholdExtraKey)
		delete(extra, domain.OpenAIAutoResetCredit5hDisabledExtraKey)
		delete(extra, domain.OpenAIAutoResetCredit7dDisabledExtraKey)
	}
	return extra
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

func cloneOpenAIAutoResetExtra(source map[string]any) map[string]any {
	if source == nil {
		return nil
	}
	cloned := make(map[string]any, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

// validateOpenAIAutoResetCreditPatch validates against each target's saved
// settings, so a partial update cannot disable the last selected window.
func validateOpenAIAutoResetCreditPatch(account *domain.Account, patch map[string]any) error {
	merged := cloneOpenAIAutoResetExtra(account.Extra)
	if merged == nil {
		merged = make(map[string]any)
	}
	for key, value := range patch {
		merged[key] = value
	}
	_, err := NormalizeOpenAIAutoResetCreditExtra(account.Platform, account.Type, account.IsShadow(), merged)
	return err
}
func hasOpenAIAutoResetCreditPatch(extra map[string]any) bool {
	for _, key := range []string{domain.OpenAIAutoResetCreditEnabledExtraKey, domain.OpenAIAutoResetCredit5hThresholdExtraKey, domain.OpenAIAutoResetCredit7dThresholdExtraKey, domain.OpenAIAutoResetCredit5hDisabledExtraKey, domain.OpenAIAutoResetCredit7dDisabledExtraKey} {
		if _, ok := extra[key]; ok {
			return true
		}
	}
	return false
}
