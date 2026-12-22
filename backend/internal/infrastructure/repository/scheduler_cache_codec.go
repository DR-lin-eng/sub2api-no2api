package repository

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
)

func ptrTime(t time.Time) *time.Time {
	return &t
}

func toRedisInt64(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	case string:
		parsed, _ := strconv.ParseInt(typed, 10, 64)
		return parsed
	case []byte:
		parsed, _ := strconv.ParseInt(string(typed), 10, 64)
		return parsed
	default:
		parsed, _ := strconv.ParseInt(fmt.Sprint(value), 10, 64)
		return parsed
	}
}

func schedulerLastUsedMillis(value time.Time) (int64, error) {
	if _, err := value.MarshalJSON(); err != nil {
		return 0, err
	}
	return value.UTC().UnixMilli(), nil
}

func applySchedulerLastUsed(account *domain.Account, value any) error {
	if account == nil || value == nil {
		return nil
	}
	var raw string
	switch typed := value.(type) {
	case string:
		raw = typed
	case []byte:
		raw = string(typed)
	default:
		return fmt.Errorf("unexpected last_used cache type: %T", value)
	}
	millis, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid last_used cache value %q: %w", raw, err)
	}
	lastUsedAt := time.UnixMilli(millis).UTC()
	if account.LastUsedAt == nil || lastUsedAt.After(*account.LastUsedAt) {
		account.LastUsedAt = ptrTime(lastUsedAt)
	}
	return nil
}

func decodeCachedAccount(val any) (*domain.Account, error) {
	var payload []byte
	switch raw := val.(type) {
	case string:
		payload = []byte(raw)
	case []byte:
		payload = raw
	default:
		return nil, fmt.Errorf("unexpected account cache type: %T", val)
	}
	var account domain.Account
	if err := json.Unmarshal(payload, &account); err != nil {
		return nil, err
	}
	account.PrepareMappingSnapshot()
	return &account, nil
}

func marshalSchedulerCacheAccount(account domain.Account) ([]byte, []byte, error) {
	// Hydration needs account configuration and group membership, not expanded
	// group objects (also repeated in AccountGroups). Keep the caller's graph intact.
	account.Groups = nil
	account.AccountGroups = filterSchedulerAccountGroups(account.AccountGroups)
	fullPayload, err := json.Marshal(account)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal account: %w", err)
	}
	metaPayload, err := json.Marshal(buildSchedulerMetadataAccount(account))
	if err != nil {
		return nil, nil, fmt.Errorf("marshal account metadata: %w", err)
	}
	return fullPayload, metaPayload, nil
}

