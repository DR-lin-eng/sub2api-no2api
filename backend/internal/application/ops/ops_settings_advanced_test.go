package ops

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

func TestGetOpsAdvancedSettings_DefaultSnapshotHidesOpenAITokenStats(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	svc := &OpsService{settingRepo: repo}

	cfg, err := svc.GetOpsAdvancedSettings(context.Background())
	if err != nil {
		t.Fatalf("GetOpsAdvancedSettings() error = %v", err)
	}
	if cfg.DisplayOpenAITokenStats {
		t.Fatalf("DisplayOpenAITokenStats = true, want false by default")
	}
	if cfg.DisplayUserUsageStats {
		t.Fatalf("DisplayUserUsageStats = true, want false by default")
	}
	if !cfg.DisplayConcurrency || !cfg.DisplaySwitchRateTrend || !cfg.DisplayThroughputTrend {
		t.Fatalf("primary dashboard panels should be visible by default: %+v", cfg)
	}
	if !cfg.DisplayNetworkBandwidth {
		t.Fatalf("DisplayNetworkBandwidth = false, want true by default")
	}
	if !cfg.DisplayLatencyHistogram || !cfg.DisplayErrorDistribution || !cfg.DisplayErrorTrend {
		t.Fatalf("analysis dashboard panels should be visible by default: %+v", cfg)
	}
	if !cfg.DisplayImageGenerationStats {
		t.Fatalf("DisplayImageGenerationStats = false, want true by default")
	}
	if !cfg.DisplayAlertEvents {
		t.Fatalf("DisplayAlertEvents = false, want true by default")
	}
	if !cfg.DisplaySystemLogs {
		t.Fatalf("DisplaySystemLogs = false, want true by default")
	}
	if !cfg.DisplayOAuthPlanExpiryDistribution {
		t.Fatalf("DisplayOAuthPlanExpiryDistribution = false, want true by default")
	}
	if cfg.DataRetention.UserRequestLogRetentionDays != 90 {
		t.Fatalf("UserRequestLogRetentionDays = %d, want 90", cfg.DataRetention.UserRequestLogRetentionDays)
	}
	if !cfg.RecordBusinessLimited429 {
		t.Fatal("RecordBusinessLimited429 = false, want true by default")
	}
	if repo.GetValueCalls != 0 || repo.GetMultipleCalls != 0 {
		t.Fatalf("hot-path snapshot read touched repository: get=%d get_multiple=%d", repo.GetValueCalls, repo.GetMultipleCalls)
	}
}

