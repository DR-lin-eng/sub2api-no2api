package protocol

import (
	"time"
)

const (
	// antigravityRefreshWindow Antigravity token 提前刷新窗口：15分钟
	// Google OAuth token 有效期55分钟，提前15分钟刷新
	AntigravityRefreshWindow = 15 * time.Minute

	AntigravityForceTokenRefreshExtraKey       = "antigravity_force_token_refresh"
	AntigravityForceTokenRefreshReasonExtraKey = "antigravity_force_token_refresh_reason"
	AntigravityForceTokenRefreshAtExtraKey     = "antigravity_force_token_refresh_at"
)

func AntigravityForceTokenRefreshExtra(reason string) map[string]any {
	return map[string]any{
		AntigravityForceTokenRefreshExtraKey:       true,
		AntigravityForceTokenRefreshReasonExtraKey: reason,
		AntigravityForceTokenRefreshAtExtraKey:     time.Now().UTC().Format(time.RFC3339),
	}
}
