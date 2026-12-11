package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// noAvailableOpenAISelectionError builds the standard "no account available" error
// while preserving the compact-specific error when applicable.
func NormalizeOpenAICompatiblePlatform(platform string) string {
	switch platform {
	case domain.PlatformGrok, domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformMultimodal:
		return platform
	default:
		return domain.PlatformOpenAI
	}
}

// details carries an optional machine-parseable exclusion summary (e.g.
// "pool=2, filtered: quota_auto_pause_7d=1 runtime_blocked=1") appended in
// parentheses. It is for server-side logs / ops diagnostics only: handlers
// never forward this error text to OpenAI-platform clients (they respond with
// the generic classification message). Callers that must preserve the legacy
// message pass "".
func NoAvailableOpenAISelectionError(requestedModel string, compactBlocked bool, details string) error {
	if compactBlocked {
		return ErrNoAvailableCompactAccounts
	}
	message := "no available OpenAI accounts"
	if requestedModel != "" {
		message = fmt.Sprintf("no available OpenAI accounts supporting model: %s", requestedModel)
	}
	if details != "" {
		message += " (" + details + ")"
	}
	return openAINoAvailableSelectionError{message: message}
}

type openAINoAvailableSelectionError struct {
	message string
}

func (e openAINoAvailableSelectionError) Error() string {
	return e.message
}

func (e openAINoAvailableSelectionError) Unwrap() error {
	return domain.ErrNoAvailableAccounts
}

// openAICompactSupportTier classifies an OpenAI-compatible account by compact capability.
// 0 = explicitly unsupported, 1 = unknown / not yet probed, 2 = explicitly supported.
func OpenAICompactSupportTier(account *domain.Account) int {
	if account == nil {
		return 0
	}
	if account.IsGrok() {
		return 2
	}
	if !account.IsOpenAI() {
		return 0
	}
	supported, known := account.OpenAICompactSupportKnown()
	if !known {
		return 1
	}
	if supported {
		return 2
	}
	return 0
}

type OpenAIQuotaAutoPauseDecision struct {
	Window      string  `json:"-" yaml:"-"`
	Threshold   float64 `json:"-" yaml:"-"`
	Utilization float64 `json:"-" yaml:"-"`
	Reason      string  `json:"-" yaml:"-"`
}

func ShouldAutoPauseOpenAIAccountByQuota(ctx context.Context, account *domain.Account) (bool, OpenAIQuotaAutoPauseDecision) {
	if account == nil || !account.IsOpenAI() {
		return false, OpenAIQuotaAutoPauseDecision{}
	}
	if account.Extra[domain.OpenAIAutoResetCreditEnabledExtraKey] == true {
		if config := domain.ResolveOpenAIAutoResetCreditConfig(account); config.Enabled {
			return shouldAutoPauseOpenAIAutoReset(ctx, account, config)
		}
	}
	// The opt-in Codex prewarm-continuation flow must reach upstream even when
	// the locally cached 5h/7d utilization crosses an auto-pause threshold.
	// Other schedulability checks remain owned by their existing gates.
	if account.IsCodexPrewarmContinuationEnabled() {
		return false, OpenAIQuotaAutoPauseDecision{}
	}
	// Per-account explicit-disable flags must take precedence over the global default.
	// Without these, leaving the account threshold blank means "use global default",
	// so an admin has no way to exempt a single account from auto-pause once a global
	// default exists. The disable flag is per-window so an account can opt out of
	// only 5h or only 7d auto-pause.
	disabled5h := ResolveAccountExtraBool(account.Extra, "auto_pause_5h_disabled")
	disabled7d := ResolveAccountExtraBool(account.Extra, "auto_pause_7d_disabled")
	threshold5h, threshold7d := ResolveOpenAIQuotaAutoPauseThresholds(ctx, account)
	now := time.Now()
	if !disabled5h && threshold5h > 0 {
		if utilization, ok := ResolveOpenAIQuotaUtilization(account.Extra, "5h", now); ok && utilization >= threshold5h {
			return true, OpenAIQuotaAutoPauseDecision{Window: "5h", Threshold: threshold5h, Utilization: utilization}
		}
	}
	if !disabled7d && threshold7d > 0 {
		if utilization, ok := ResolveOpenAIQuotaUtilization(account.Extra, "7d", now); ok && utilization >= threshold7d {
			return true, OpenAIQuotaAutoPauseDecision{Window: "7d", Threshold: threshold7d, Utilization: utilization}
		}
	}
	return false, OpenAIQuotaAutoPauseDecision{}
}

