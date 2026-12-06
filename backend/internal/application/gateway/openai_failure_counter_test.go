//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type openAIQuotaLimitCheckerStub struct {
	limited bool
	resetAt *time.Time
	err     error
	calls   int
}

func (c *openAIQuotaLimitCheckerStub) IsQuotaLimitReached(context.Context, int64) (bool, error) {
	c.calls++
	return c.limited, c.err
}

func (c *openAIQuotaLimitCheckerStub) QueryQuotaStatus(context.Context, int64) (bool, *time.Time, error) {
	c.calls++
	return c.limited, c.resetAt, c.err
}

type openAIFailureAutoDisableRepo struct {
	testutil.RateLimitAccountRepoStub
	schedulableCalls []bool
	extraUpdates     []map[string]any
}

func (r *openAIFailureAutoDisableRepo) SetSchedulable(_ context.Context, _ int64, schedulable bool) error {
	r.schedulableCalls = append(r.schedulableCalls, schedulable)
	return nil
}

func (r *openAIFailureAutoDisableRepo) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	r.extraUpdates = append(r.extraUpdates, updates)
	return nil
}

func openAIFailurePolicySettingService(t *testing.T, enabled bool, threshold int) *appsettings.SettingService {
	return openAIFailurePolicySettingServiceWithQuotaCheck(t, enabled, threshold, false)
}

func openAIFailurePolicySettingServiceWithQuotaCheck(t *testing.T, enabled bool, threshold int, quotaCheckEnabled bool) *appsettings.SettingService {
	t.Helper()
	repo := testutil.NewSettingRepositoryStub()
	payload, err := json.Marshal(domain.RateLimit429CooldownSettings{
		Enabled:                      true,
		CooldownSeconds:              5,
		AutoDisableEnabled:           enabled,
		AutoDisableThreshold:         threshold,
		AutoDisableQuotaCheckEnabled: quotaCheckEnabled,
	})
	require.NoError(t, err)
	repo.Data[domain.SettingKeyRateLimit429CooldownSettings] = string(payload)
	return appsettings.NewSettingService(repo, &config.Config{})
}

func TestRateLimitService_AutoDisableQuotaCheckRequiresConfirmedLimit(t *testing.T) {
	for _, tc := range []struct {
		name               string
		limited            bool
		queryErr           error
		wantDisabled       bool
		wantReasonFragment string
	}{
		{name: "available quota keeps scheduling enabled"},
		{name: "query failure keeps scheduling enabled", queryErr: errors.New("quota unavailable")},
		{name: "confirmed limit disables scheduling", limited: true, wantDisabled: true, wantReasonFragment: "live quota check confirmed the Codex limit was reached"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &openAIFailureAutoDisableRepo{}
			counter := &testutil.OpenAIFailureCounterStub{}
			checker := &openAIQuotaLimitCheckerStub{limited: tc.limited, err: tc.queryErr}
			svc := scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			svc.SetSettingService(openAIFailurePolicySettingServiceWithQuotaCheck(t, true, 1, true))
			svc.SetOpenAIFailureCounterCache(counter)
			svc.SetOpenAIQuotaLimitChecker(checker)
			account := &domain.Account{ID: 9010, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}

			disabled := svc.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), account, http.StatusTooManyRequests, nil, nil)

			require.Equal(t, tc.wantDisabled, disabled)
			require.Equal(t, tc.wantDisabled, !account.Schedulable)
			require.Equal(t, 1, checker.calls)
			if tc.wantDisabled {
				require.Equal(t, []bool{false}, repo.schedulableCalls)
				require.Contains(t, account.SchedulingDisabledReason(), tc.wantReasonFragment)
				require.Equal(t, gatewayprotocol.AccountAutoEnableSourceOpenAIOAuthFailure, account.Extra[gatewayprotocol.AccountAutoEnableSourceExtraKey])
			} else {
				require.Empty(t, repo.schedulableCalls)
				require.Empty(t, account.SchedulingDisabledReason())
			}
		})
	}
}

