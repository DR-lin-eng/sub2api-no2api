package gateway

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

func TestImageIndependentSchedulingLegacyAndAdvanced(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		for _, enabled := range []bool{false, true} {
			t.Run("advanced="+strconv.FormatBool(advanced)+"/independent="+strconv.FormatBool(enabled), func(t *testing.T) {
				scheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
				t.Cleanup(scheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest)
				groupID := int64(51)
				accounts := []domain.Account{
					{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusError, Schedulable: true, Priority: -2},
					{ID: 2, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: false, Priority: -1},
					{ID: 3, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Priority: 1},
				}
				for i := range accounts {
					accounts[i].Concurrency = 1
					accounts[i].GroupIDs = []int64{groupID}
					accounts[i].AccountGroups = []domain.AccountGroup{{GroupID: groupID}}
				}
				svc := &OpenAIGatewayService{
					accountRepo:        schedulerTestOpenAIAccountRepo{accounts: accounts},
					settingService:     nilcontract.Normalize[GatewaySettingsReader](imageSchedulingTestSettings(enabled)),
					cfg:                &config.Config{},
					cache:              &schedulerTestGatewayCache{},
					rateLimitService:   nilcontract.Normalize[GatewayRateLimitPolicy](newOpenAIAdvancedSchedulerRateLimitService(strconv.FormatBool(advanced))),
					concurrencyService: nilcontract.Normalize[GatewayConcurrency](scheduler.NewConcurrencyService(schedulerTestConcurrencyCache{})),
				}
				selection, _, err := svc.SelectAccountWithSchedulerForImages(t.Context(), &groupID, "image-session", "gpt-image-2", nil, domain.OpenAIImagesCapabilityBasic)
				require.NoError(t, err)
				want := int64(3)
				if enabled {
					want = 2
				}
				require.Equal(t, want, selection.Account.ID)
				selection.ReleaseFunc()
				selection, _, err = svc.SelectAccountWithSchedulerForImages(t.Context(), &groupID, "image-session", "gpt-image-2", nil, domain.OpenAIImagesCapabilityBasic)
				require.NoError(t, err, "sticky image account remains eligible")
				require.Equal(t, want, selection.Account.ID)
				selection.ReleaseFunc()
				selection, _, err = svc.SelectAccountWithSchedulerForImages(t.Context(), &groupID, "", "gpt-image-2", map[int64]struct{}{2: {}}, domain.OpenAIImagesCapabilityBasic)
				require.NoError(t, err)
				require.Equal(t, int64(3), selection.Account.ID, "failed image account must stay excluded")
				selection.ReleaseFunc()
				selection, _, err = svc.SelectAccountWithScheduler(t.Context(), &groupID, "", "", "gpt-6.1-sol", nil, domain.OpenAIUpstreamTransportAny, false)
				require.NoError(t, err)
				require.Equal(t, int64(3), selection.Account.ID, "text scheduling still respects the account switch")
				selection.ReleaseFunc()
			})
		}
	}
}

func TestImageIndependentSchedulingBypassesBothSnapshotPools(t *testing.T) {
	for _, engine := range []string{appsettings.SchedulerEngineLegacy, appsettings.SchedulerEngineV2} {
		t.Run(engine, func(t *testing.T) {
			cache := NewSchedulerV2CacheStub()
			cache.state = appsettings.SchedulerEngineState{Engine: engine, Status: appsettings.SchedulerEngineStatusActive}
			account := domain.Account{ID: 8, Platform: domain.PlatformOpenAI, Status: domain.StatusActive}
			snapshot := scheduler.NewSchedulerSnapshotService(cache, nil, schedulerTestOpenAIAccountRepo{accounts: []domain.Account{account}}, nil, nil)
			ctx := WithImageIndependentScheduling(t.Context())
			accounts, _, err := snapshot.ListSchedulableAccounts(ctx, nil, domain.PlatformOpenAI, false)
			require.NoError(t, err)
			require.Len(t, accounts, 1)
			require.Equal(t, account.ID, accounts[0].ID)
			require.Zero(t, cache.legacyReads)
			require.Zero(t, cache.candidateReads)
			require.Empty(t, cache.legacySnapshot, "independent candidates must not leak into the text pool")
			require.Empty(t, cache.candidates)
			loaded, err := snapshot.GetAccount(ctx, account.ID)
			require.NoError(t, err)
			require.NotNil(t, loaded, "hydration must not require membership in the ordinary snapshot")
		})
	}
}