func buildSchedulerMetadataAccount(account domain.Account) domain.Account {
	extra := filterSchedulerExtra(account.Extra)
	credentials := filterSchedulerCredentials(account.Credentials)
	if account.IsSystemOneCapable() && !account.HasExplicitModelMapping() {
		// Presence distinguishes an intentionally empty list from metadata
		// emitted by an older node which did not project allowed_models.
		if extra == nil {
			extra = make(map[string]any, 1)
		}
		extra[domain.OllamaCloudAllowedModelsExtraKey] = account.GetConfiguredAllowedModels()
	}
	if account.IsGrokOAuth() {
		tier := xai.SubscriptionTierFromJWT(account.GetCredential("access_token"))
		if tier == "" {
			tier = account.GetCredential("subscription_tier")
		}
		if tier != "" {
			if credentials == nil {
				credentials = make(map[string]any, 1)
			}
			credentials["subscription_tier"] = tier
		}
	}
	// Canonicalize legacy account settings before the scheduler drops credentials.
	if account.IsOpenAIOAuth() || account.IsOpenAIApiKey() {
		if override := account.CodexVideoReadBridgeOverride(); override != nil {
			if extra == nil {
				extra = make(map[string]any)
			}
			extra[domain.CodexVideoReadBridgeExtraKey] = *override
		}
	}
	if account.IsOpenAIOAuth() {
		// The slim snapshot needs eligibility, never a copy of the principal.
		if strings.TrimSpace(account.GetChatGPTAccountID()) != "" {
			if extra == nil {
				extra = make(map[string]any)
			}
			extra[domain.VideoReadPrincipalPresentKey] = true
		}
		if virtualClientKey := account.CodexVirtualClientKey(); virtualClientKey != "" {
			if extra == nil {
				extra = make(map[string]any, 1)
			}
			// This namespace is intentionally non-credential state. Keeping it in
			// metadata lets request predicates identify the owner principal before
			// Scheduler V2 hydrates the selected account's full credential payload.
			extra[domain.CodexVirtualClientKeyExtraKey] = virtualClientKey
		}
	}
	return domain.Account{
		ID:                      account.ID,
		Name:                    account.Name,
		Platform:                account.Platform,
		Type:                    account.Type,
		Concurrency:             account.Concurrency,
		LoadFactor:              account.LoadFactor,
		Priority:                account.Priority,
		RateMultiplier:          account.RateMultiplier,
		Status:                  account.Status,
		LastUsedAt:              account.LastUsedAt,
		ExpiresAt:               account.ExpiresAt,
		AutoPauseOnExpired:      account.AutoPauseOnExpired,
		Schedulable:             account.Schedulable,
		RateLimitedAt:           account.RateLimitedAt,
		RateLimitResetAt:        account.RateLimitResetAt,
		OverloadUntil:           account.OverloadUntil,
		TempUnschedulableUntil:  account.TempUnschedulableUntil,
		TempUnschedulableReason: account.TempUnschedulableReason,
		SessionWindowStart:      account.SessionWindowStart,
		SessionWindowEnd:        account.SessionWindowEnd,
		SessionWindowStatus:     account.SessionWindowStatus,
		ParentAccountID:         account.ParentAccountID,
		QuotaDimension:          account.QuotaDimension,
		EgressMode:              account.EgressMode,
		EgressBinding:           account.EgressBinding,
		AccountGroups:           filterSchedulerAccountGroups(account.AccountGroups),
		GroupIDs:                filterSchedulerGroupIDs(account.GroupIDs, account.AccountGroups),
		Credentials:             credentials,
		Extra:                   extra,
	}
}