func TestUpdateOpsAdvancedSettings_PersistsOpenAITokenStatsVisibility(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	svc := &OpsService{settingRepo: repo}

	cfg := appsettings.DefaultOpsAdvancedSettings()
	cfg.DisplayOpenAITokenStats = true
	cfg.DisplayUserUsageStats = true
	cfg.DisplayConcurrency = false
	cfg.DisplaySwitchRateTrend = false
	cfg.DisplayThroughputTrend = false
	cfg.DisplayNetworkBandwidth = false
	cfg.DisplayLatencyHistogram = false
	cfg.DisplayErrorDistribution = false
	cfg.DisplayErrorTrend = false
	cfg.DisplayImageGenerationStats = false
	cfg.DisplayAlertEvents = false
	cfg.DisplaySystemLogs = false

	updated, err := svc.UpdateOpsAdvancedSettings(context.Background(), cfg)
	if err != nil {
		t.Fatalf("UpdateOpsAdvancedSettings() error = %v", err)
	}
	if !updated.DisplayOpenAITokenStats {
		t.Fatalf("DisplayOpenAITokenStats = false, want true")
	}
	if !updated.DisplayUserUsageStats {
		t.Fatalf("DisplayUserUsageStats = false, want true")
	}
	if updated.DisplayConcurrency || updated.DisplaySwitchRateTrend || updated.DisplayThroughputTrend {
		t.Fatalf("primary dashboard panel settings were not persisted: %+v", updated)
	}
	if updated.DisplayNetworkBandwidth {
		t.Fatalf("DisplayNetworkBandwidth = true, want false")
	}
	if updated.DisplayLatencyHistogram || updated.DisplayErrorDistribution || updated.DisplayErrorTrend {
		t.Fatalf("analysis dashboard panel settings were not persisted: %+v", updated)
	}
	if updated.DisplayImageGenerationStats {
		t.Fatalf("DisplayImageGenerationStats = true, want false")
	}
	if updated.DisplayAlertEvents {
		t.Fatalf("DisplayAlertEvents = true, want false")
	}
	if updated.DisplaySystemLogs {
		t.Fatalf("DisplaySystemLogs = true, want false")
	}
	readsAfterUpdate := repo.GetValueCalls + repo.GetMultipleCalls

	reloaded, err := svc.GetOpsAdvancedSettings(context.Background())
	if err != nil {
		t.Fatalf("GetOpsAdvancedSettings() after update error = %v", err)
	}
	if !reloaded.DisplayOpenAITokenStats {
		t.Fatalf("reloaded DisplayOpenAITokenStats = false, want true")
	}
	if !reloaded.DisplayUserUsageStats {
		t.Fatalf("reloaded DisplayUserUsageStats = false, want true")
	}
	if reloaded.DisplayConcurrency || reloaded.DisplaySwitchRateTrend || reloaded.DisplayThroughputTrend {
		t.Fatalf("reloaded primary dashboard panel settings were not persisted: %+v", reloaded)
	}
	if reloaded.DisplayNetworkBandwidth {
		t.Fatalf("reloaded DisplayNetworkBandwidth = true, want false")
	}
	if reloaded.DisplayLatencyHistogram || reloaded.DisplayErrorDistribution || reloaded.DisplayErrorTrend {
		t.Fatalf("reloaded analysis dashboard panel settings were not persisted: %+v", reloaded)
	}
	if reloaded.DisplayImageGenerationStats {
		t.Fatalf("reloaded DisplayImageGenerationStats = true, want false")
	}
	if reloaded.DisplayAlertEvents {
		t.Fatalf("reloaded DisplayAlertEvents = true, want false")
	}
	if reloaded.DisplaySystemLogs {
		t.Fatalf("reloaded DisplaySystemLogs = true, want false")
	}
	if got := repo.GetValueCalls + repo.GetMultipleCalls; got != readsAfterUpdate {
		t.Fatalf("snapshot reload performed repository read: before=%d after=%d", readsAfterUpdate, got)
	}
}

func TestGetOpsAdvancedSettings_BackfillsNewDisplayFlagsFromDefaults(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	svc := &OpsService{settingRepo: repo}

	legacyCfg := map[string]any{
		"data_retention": map[string]any{
			"cleanup_enabled":               false,
			"cleanup_schedule":              "0 2 * * *",
			"error_log_retention_days":      30,
			"minute_metrics_retention_days": 30,
			"hourly_metrics_retention_days": 30,
		},
		"aggregation": map[string]any{
			"aggregation_enabled": false,
		},
		"ignore_count_tokens_errors":    true,
		"ignore_context_canceled":       true,
		"ignore_no_available_accounts":  false,
		"ignore_invalid_api_key_errors": true,
		"auto_refresh_enabled":          false,
		"auto_refresh_interval_seconds": 30,
	}
	raw, err := json.Marshal(legacyCfg)
	if err != nil {
		t.Fatalf("marshal legacy config: %v", err)
	}
	repo.Values[domain.SettingKeyOpsAdvancedSettings] = string(raw)
	svc.initRuntimeSettings(context.Background())

	cfg, err := svc.GetOpsAdvancedSettings(context.Background())
	if err != nil {
		t.Fatalf("GetOpsAdvancedSettings() error = %v", err)
	}
	if cfg.DisplayOpenAITokenStats {
		t.Fatalf("DisplayOpenAITokenStats = true, want false default backfill")
	}
	if cfg.DisplayUserUsageStats {
		t.Fatalf("DisplayUserUsageStats = true, want false default backfill")
	}
	if !cfg.DisplayConcurrency || !cfg.DisplaySwitchRateTrend || !cfg.DisplayThroughputTrend {
		t.Fatalf("primary dashboard panels should be backfilled as visible: %+v", cfg)
	}
	if !cfg.DisplayNetworkBandwidth {
		t.Fatalf("DisplayNetworkBandwidth = false, want true default backfill")
	}
	if !cfg.DisplayLatencyHistogram || !cfg.DisplayErrorDistribution || !cfg.DisplayErrorTrend {
		t.Fatalf("analysis dashboard panels should be backfilled as visible: %+v", cfg)
	}
	if !cfg.DisplayImageGenerationStats {
		t.Fatalf("DisplayImageGenerationStats = false, want true default backfill")
	}
	if !cfg.DisplayAlertEvents {
		t.Fatalf("DisplayAlertEvents = false, want true default backfill")
	}
	if !cfg.DisplaySystemLogs {
		t.Fatalf("DisplaySystemLogs = false, want true default backfill")
	}
	if !cfg.DisplayOAuthPlanExpiryDistribution {
		t.Fatalf("DisplayOAuthPlanExpiryDistribution = false, want true default backfill")
	}
	if cfg.DataRetention.UserRequestLogRetentionDays != 90 {
		t.Fatalf("UserRequestLogRetentionDays = %d, want 90 default backfill", cfg.DataRetention.UserRequestLogRetentionDays)
	}
	if !cfg.RecordBusinessLimited429 {
		t.Fatal("RecordBusinessLimited429 = false, want true for legacy JSON")
	}
}