func TestRateLimitService_AutoDisablePersistsQuotaResetFromLiveCheck(t *testing.T) {
	resetAt := time.Now().Add(90 * time.Minute).UTC().Truncate(time.Second)
	repo := &openAIFailureAutoDisableRepo{}
	counter := &testutil.OpenAIFailureCounterStub{}
	checker := &openAIQuotaLimitCheckerStub{limited: true, resetAt: &resetAt}
	svc := scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(openAIFailurePolicySettingServiceWithQuotaCheck(t, true, 1, true))
	svc.SetOpenAIFailureCounterCache(counter)
	svc.SetOpenAIQuotaLimitChecker(checker)
	account := &domain.Account{ID: 9012, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}

	require.True(t, svc.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), account, http.StatusTooManyRequests, nil, nil))
	require.Equal(t, resetAt.Unix(), account.Extra[gatewayprotocol.AccountAutoEnableAtExtraKey])
	require.NotEmpty(t, repo.extraUpdates)
	require.Equal(t, resetAt.Unix(), repo.extraUpdates[0][gatewayprotocol.AccountAutoEnableAtExtraKey])
}

func TestRateLimitService_AutoDisablePersistsQuotaResetFrom429HeadersWithoutLiveCheck(t *testing.T) {
	repo := &openAIFailureAutoDisableRepo{}
	counter := &testutil.OpenAIFailureCounterStub{}
	svc := scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(openAIFailurePolicySettingService(t, true, 1))
	svc.SetOpenAIFailureCounterCache(counter)
	account := &domain.Account{ID: 9013, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	headers := http.Header{}
	headers.Set("x-codex-primary-used-percent", "100")
	headers.Set("x-codex-primary-reset-after-seconds", "3600")
	headers.Set("x-codex-primary-window-minutes", "300")

	require.True(t, svc.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), account, http.StatusTooManyRequests, headers, nil))
	raw, ok := account.Extra[gatewayprotocol.AccountAutoEnableAtExtraKey].(int64)
	require.True(t, ok)
	require.WithinDuration(t, time.Now().Add(time.Hour), time.Unix(raw, 0), 2*time.Second)
}

func TestOpenAIFailureCircuitDoesNotInvent502ResetFromHeaders(t *testing.T) {
	account := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Extra: map[string]any{
			"codex_5h_used_percent": 50,
		},
	}
	headers := http.Header{}
	headers.Set("x-codex-primary-used-percent", "50")
	headers.Set("x-codex-primary-reset-after-seconds", "3600")
	headers.Set("x-codex-primary-window-minutes", "300")

	require.Nil(t, gatewayprotocol.OpenAIFailureCircuitResetAt(account, http.StatusBadGateway, headers, nil, time.Now()))
}

func TestRateLimitService_AutoDisableQuotaCheckWaitsForFailureThreshold(t *testing.T) {
	repo := &openAIFailureAutoDisableRepo{}
	counter := &testutil.OpenAIFailureCounterStub{}
	checker := &openAIQuotaLimitCheckerStub{limited: true}
	svc := scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(openAIFailurePolicySettingServiceWithQuotaCheck(t, true, 2, true))
	svc.SetOpenAIFailureCounterCache(counter)
	svc.SetOpenAIQuotaLimitChecker(checker)
	account := &domain.Account{ID: 9011, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}

	require.False(t, svc.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), account, http.StatusBadGateway, nil, nil))
	require.Zero(t, checker.calls)
	require.True(t, svc.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), account, http.StatusBadGateway, nil, nil))
	require.Equal(t, 1, checker.calls)
}

func TestOpenAIQuotaUsageLimitReachedUsesOnlyMainCodexBucket(t *testing.T) {
	usage := &gatewayprotocol.OpenAIQuotaUsage{RateLimitsByLimitID: map[string]gatewayprotocol.OpenAIAppServerRateLimitBucket{
		"codex": {
			LimitID: "codex",
			Primary: &gatewayprotocol.OpenAIAppServerRateLimitWindow{UsedPercent: 99.9},
		},
		"codex_other": {
			LimitID: "codex_other",
			Primary: &gatewayprotocol.OpenAIAppServerRateLimitWindow{UsedPercent: 100},
		},
	}}
	require.False(t, gatewayprotocol.IsOpenAIQuotaUsageLimitReached(usage))

	main := usage.RateLimitsByLimitID["codex"]
	main.Primary.UsedPercent = 100
	usage.RateLimitsByLimitID["codex"] = main
	require.True(t, gatewayprotocol.IsOpenAIQuotaUsageLimitReached(usage))

	usage = &gatewayprotocol.OpenAIQuotaUsage{
		RateLimit: &gatewayprotocol.OpenAIRateLimit{LimitID: "codex", LimitReached: true},
		RateLimitsByLimitID: map[string]gatewayprotocol.OpenAIAppServerRateLimitBucket{
			"codex_other": {
				LimitID: "codex_other",
				Primary: &gatewayprotocol.OpenAIAppServerRateLimitWindow{UsedPercent: 100},
			},
		},
	}
	require.True(t, gatewayprotocol.IsOpenAIQuotaUsageLimitReached(usage))

	usage = &gatewayprotocol.OpenAIQuotaUsage{RateLimit: &gatewayprotocol.OpenAIRateLimit{LimitReached: true}}
	require.True(t, gatewayprotocol.IsOpenAIQuotaUsageLimitReached(usage))
}

