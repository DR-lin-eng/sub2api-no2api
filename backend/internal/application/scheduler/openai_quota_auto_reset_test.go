package scheduler

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func cloneOpenAIAutoResetExtra(source map[string]any) map[string]any {
	out := make(map[string]any, len(source))
	for k, v := range source {
		out[k] = v
	}
	return out
}
func TestShouldAutoPauseOpenAIAccountByQuota_AutoResetCreditStates(t *testing.T) {
	now := time.Now().UTC()
	baseExtra := map[string]any{
		domain.OpenAIAutoResetCreditEnabledExtraKey:     true,
		domain.OpenAIAutoResetCredit5hThresholdExtraKey: 1.0,
		domain.OpenAIAutoResetCredit7dThresholdExtraKey: 1.0,
		"auto_pause_5h_threshold":                       0.8,
		"auto_pause_7d_disabled":                        true,
		"codex_5h_used_percent":                         90.0,
		"codex_usage_updated_at":                        now.Format(time.RFC3339),
		"codex_5h_reset_at":                             now.Add(time.Hour).Format(time.RFC3339),
	}

	t.Run("卡状态未知时暂停并触发异步查询", func(t *testing.T) {
		account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: cloneOpenAIAutoResetExtra(baseExtra)}
		paused, decision := ShouldAutoPauseOpenAIAccountByQuota(context.Background(), account)
		require.True(t, paused)
		require.Equal(t, "quota_auto_reset_credit_check_5h", decision.Reason)
	})

	t.Run("明确有卡时允许继续到用卡阈值", func(t *testing.T) {
		extra := cloneOpenAIAutoResetExtra(baseExtra)
		extra[domain.OpenAIAutoResetCreditStateExtraKey] = domain.OpenAIAutoResetCreditState{
			Status: domain.OpenAIAutoResetStatusAvailable, AvailableCount: 1, CheckedAt: now.Format(time.RFC3339),
		}
		account := &domain.Account{ID: 2, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: extra}
		paused, _ := ShouldAutoPauseOpenAIAccountByQuota(context.Background(), account)
		require.False(t, paused)
	})

	t.Run("达到用卡阈值后即使有卡也退出调度", func(t *testing.T) {
		extra := cloneOpenAIAutoResetExtra(baseExtra)
		extra["codex_5h_used_percent"] = 100.0
		extra[domain.OpenAIAutoResetCreditStateExtraKey] = domain.OpenAIAutoResetCreditState{
			Status: domain.OpenAIAutoResetStatusAvailable, AvailableCount: 1, CheckedAt: now.Format(time.RFC3339),
		}
		account := &domain.Account{ID: 3, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: extra}
		paused, decision := ShouldAutoPauseOpenAIAccountByQuota(context.Background(), account)
		require.True(t, paused)
		require.Equal(t, "quota_auto_reset_pending_5h", decision.Reason)
	})

	t.Run("只选7d时5h满额不触发自动用卡", func(t *testing.T) {
		extra := cloneOpenAIAutoResetExtra(baseExtra)
		extra[domain.OpenAIAutoResetCredit5hDisabledExtraKey] = true
		extra["auto_pause_5h_disabled"] = true
		extra["codex_5h_used_percent"] = 100.0
		extra[domain.OpenAIAutoResetCreditStateExtraKey] = domain.OpenAIAutoResetCreditState{
			Status: domain.OpenAIAutoResetStatusAvailable, AvailableCount: 1, CheckedAt: now.Format(time.RFC3339),
		}
		account := &domain.Account{ID: 5, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: extra}
		paused, decision := ShouldAutoPauseOpenAIAccountByQuota(context.Background(), account)
		require.False(t, paused)
		require.Empty(t, decision.Reason)
	})

	t.Run("只选7d且双窗都达普通暂停阈值时仍保留5h普通暂停", func(t *testing.T) {
		extra := cloneOpenAIAutoResetExtra(baseExtra)
		extra[domain.OpenAIAutoResetCredit5hDisabledExtraKey] = true
		extra["auto_pause_5h_threshold"] = 0.8
		extra["auto_pause_7d_disabled"] = false
		extra["auto_pause_7d_threshold"] = 0.8
		extra["codex_5h_used_percent"] = 95.0
		extra["codex_7d_used_percent"] = 85.0
		extra["codex_7d_reset_at"] = now.Add(24 * time.Hour).Format(time.RFC3339)
		extra[domain.OpenAIAutoResetCreditStateExtraKey] = domain.OpenAIAutoResetCreditState{
			Status: domain.OpenAIAutoResetStatusAvailable, AvailableCount: 1, CheckedAt: now.Format(time.RFC3339),
		}
		account := &domain.Account{ID: 6, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: extra}
		paused, decision := ShouldAutoPauseOpenAIAccountByQuota(context.Background(), account)
		require.True(t, paused)
		require.Equal(t, "5h", decision.Window)
		require.Empty(t, decision.Reason)
	})

	t.Run("只选5h且双窗都达普通暂停阈值时仍保留7d普通暂停", func(t *testing.T) {
		extra := cloneOpenAIAutoResetExtra(baseExtra)
		extra[domain.OpenAIAutoResetCredit7dDisabledExtraKey] = true
		extra["auto_pause_5h_threshold"] = 0.8
		extra["auto_pause_7d_disabled"] = false
		extra["auto_pause_7d_threshold"] = 0.8
		extra["codex_5h_used_percent"] = 85.0
		extra["codex_7d_used_percent"] = 95.0
		extra["codex_7d_reset_at"] = now.Add(24 * time.Hour).Format(time.RFC3339)
		extra[domain.OpenAIAutoResetCreditStateExtraKey] = domain.OpenAIAutoResetCreditState{
			Status: domain.OpenAIAutoResetStatusAvailable, AvailableCount: 1, CheckedAt: now.Format(time.RFC3339),
		}
		account := &domain.Account{ID: 7, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: extra}
		paused, decision := ShouldAutoPauseOpenAIAccountByQuota(context.Background(), account)
		require.True(t, paused)
		require.Equal(t, "7d", decision.Window)
		require.Empty(t, decision.Reason)
	})

	t.Run("只选7d且5h与7d均满额时按7d触发自动用卡", func(t *testing.T) {
		extra := cloneOpenAIAutoResetExtra(baseExtra)
		extra[domain.OpenAIAutoResetCredit5hDisabledExtraKey] = true
		extra["auto_pause_5h_threshold"] = 0.8
		extra["auto_pause_7d_disabled"] = false
		extra["auto_pause_7d_threshold"] = 0.8
		extra["codex_5h_used_percent"] = 100.0
		extra["codex_7d_used_percent"] = 100.0
		extra["codex_7d_reset_at"] = now.Add(24 * time.Hour).Format(time.RFC3339)
		account := &domain.Account{ID: 8, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: extra}
		paused, decision := ShouldAutoPauseOpenAIAccountByQuota(context.Background(), account)
		require.True(t, paused)
		require.Equal(t, "7d", decision.Window)
		require.Equal(t, "quota_auto_reset_pending_7d", decision.Reason)
	})

	t.Run("自然窗口重置后清除动态阻塞", func(t *testing.T) {
		extra := cloneOpenAIAutoResetExtra(baseExtra)
		extra["codex_5h_used_percent"] = 100.0
		extra["codex_5h_reset_at"] = now.Add(-time.Second).Format(time.RFC3339)
		extra[domain.OpenAIAutoResetCreditStateExtraKey] = domain.OpenAIAutoResetCreditState{
			Status: domain.OpenAIAutoResetStatusFailed, TriggerWindow: "5h", ErrorCode: "RESET_FAILED",
		}
		account := &domain.Account{ID: 4, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: extra}
		paused, _ := ShouldAutoPauseOpenAIAccountByQuota(context.Background(), account)
		require.False(t, paused)
	})
}
