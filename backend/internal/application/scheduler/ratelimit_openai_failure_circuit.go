package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

// SetOpenAIFailureCounterCache installs the cross-instance 429/502 counter.
func (s *RateLimitService) SetOpenAIFailureCounterCache(cache ports.OpenAIFailureCounterCache) {
	if s == nil {
		return
	}
	s.openAIFailureCounterCache = cache
}

// SetOpenAIQuotaLimitChecker installs the live quota confirmation used by the
// optional auto-disable guard.
func (s *RateLimitService) SetOpenAIQuotaLimitChecker(checker ports.OpenAIQuotaLimitChecker) {
	if s == nil {
		return
	}
	s.openAIQuotaLimitChecker = checker
}

// SetSettingService 设置系统设置服务（可选依赖）
func (s *RateLimitService) SetSettingService(settingService RateLimitSettingsReader) {
	s.settingService = nilcontract.Normalize(settingService)
}

const openAIFailurePolicyCacheTTL = 5 * time.Second

type cachedOpenAIFailurePolicySettings struct {
	settings  domain.RateLimit429CooldownSettings
	expiresAt int64
}

type openAIQuotaCheckResult struct {
	limited bool
	resetAt *time.Time
}

func (s *RateLimitService) openAIFailurePolicySettings(ctx context.Context) domain.RateLimit429CooldownSettings {
	defaults := appsettings.DefaultRateLimit429CooldownSettings()
	if defaults == nil {
		return domain.RateLimit429CooldownSettings{}
	}
	if s == nil {
		return *defaults
	}
	now := time.Now().UnixNano()
	if cached, ok := s.openAIFailurePolicyCache.Load().(*cachedOpenAIFailurePolicySettings); ok &&
		cached != nil && now < cached.expiresAt {
		return cached.settings
	}
	value, _, _ := s.openAIFailurePolicySF.Do("openai_failure_policy", func() (any, error) {
		checkNow := time.Now().UnixNano()
		if cached, ok := s.openAIFailurePolicyCache.Load().(*cachedOpenAIFailurePolicySettings); ok &&
			cached != nil && checkNow < cached.expiresAt {
			return cached.settings, nil
		}
		settings := *defaults
		if s.settingService != nil {
			if loaded, err := s.settingService.GetRateLimit429CooldownSettings(ctx); err == nil && loaded != nil {
				settings = *loaded
			}
		}
		s.openAIFailurePolicyCache.Store(&cachedOpenAIFailurePolicySettings{
			settings:  settings,
			expiresAt: time.Now().Add(openAIFailurePolicyCacheTTL).UnixNano(),
		})
		return settings, nil
	})
	if settings, ok := value.(domain.RateLimit429CooldownSettings); ok {
		return settings
	}
	return *defaults
}