func TestRateLimitService_AutoDisablesOpenAIAccountAtConfiguredConsecutiveFailureThreshold(t *testing.T) {
	repo := &openAIFailureAutoDisableRepo{}
	counter := &testutil.OpenAIFailureCounterStub{}
	service := scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	service.SetSettingService(openAIFailurePolicySettingService(t, true, 3))
	service.SetOpenAIFailureCounterCache(counter)
	account := &domain.Account{
		ID:          9001,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
	}

	for _, status := range []int{http.StatusBadGateway, http.StatusTooManyRequests} {
		require.False(t, service.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), account, status, nil, nil))
		require.True(t, account.Schedulable)
	}
	require.True(t, service.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), account, http.StatusTooManyRequests, nil, nil))
	require.False(t, account.Schedulable)
	require.Equal(t, []bool{false}, repo.schedulableCalls)
	require.Equal(t, "Automatically paused after 3 consecutive OpenAI OAuth upstream 429/502 failures (last status 429). Re-enable scheduling manually after checking the account quota and upstream health.", account.SchedulingDisabledReason())
	require.Equal(t, gatewayprotocol.AccountAutoEnableSourceOpenAIOAuthFailure, account.Extra[gatewayprotocol.AccountAutoEnableSourceExtraKey])
	require.NotEmpty(t, repo.extraUpdates)
	require.Equal(t, int64(3), counter.Count, "the counter remains armed until success or manual recovery")

	// The threshold crossing is idempotent: later failures do not enqueue a
	// second persistent update for the same counter window.
	require.False(t, service.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), account, http.StatusBadGateway, nil, nil))
	require.Equal(t, []bool{false}, repo.schedulableCalls)
}

func TestRateLimitService_AutoDisableDisabledDoesNotCount(t *testing.T) {
	repo := &openAIFailureAutoDisableRepo{}
	counter := &testutil.OpenAIFailureCounterStub{}
	service := scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	service.SetSettingService(openAIFailurePolicySettingService(t, false, 1))
	service.SetOpenAIFailureCounterCache(counter)
	account := &domain.Account{ID: 9002, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, Schedulable: true}

	require.False(t, service.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), account, http.StatusBadGateway, nil, nil))
	require.Zero(t, counter.Count)
	require.Empty(t, repo.schedulableCalls)
}

func TestOpenAIGatewayService_SuccessResetsCrossInstanceFailureCounter(t *testing.T) {
	counter := &testutil.OpenAIFailureCounterStub{Count: 2}
	rateLimits := func() *scheduler.RateLimitService {
		fixture := scheduler.NewRateLimitService(nil, nil, nil,
			nil, nil,
		)
		fixture.SetOpenAIFailureCounterCache(counter)
		return fixture
	}()

	rateLimits.SetSettingService(openAIFailurePolicySettingService(t, true, 3))
	svc := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](rateLimits)}

	svc.ReportOpenAIAccountScheduleResult(9003, "gpt-5.5", true, nil)

	require.Equal(t, 1, counter.ResetCalls)
	require.Zero(t, counter.Count)
}

func TestOpenAIGatewayService_SuccessSkipsFailureCounterWhenPolicyDisabled(t *testing.T) {
	counter := &testutil.OpenAIFailureCounterStub{Count: 2}
	rateLimits := func() *scheduler.RateLimitService {
		fixture := scheduler.NewRateLimitService(nil, nil, nil,
			nil, nil,
		)
		fixture.SetOpenAIFailureCounterCache(counter)
		return fixture
	}()

	rateLimits.SetSettingService(openAIFailurePolicySettingService(t, false, 3))
	svc := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](rateLimits)}

	svc.ReportOpenAIAccountScheduleResult(9003, "gpt-5.5", true, nil)

	require.Zero(t, counter.ResetCalls)
	require.Equal(t, int64(2), counter.Count)
}