func filterSchedulerAccountGroups(accountGroups []domain.AccountGroup) []domain.AccountGroup {
	if len(accountGroups) == 0 {
		return nil
	}

	filtered := make([]domain.AccountGroup, 0, len(accountGroups))
	for _, ag := range accountGroups {
		if ag.GroupID <= 0 {
			continue
		}
		filtered = append(filtered, domain.AccountGroup{
			AccountID: ag.AccountID,
			GroupID:   ag.GroupID,
			Priority:  ag.Priority,
			CreatedAt: ag.CreatedAt,
		})
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

func filterSchedulerGroupIDs(groupIDs []int64, accountGroups []domain.AccountGroup) []int64 {
	if len(groupIDs) == 0 && len(accountGroups) == 0 {
		return nil
	}

	seen := make(map[int64]struct{}, len(groupIDs)+len(accountGroups))
	filtered := make([]int64, 0, len(groupIDs)+len(accountGroups))
	for _, id := range groupIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		filtered = append(filtered, id)
	}
	for _, ag := range accountGroups {
		if ag.GroupID <= 0 {
			continue
		}
		if _, ok := seen[ag.GroupID]; ok {
			continue
		}
		seen[ag.GroupID] = struct{}{}
		filtered = append(filtered, ag.GroupID)
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

func filterSchedulerCredentials(credentials map[string]any) map[string]any {
	if len(credentials) == 0 {
		return nil
	}
	keys := []string{
		"model_mapping",
		"media_protocol",
		"compact_model_mapping",
		"compact_model_fallbacks",
		"openai_capabilities",
		"auth_mode",
		"openai_auth_mode",
		"api_key",
		"project_id",
		"oauth_type",
		"plan_type",
	}
	filtered := make(map[string]any)
	for _, key := range keys {
		if value, ok := credentials[key]; ok && value != nil {
			filtered[key] = value
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

func filterSchedulerExtra(extra map[string]any) map[string]any {
	if len(extra) == 0 {
		return nil
	}
	keys := []string{
		"quota_limit",
		"quota_used",
		"quota_daily_limit",
		"quota_daily_used",
		"quota_daily_start",
		"quota_daily_reset_mode",
		"quota_daily_reset_hour",
		"quota_weekly_limit",
		"quota_weekly_used",
		"quota_weekly_start",
		"quota_weekly_reset_mode",
		"quota_weekly_reset_day",
		"quota_weekly_reset_hour",
		"quota_reset_timezone",
		"mixed_scheduling",
		"window_cost_limit",
		"window_cost_sticky_reserve",
		"max_sessions",
		"session_idle_timeout_minutes",
		"base_rpm",
		"rpm_strategy",
		"rpm_sticky_buffer",
		"openai_compact_mode",
		"openai_compact_supported",
		"openai_passthrough",
		"openai_oauth_passthrough",
		"openai_passthrough_model_filter",
		domain.AccountExtraOpenAIImageSizeTiers,
		"openai_oauth_responses_websockets_v2_enabled",
		"openai_oauth_responses_websockets_v2_mode",
		"openai_apikey_responses_websockets_v2_enabled",
		"openai_apikey_responses_websockets_v2_mode",
		"responses_websockets_v2_enabled",
		"openai_ws_enabled",
		"openai_ws_force_http",
		"openai_responses_mode",
		"openai_responses_supported",
		"codex_5h_used_percent",
		"codex_7d_used_percent",
		"codex_5h_reset_at",
		"codex_7d_reset_at",
		"codex_5h_reset_after_seconds",
		"codex_7d_reset_after_seconds",
		"codex_usage_updated_at",
		"auto_pause_5h_threshold",
		"auto_pause_7d_threshold",
		"auto_reset_credit_enabled",
		"auto_reset_credit_5h_threshold", "auto_reset_credit_7d_threshold",
		"auto_reset_credit_5h_disabled", "auto_reset_credit_7d_disabled",
		"codex_auto_reset_credit_state",
		"auto_pause_5h_disabled",
		"auto_pause_7d_disabled",
		domain.CodexPrewarmContinuationExtraKey,
		domain.CodexThinkingTagNormalizationExtraKey,
		"codex_fingerprint_mode",
		domain.AutoDisableOnUpstreamInsufficientBalanceExtraKey,
		"model_rate_limits",
		appsettings.UpstreamBillingProbeExtraKey,
		domain.GrokMediaEligibleExtraKey,
		"grok_billing_snapshot",
		domain.OAuthSupportedModelsExtraKey,
		openaiupstream.OAuthSupportedModelsSyncedAtExtraKey,
		domain.OpenAIOAuthSupportedModelsExtraKey,
		appaccounts.OpenAIOAuthSupportedModelsSyncedAtExtraKey,
	}
	filtered := make(map[string]any)
	for _, key := range keys {
		if value, ok := extra[key]; ok && value != nil {
			if key == appsettings.UpstreamBillingProbeExtraKey {
				filteredProbe := filterSchedulerUpstreamBillingProbe(value)
				if filteredProbe == nil {
					continue
				}
				value = filteredProbe
			}
			filtered[key] = value
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

func filterSchedulerUpstreamBillingProbe(value any) map[string]any {
	source, ok := value.(map[string]any)
	if !ok {
		return nil
	}

	status, ok := source["status"].(string)
	if !ok || status == "" {
		return nil
	}
	filtered := map[string]any{"status": status}
	for _, key := range []string{"received_at", "fresh_until", "next_probe_at"} {
		if field, exists := source[key]; exists && field != nil {
			filtered[key] = field
		}
	}
	data, ok := source["data"].(map[string]any)
	if !ok {
		return filtered
	}
	filteredData := make(map[string]any)
	for _, key := range []string{
		"billing_scope",
		"resolved_rate_multiplier",
		"peak_rate_enabled",
		"peak_start",
		"peak_end",
		"peak_rate_multiplier",
		"timezone",
	} {
		if field, exists := data[key]; exists && field != nil {
			filteredData[key] = field
		}
	}
	if len(filteredData) > 0 {
		filtered["data"] = filteredData
	}
	return filtered
}