// ResolveAccountExtraBool reads a bool-like value from account extra, tolerating
// the few shapes JSON unmarshalling may produce (real bool, "true"/"false"
// strings, 0/1 numbers).
func ResolveAccountExtraBool(extra map[string]any, key string) bool {
	if len(extra) == 0 {
		return false
	}
	value, ok := extra[key]
	if !ok || value == nil {
		return false
	}
	switch v := value.(type) {
	case bool:
		return v
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(v))
		return err == nil && parsed
	case float64:
		return v != 0
	case float32:
		return v != 0
	case int:
		return v != 0
	case int64:
		return v != 0
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i != 0
		}
	}
	return false
}

func ResolveOpenAIQuotaAutoPauseThresholds(ctx context.Context, account *domain.Account) (float64, float64) {
	threshold5h, _ := gatewayprotocol.ResolveAccountExtraNumber(account.Extra, "auto_pause_5h_threshold")
	threshold7d, _ := gatewayprotocol.ResolveAccountExtraNumber(account.Extra, "auto_pause_7d_threshold")
	threshold5h = gatewayprotocol.Clamp01(threshold5h)
	threshold7d = gatewayprotocol.Clamp01(threshold7d)
	if threshold5h > 0 && threshold7d > 0 {
		return threshold5h, threshold7d
	}
	settings := openAIQuotaAutoPauseSettingsFromContext(ctx)
	if threshold5h <= 0 {
		threshold5h = gatewayprotocol.Clamp01(settings.DefaultThreshold5h)
	}
	if threshold7d <= 0 {
		threshold7d = gatewayprotocol.Clamp01(settings.DefaultThreshold7d)
	}
	return threshold5h, threshold7d
}

// resolveOpenAIQuotaUtilization returns the current utilization ratio (0..1) for the
// given Codex usage window. ok=false means there is no usable signal to pause on:
// either no snapshot exists, the window has rolled over, or an old snapshot has
// no known future reset. The stale guard matters because a paused account stops
// receiving requests, so its snapshot is never refreshed from upstream headers —
// without this check an old used_percent would keep the account paused forever even
// after the real window reset.
func ResolveOpenAIQuotaUtilization(extra map[string]any, window string, now time.Time) (float64, bool) {
	usedPercent := ReadOpenAIQuotaUsedPercent(extra, window)
	if usedPercent <= 0 {
		return 0, false
	}
	if gatewayprotocol.OpenAIQuotaWindowReset(extra, window, now) {
		return 0, false
	}
	// 快照过于陈旧且没有明确的未来重置时间时，不再据此暂停。放行后下一次响应头
	// 会刷新快照实现自愈，避免账号在错误/过期的 used% 上被永久跳过（issue #2994）。
	if openAICodexSnapshotStaleForPause(extra, now) && !openAIQuotaWindowResetPending(extra, window, now) {
		return 0, false
	}
	return usedPercent / 100, true
}

func openAIQuotaWindowResetPending(extra map[string]any, window string, now time.Time) bool {
	resetAt, ok := gatewayprotocol.OpenAICodexWindowResetAt(extra, window)
	return ok && now.Before(resetAt)
}

// openAICodexSnapshotStaleForPause reports whether the Codex usage snapshot is stale
// enough that it should no longer keep an account auto-paused. It anchors on
// codex_usage_updated_at (always written by buildCodexUsageExtraUpdates). A missing or
// unparseable timestamp returns false (treated as fresh, so the account stays paused) —
// this is deliberate: it prevents any snapshot without a write time from silently escaping
// auto-pause, and a genuinely-exhausted account that is actively served refreshes the
// timestamp on every response so it never crosses the staleness bound.
func openAICodexSnapshotStaleForPause(extra map[string]any, now time.Time) bool {
	if len(extra) == 0 {
		return false
	}
	updatedRaw, ok := extra["codex_usage_updated_at"]
	if !ok {
		return false
	}
	updatedAt, err := gatewayprotocol.ParseTime(fmt.Sprint(updatedRaw))
	if err != nil {
		return false
	}
	return now.Sub(updatedAt) >= appsettings.OpenAICodexAutoPauseStaleAfter
}

func ReadOpenAIQuotaUsedPercent(extra map[string]any, window string) float64 {
	if len(extra) == 0 {
		return 0
	}
	if value, ok := gatewayprotocol.ResolveAccountExtraNumber(extra, "codex_"+window+"_used_percent"); ok {
		return value
	}
	return 0
}

type OpenAIQuotaAutoPauseCtxKey struct{}

func openAIQuotaAutoPauseSettingsFromContext(ctx context.Context) domain.OpsOpenAIAccountQuotaAutoPauseSettings {
	if ctx == nil {
		return domain.OpsOpenAIAccountQuotaAutoPauseSettings{}
	}
	settings, _ := ctx.Value(OpenAIQuotaAutoPauseCtxKey{}).(domain.OpsOpenAIAccountQuotaAutoPauseSettings)
	return settings
}