func TestGetOpsAdvancedSettings_ExplicitBusinessLimited429FalseIsPreserved(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	repo.Values[domain.SettingKeyOpsAdvancedSettings] = `{"record_business_limited_429":false}`
	svc := &OpsService{settingRepo: repo}
	svc.initRuntimeSettings(context.Background())

	cfg, err := svc.GetOpsAdvancedSettings(context.Background())
	if err != nil {
		t.Fatalf("GetOpsAdvancedSettings() error = %v", err)
	}
	if cfg.RecordBusinessLimited429 {
		t.Fatal("RecordBusinessLimited429 = true, want explicit false")
	}
}

func TestGetOpsAdvancedSettings_UserRequestLogRetentionUsesDeploymentDefault(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	svc := &OpsService{
		settingRepo: repo,
		cfg: &config.Config{DashboardAgg: config.DashboardAggregationConfig{
			Retention: config.DashboardAggregationRetentionConfig{UsageLogsDays: 180},
		}},
	}
	svc.initRuntimeSettings(context.Background())

	cfg, err := svc.GetOpsAdvancedSettings(context.Background())
	if err != nil {
		t.Fatalf("GetOpsAdvancedSettings() error = %v", err)
	}
	if cfg.DataRetention.UserRequestLogRetentionDays != 180 {
		t.Fatalf("UserRequestLogRetentionDays = %d, want 180", cfg.DataRetention.UserRequestLogRetentionDays)
	}
}

func TestGetOpsAdvancedSettings_InvalidUserRequestLogRetentionFallsBackToDeploymentDefault(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	repo.Values[domain.SettingKeyOpsAdvancedSettings] = `{"data_retention":{"user_request_log_retention_days":-1}}`
	svc := &OpsService{
		settingRepo: repo,
		cfg: &config.Config{DashboardAgg: config.DashboardAggregationConfig{
			Retention: config.DashboardAggregationRetentionConfig{UsageLogsDays: 120},
		}},
	}
	svc.initRuntimeSettings(context.Background())

	cfg, err := svc.GetOpsAdvancedSettings(context.Background())
	if err != nil {
		t.Fatalf("GetOpsAdvancedSettings() error = %v", err)
	}
	if cfg.DataRetention.UserRequestLogRetentionDays != 120 {
		t.Fatalf("UserRequestLogRetentionDays = %d, want 120", cfg.DataRetention.UserRequestLogRetentionDays)
	}
}