// maybeAutoDisableOpenAIAccountOnFailure counts only account-scoped OpenAI OAuth
// 429 and 502 responses. The counter is shared by Redis so multiple gateway
// instances cannot independently miss the configured threshold.
func (s *RateLimitService) MaybeAutoDisableOpenAIAccountOnFailure(
	ctx context.Context,
	account *domain.Account,
	statusCode int,
	headers http.Header,
	responseBody []byte,
) bool {
	if s == nil || account == nil || !account.Schedulable || !account.IsOpenAIOAuth() ||
		(statusCode != http.StatusTooManyRequests && statusCode != http.StatusBadGateway) {
		return false
	}
	settings := s.openAIFailurePolicySettings(ctx)
	if !settings.AutoDisableEnabled || settings.AutoDisableThreshold <= 0 ||
		s.openAIFailureCounterCache == nil || s.accountRepo == nil {
		return false
	}
	countCtx, cancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
	count, err := s.openAIFailureCounterCache.IncrementOpenAIFailureCount(countCtx, account.ID)
	cancel()
	if err != nil {
		slog.Warn("openai_failure_counter_increment_failed", "account_id", account.ID, "status_code", statusCode, "error", err)
		return false
	}
	if count < int64(settings.AutoDisableThreshold) {
		return false
	}
	quotaConfirmed := false
	var quotaResetAt *time.Time
	if settings.AutoDisableQuotaCheckEnabled {
		if s.openAIQuotaLimitChecker == nil {
			slog.Warn("openai_failure_auto_disable_quota_check_unavailable", "account_id", account.ID, "status_code", statusCode, "count", count)
			return false
		}
		quotaCtx, quotaCancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
		value, quotaErr, _ := s.openAIQuotaCheckSF.Do(strconv.FormatInt(account.ID, 10), func() (any, error) {
			if checker, ok := s.openAIQuotaLimitChecker.(gatewayprotocol.OpenAIQuotaStatusChecker); ok {
				limited, resetAt, err := checker.QueryQuotaStatus(quotaCtx, account.ID)
				return openAIQuotaCheckResult{limited: limited, resetAt: resetAt}, err
			}
			limited, err := s.openAIQuotaLimitChecker.IsQuotaLimitReached(quotaCtx, account.ID)
			return openAIQuotaCheckResult{limited: limited}, err
		})
		quotaCancel()
		if quotaErr != nil {
			slog.Warn("openai_failure_auto_disable_quota_check_failed", "account_id", account.ID, "status_code", statusCode, "count", count, "error", quotaErr)
			return false
		}
		quotaResult, _ := value.(openAIQuotaCheckResult)
		quotaConfirmed = quotaResult.limited
		quotaResetAt = quotaResult.resetAt
		if !quotaConfirmed {
			slog.Info("openai_failure_auto_disable_quota_available", "account_id", account.ID, "status_code", statusCode, "count", count, "threshold", settings.AutoDisableThreshold)
			return false
		}
	}
	if quotaResetAt == nil {
		quotaResetAt = gatewayprotocol.OpenAIFailureCircuitResetAt(account, statusCode, headers, responseBody, time.Now())
	}
	reason := fmt.Sprintf(
		"Automatically paused after %d consecutive OpenAI OAuth upstream 429/502 failures (last status %d). Re-enable scheduling manually after checking the account quota and upstream health.",
		settings.AutoDisableThreshold,
		statusCode,
	)
	if quotaConfirmed {
		reason = fmt.Sprintf(
			"Automatically paused after %d consecutive OpenAI OAuth upstream 429/502 failures and a live quota check confirmed the Codex limit was reached (last status %d). Re-enable scheduling manually after the quota resets or upstream health is restored.",
			settings.AutoDisableThreshold,
			statusCode,
		)
	}
	persistCtx, persistCancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
	defer persistCancel()
	if err := gatewayprotocol.SetAccountSchedulableWithReasonAndAutoEnable(
		persistCtx,
		s.accountRepo,
		account.ID,
		false,
		reason,
		gatewayprotocol.AccountAutoEnableSourceOpenAIOAuthFailure,
		quotaResetAt,
	); err != nil {
		slog.Warn("openai_failure_auto_disable_failed", "account_id", account.ID, "status_code", statusCode, "count", count, "error", err)
		return false
	}
	// Make the current request and any local snapshot stop using this record
	// immediately; the repository outbox propagates the durable change to peers.
	account.Schedulable = false
	if account.Extra == nil {
		account.Extra = make(map[string]any, 3)
	}
	account.Extra[domain.AccountSchedulingDisabledReasonExtraKey] = reason
	account.Extra[gatewayprotocol.AccountAutoEnableSourceExtraKey] = gatewayprotocol.AccountAutoEnableSourceOpenAIOAuthFailure
	if quotaResetAt != nil {
		account.Extra[gatewayprotocol.AccountAutoEnableAtExtraKey] = quotaResetAt.Unix()
	} else {
		delete(account.Extra, gatewayprotocol.AccountAutoEnableAtExtraKey)
	}
	s.notifyAccountSchedulingBlocked(account, time.Time{}, "openai_failure_auto_disabled")
	slog.Warn("openai_account_auto_disabled_after_consecutive_failures",
		"account_id", account.ID,
		"status_code", statusCode,
		"count", count,
		"threshold", settings.AutoDisableThreshold,
		"quota_check_enabled", settings.AutoDisableQuotaCheckEnabled,
		"quota_confirmed", quotaConfirmed,
		"response_bytes", len(responseBody),
	)
	return true
}

func (s *RateLimitService) resetOpenAIFailureCounter(ctx context.Context, accountID int64) {
	if s == nil || s.openAIFailureCounterCache == nil || accountID <= 0 {
		return
	}
	resetCtx, cancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
	defer cancel()
	if err := s.openAIFailureCounterCache.ResetOpenAIFailureCount(resetCtx, accountID); err != nil {
		slog.Warn("openai_failure_counter_reset_failed", "account_id", accountID, "error", err)
	}
}

func (s *RateLimitService) ResetOpenAIFailureCounterAfterSuccess(ctx context.Context, accountID int64) {
	if s == nil || !s.openAIFailurePolicySettings(ctx).AutoDisableEnabled {
		return
	}
	s.resetOpenAIFailureCounter(ctx, accountID)
}

func (s *RateLimitService) ResetOpenAI403Counter(ctx context.Context, accountID int64) {
	if s == nil || s.openAI403CounterCache == nil || accountID <= 0 {
		return
	}
	if err := s.openAI403CounterCache.ResetOpenAI403Count(ctx, accountID); err != nil {
		slog.Warn("openai_403_reset_failed", "account_id", accountID, "error", err)
	}
}