func TestRateLimitService_AutoDisableIgnoresNonAccountScopedFailures(t *testing.T) {
	repo := &openAIFailureAutoDisableRepo{}
	counter := &testutil.OpenAIFailureCounterStub{}
	service := scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	service.SetSettingService(openAIFailurePolicySettingService(t, true, 1))
	service.SetOpenAIFailureCounterCache(counter)

	for _, tc := range []struct {
		name    string
		account *domain.Account
		status  int
	}{
		{name: "grok", account: &domain.Account{ID: 9004, Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Schedulable: true}, status: http.StatusBadGateway},
		{name: "internal server error", account: &domain.Account{ID: 9005, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Schedulable: true}, status: http.StatusInternalServerError},
		{name: "client error", account: &domain.Account{ID: 9006, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Schedulable: true}, status: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.False(t, service.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), tc.account, tc.status, nil, nil))
		})
	}
	require.Zero(t, counter.Count)
	require.Empty(t, repo.schedulableCalls)
}

func TestRateLimitService_AutoDisablePolicyNormalizesInvalidThreshold(t *testing.T) {
	settingRepo := testutil.NewSettingRepositoryStub()
	settingRepo.Data[domain.SettingKeyRateLimit429CooldownSettings] = `{"enabled":true,"cooldown_seconds":5,"auto_disable_enabled":true,"auto_disable_threshold":0}`
	settings, err := appsettings.NewSettingService(settingRepo, &config.Config{}).GetRateLimit429CooldownSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, 3, settings.AutoDisableThreshold)
	require.True(t, settings.AutoDisableEnabled)
}

func TestOpenAIStreamDisconnect502UsesAutoDisablePolicy(t *testing.T) {

	repo := &openAIFailureAutoDisableRepo{}
	counter := &testutil.OpenAIFailureCounterStub{}
	rateLimits := scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	rateLimits.SetSettingService(openAIFailurePolicySettingService(t, true, 1))
	rateLimits.SetOpenAIFailureCounterCache(counter)
	svc := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](rateLimits)}
	account := &domain.Account{ID: 9007, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	failoverErr := svc.newOpenAIStreamFailoverError(
		c, account, false, "", nil,
		"OpenAI stream disconnected before completion: upstream connection error",
	)

	require.Equal(t, http.StatusBadGateway, failoverErr.StatusCode)
	require.False(t, account.Schedulable)
	require.Contains(t, account.SchedulingDisabledReason(), "last status 502")
}

func TestOpenAILocalStreamStaging502DoesNotUseAutoDisablePolicy(t *testing.T) {
	repo := &openAIFailureAutoDisableRepo{}
	counter := &testutil.OpenAIFailureCounterStub{}
	rateLimits := scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	rateLimits.SetSettingService(openAIFailurePolicySettingService(t, true, 1))
	rateLimits.SetOpenAIFailureCounterCache(counter)
	svc := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](rateLimits)}
	account := &domain.Account{ID: 9008, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}

	svc.newOpenAIStreamFailoverError(nil, account, false, "", nil, "OpenAI first-output staging limit exceeded")

	require.True(t, account.Schedulable)
	require.Empty(t, repo.schedulableCalls)
}

func TestRateLimitService_AutoDisableNeverCountsOpenAIAPIKeyAccounts(t *testing.T) {
	repo := &openAIFailureAutoDisableRepo{}
	counter := &testutil.OpenAIFailureCounterStub{}
	service := scheduler.NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	service.SetSettingService(openAIFailurePolicySettingService(t, true, 1))
	service.SetOpenAIFailureCounterCache(counter)
	account := &domain.Account{
		ID:          9009,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Status:      domain.StatusActive,
		Schedulable: true,
	}

	for _, statusCode := range []int{http.StatusTooManyRequests, http.StatusBadGateway} {
		require.False(t, service.MaybeAutoDisableOpenAIAccountOnFailure(context.Background(), account, statusCode, nil, nil))
	}
	require.Zero(t, counter.Count)
	require.True(t, account.Schedulable)
	require.Empty(t, repo.schedulableCalls)
}