func TestUpdateOpsAdvancedSettings_LegacyClientPreservesStoredUserRequestLogRetention(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	stored := appsettings.DefaultOpsAdvancedSettings()
	stored.DataRetention.UserRequestLogRetentionDays = 45
	raw, err := json.Marshal(stored)
	if err != nil {
		t.Fatalf("marshal stored config: %v", err)
	}
	repo.Values[domain.SettingKeyOpsAdvancedSettings] = string(raw)
	svc := &OpsService{settingRepo: repo}
	svc.initRuntimeSettings(context.Background())

	legacyUpdate := appsettings.DefaultOpsAdvancedSettings()
	legacyUpdate.DataRetention.UserRequestLogRetentionDays = 0
	updated, err := svc.UpdateOpsAdvancedSettings(context.Background(), legacyUpdate)
	if err != nil {
		t.Fatalf("UpdateOpsAdvancedSettings() error = %v", err)
	}
	if updated.DataRetention.UserRequestLogRetentionDays != 45 {
		t.Fatalf("UserRequestLogRetentionDays = %d, want stored value 45", updated.DataRetention.UserRequestLogRetentionDays)
	}
}

func TestGetOpenAIQuotaAutoPauseSettings_ReadsDefaultsFromOpsAdvancedSettings(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	repo.Values[domain.SettingKeyOpsAdvancedSettings] = `{"openai_account_quota_auto_pause":{"default_threshold_5h":0.95,"default_threshold_7d":0.9}}`
	svc := appsettings.NewSettingService(repo, &config.Config{})

	// Warm the in-memory cache synchronously so the assertion below is deterministic.
	// GetOpenAIQuotaAutoPauseSettings is non-blocking on the hot path (returns the
	// cached value, refreshes asynchronously); for tests and startup, Warm is the
	// synchronous entry point that guarantees a populated cache.
	settings := svc.WarmOpenAIQuotaAutoPauseSettings(context.Background())
	if settings.DefaultThreshold5h != 0.95 {
		t.Fatalf("DefaultThreshold5h = %v, want 0.95", settings.DefaultThreshold5h)
	}
	if settings.DefaultThreshold7d != 0.9 {
		t.Fatalf("DefaultThreshold7d = %v, want 0.9", settings.DefaultThreshold7d)
	}

	// Subsequent Get must hit the warm cache and return the same value without any DB
	// access — that's the hot-path invariant.
	cached := svc.GetOpenAIQuotaAutoPauseSettings(context.Background())
	if cached.DefaultThreshold5h != 0.95 || cached.DefaultThreshold7d != 0.9 {
		t.Fatalf("cached read = %+v, want {0.95, 0.9}", cached)
	}
}

// Hot-path invariant: a Get with cold cache must return immediately (zero defaults)
// rather than blocking on the DB. The async refresher will populate the cache for
// subsequent calls.
func TestGetOpenAIQuotaAutoPauseSettings_ColdCacheNonBlocking(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	repo.Values[domain.SettingKeyOpsAdvancedSettings] = `{"openai_account_quota_auto_pause":{"default_threshold_5h":0.7}}`
	svc := appsettings.NewSettingService(repo, &config.Config{})

	start := time.Now()
	settings := svc.GetOpenAIQuotaAutoPauseSettings(context.Background())
	elapsed := time.Since(start)
	if elapsed > 50*time.Millisecond {
		t.Fatalf("cold-cache Get must be non-blocking, took %v", elapsed)
	}
	// Cold cache means we get zero defaults (the async refresh hasn't completed yet).
	if settings.DefaultThreshold5h != 0 || settings.DefaultThreshold7d != 0 {
		t.Fatalf("cold-cache Get = %+v, want zeroes", settings)
	}
}

// Explicit cache write (e.g. from UpdateOpsAdvancedSettings) must be visible on the
// very next read without any DB roundtrip.
func TestSetOpenAIQuotaAutoPauseSettings_VisibleImmediately(t *testing.T) {
	svc := appsettings.NewSettingService(testutil.NewRuntimeSettingRepoStub(), &config.Config{})

	svc.SetOpenAIQuotaAutoPauseSettings(domain.OpsOpenAIAccountQuotaAutoPauseSettings{
		DefaultThreshold5h: 0.88,
		DefaultThreshold7d: 0.77,
	})

	got := svc.GetOpenAIQuotaAutoPauseSettings(context.Background())
	if got.DefaultThreshold5h != 0.88 || got.DefaultThreshold7d != 0.77 {
		t.Fatalf("after Set, Get = %+v, want {0.88, 0.77}", got)
	}
}