func TestImageIndependentSchedulingGeminiGateway(t *testing.T) {
	ctx := context.WithValue(t.Context(), ctxkey.ForcePlatform, domain.PlatformGemini)
	accounts := []domain.Account{
		{ID: 1, Platform: domain.PlatformGemini, Type: domain.AccountTypeOAuth, Status: domain.StatusError, Schedulable: true, Priority: -2},
		{ID: 2, Platform: domain.PlatformGemini, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: false, Priority: -1},
		{ID: 3, Platform: domain.PlatformGemini, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Priority: 1},
	}
	svc := &GatewayService{
		accountRepo:        schedulerTestOpenAIAccountRepo{accounts: accounts},
		settingService:     nilcontract.Normalize[GatewaySettingsReader](imageSchedulingTestSettings(true)),
		cfg:                &config.Config{RunMode: config.RunModeSimple},
		cache:              &schedulerTestGatewayCache{},
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](scheduler.NewConcurrencyService(schedulerTestConcurrencyCache{})),
	}
	selection, err := svc.SelectAccountWithLoadAwareness(ctx, nil, "", "gemini-3-pro-image-preview", nil, "", 0)
	require.NoError(t, err)
	require.Equal(t, int64(2), selection.Account.ID)
	if selection.ReleaseFunc != nil {
		selection.ReleaseFunc()
	}
	selection, err = svc.SelectAccountWithLoadAwareness(ctx, nil, "", "gemini-2.5-pro", nil, "", 0)
	require.NoError(t, err)
	require.Equal(t, int64(3), selection.Account.ID)
	if selection.ReleaseFunc != nil {
		selection.ReleaseFunc()
	}
}

func TestImageIndependentSchedulingWaitRechecksHealth(t *testing.T) {
	account := domain.Account{ID: 81, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, Schedulable: false}
	repo := schedulerTestOpenAIAccountRepo{accounts: []domain.Account{account}}
	cache := &waitRevalidationStateCache{state: scheduler.AccountSchedulingState{Exists: true, Schedulable: false}, found: true}
	snapshot := scheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	ctx := WithImageIndependentScheduling(t.Context())
	for _, check := range []func(context.Context, *int64, string, int64) error{
		(&OpenAIGatewayService{accountRepo: repo, schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](snapshot)}).EnsureAccountSchedulableAfterWait,
		(&GatewayService{accountRepo: repo, schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](snapshot)}).EnsureAccountSchedulableAfterWait,
	} {
		repo.accounts[0].Status = domain.StatusActive
		require.NoError(t, check(ctx, nil, "", account.ID))
		repo.accounts[0].Status = domain.StatusError
		require.ErrorIs(t, check(ctx, nil, "", account.ID), ErrAccountSchedulingChanged)
	}
	require.Zero(t, cache.calls, "the ordinary cached boolean cannot represent independent image eligibility")
}

func TestImageIndependentSchedulingPreviousResponseBinding(t *testing.T) {
	groupID := int64(61)
	account := domain.Account{ID: 81, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Extra: map[string]any{
		"openai_apikey_responses_websockets_v2_enabled": true,
	}}
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.Enabled = true
	cfg.Gateway.OpenAIWS.APIKeyEnabled = true
	cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
	svc := &OpenAIGatewayService{
		accountRepo: schedulerTestOpenAIAccountRepo{accounts: []domain.Account{account}},
		cache:       &schedulerTestGatewayCache{}, cfg: cfg,
	}
	ctx := WithImageIndependentScheduling(t.Context())
	require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, groupID, "resp_image", account.ID, time.Hour))
	got := svc.ResolveAccountIDByPreviousResponseIDForScheduler(ctx, &groupID, "resp_image", "gpt-image-2", nil, "", false)
	require.Equal(t, account.ID, got, "healthy image continuation retains its account even when the ordinary scheduling switch is off")
	got = svc.ResolveAccountIDByPreviousResponseIDForScheduler(t.Context(), &groupID, "resp_image", "gpt-6.1-sol", nil, "", false)
	require.Zero(t, got, "text continuation still respects the ordinary switch")
}

func imageSchedulingTestSettings(enabled bool) *appsettings.SettingService {
	return appsettings.NewSettingService(&openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{
		domain.SettingKeyImageIndependentSchedulingEnabled: strconv.FormatBool(enabled),
	}}, &config.Config{})
}
