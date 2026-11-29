package service

import (
	"context"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	"github.com/stretchr/testify/require"
)

type codexSimulationSettingRepo struct {
	mu     sync.Mutex
	values map[string]string
	gets   int
}

func newCodexSimulationSettingRepo() *codexSimulationSettingRepo {
	return &codexSimulationSettingRepo{values: make(map[string]string)}
}

func (r *codexSimulationSettingRepo) Get(_ context.Context, key string) (*Setting, error) {
	value, err := r.GetValue(context.Background(), key)
	if err != nil {
		return nil, err
	}
	return &Setting{Key: key, Value: value}, nil
}

func (r *codexSimulationSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gets++
	value, ok := r.values[key]
	if !ok {
		return "", ErrSettingNotFound
	}
	return value, nil
}

func (r *codexSimulationSettingRepo) Set(_ context.Context, key, value string) error {
	r.mu.Lock()
	r.values[key] = value
	r.mu.Unlock()
	return nil
}

func (r *codexSimulationSettingRepo) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	result := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, err := r.GetValue(ctx, key); err == nil {
			result[key] = value
		}
	}
	return result, nil
}

func (r *codexSimulationSettingRepo) SetMultiple(ctx context.Context, values map[string]string) error {
	for key, value := range values {
		if err := r.Set(ctx, key, value); err != nil {
			return err
		}
	}
	return nil
}

func (r *codexSimulationSettingRepo) GetAll(_ context.Context) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make(map[string]string, len(r.values))
	for key, value := range r.values {
		result[key] = value
	}
	return result, nil
}

func (r *codexSimulationSettingRepo) Delete(_ context.Context, key string) error {
	r.mu.Lock()
	delete(r.values, key)
	r.mu.Unlock()
	return nil
}

func (r *codexSimulationSettingRepo) raw(key string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.values[key]
}

func (r *codexSimulationSettingRepo) getCalls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.gets
}

func TestCodexSimulationSettingsFallBackToYAMLWhenDBRowIsMissing(t *testing.T) {
	cfg := &config.Config{}
	cfg.Gateway.CodexSimulation = config.GatewayCodexSimulationConfig{
		FullSimulationEnabled: true,
		ContinuationMode:      "shadow",
		StateTTLSeconds:       3600,
		IdentitySecret:        codexSimulationTestSecret,
	}
	svc := NewSettingService(newCodexSimulationSettingRepo(), cfg)

	settings, err := svc.GetCodexSimulationSettings(context.Background())
	require.NoError(t, err)
	require.True(t, settings.FullSimulationEnabled)
	require.Equal(t, "shadow", settings.ContinuationMode)
	require.Equal(t, 3600, settings.StateTTLSeconds)
	require.Equal(t, codexSimulationTestSecret, settings.IdentitySecret)
}

func TestCLevelSimulationGateFollowsAdminSettings(t *testing.T) {
	codexsimulation.SetCLevelEnabled(false)
	t.Cleanup(func() { codexsimulation.SetCLevelEnabled(false) })
	cfg := &config.Config{}
	cfg.Gateway.CodexSimulation.CLevelSimulationEnabled = true
	svc := NewSettingService(newCodexSimulationSettingRepo(), cfg)
	require.True(t, codexsimulation.CLevelEnabled())

	_, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		CLevelSimulationEnabled: false,
		ContinuationMode:        "off",
		StateTTLSeconds:         60,
	})
	require.NoError(t, err)
	require.False(t, codexsimulation.CLevelEnabled())
}

func TestExperimentalTransportGateFollowsAdminSettings(t *testing.T) {
	codexsimulation.SetCLevelEnabled(true)
	codexsimulation.SetExperimentalTransportEnabled(false)
	t.Cleanup(func() {
		codexsimulation.SetCLevelEnabled(false)
		codexsimulation.SetExperimentalTransportEnabled(false)
	})
	repo := newCodexSimulationSettingRepo()
	cfg := &config.Config{}
	svc := NewSettingService(repo, cfg)
	updated, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		CLevelSimulationEnabled:      true,
		ExperimentalTransportEnabled: true,
		ContinuationMode:             "off",
		StateTTLSeconds:              60,
	})
	require.NoError(t, err)
	require.True(t, updated.ExperimentalTransportEnabled)
	require.True(t, codexsimulation.ExperimentalTransportEnabled())
	require.True(t, codexsimulation.CodexExperimentalTransportEnabled())
	_, err = svc.ForceDisableCodexSimulationSettings(context.Background())
	require.NoError(t, err)
	require.False(t, codexsimulation.ExperimentalTransportEnabled())
	require.False(t, codexsimulation.CodexExperimentalTransportEnabled())
}

func TestCodexPrewarmForceGateFollowsAdminSettings(t *testing.T) {
	codexsimulation.SetPrewarmContinuationEnabled(false)
	t.Cleanup(func() { codexsimulation.SetPrewarmContinuationEnabled(false) })
	repo := newCodexSimulationSettingRepo()
	svc := NewSettingService(repo, &config.Config{})
	updated, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		CodexPrewarmContinuationForceEnabled: true,
		ContinuationMode:                     "off",
		StateTTLSeconds:                      60,
	})
	require.NoError(t, err)
	require.True(t, updated.CodexPrewarmContinuationForceEnabled)
	require.True(t, codexsimulation.PrewarmContinuationEnabled())
	require.Contains(t, repo.raw(SettingKeyCodexSimulationSettings), "codex_prewarm_continuation_force_enabled")

	loaded, err := svc.GetCodexSimulationSettings(context.Background())
	require.NoError(t, err)
	require.True(t, loaded.CodexPrewarmContinuationForceEnabled)
	_, err = svc.ForceDisableCodexSimulationSettings(context.Background())
	require.NoError(t, err)
	require.False(t, codexsimulation.PrewarmContinuationEnabled())
}

func TestCodexSimulationSettingsPersistedOffOverridesYAMLOn(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	require.NoError(t, repo.Set(context.Background(), SettingKeyCodexSimulationSettings,
		`{"full_simulation_enabled":false,"continuation_mode":"off","state_ttl_seconds":604800,"identity_secret":""}`))
	cfg := &config.Config{}
	cfg.Gateway.CodexSimulation = config.GatewayCodexSimulationConfig{
		FullSimulationEnabled: true,
		ContinuationMode:      "enforce",
		StateTTLSeconds:       3600,
		IdentitySecret:        codexSimulationTestSecret,
	}
	svc := NewSettingService(repo, cfg)

	settings, err := svc.GetCodexSimulationSettings(context.Background())
	require.NoError(t, err)
	require.False(t, settings.FullSimulationEnabled)
	require.Equal(t, "off", settings.ContinuationMode)
	require.Empty(t, settings.IdentitySecret)
}

func TestForceDisableCodexSimulationSettingsRepairsMalformedPersistedValue(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	require.NoError(t, repo.Set(context.Background(), SettingKeyCodexSimulationSettings, `{malformed`))
	cfg := &config.Config{}
	cfg.Gateway.CodexSimulation = config.GatewayCodexSimulationConfig{
		FullSimulationEnabled: true,
		ContinuationMode:      "enforce",
		StateTTLSeconds:       3600,
		IdentitySecret:        codexSimulationTestSecret,
	}
	svc := NewSettingService(repo, cfg)

	disabled, err := svc.ForceDisableCodexSimulationSettings(context.Background())
	require.NoError(t, err)
	require.False(t, disabled.FullSimulationEnabled)
	require.Equal(t, "off", disabled.ContinuationMode)
	require.Equal(t, 3600, disabled.StateTTLSeconds)
	require.Equal(t, codexSimulationTestSecret, disabled.IdentitySecret)

	var persisted CodexSimulationSettings
	require.NoError(t, json.Unmarshal([]byte(repo.raw(SettingKeyCodexSimulationSettings)), &persisted))
	require.Equal(t, *disabled, persisted)

	loaded, err := svc.GetCodexSimulationSettings(context.Background())
	require.NoError(t, err)
	require.False(t, loaded.FullSimulationEnabled)
	require.Equal(t, "off", loaded.ContinuationMode)
}

func TestCodexSimulationSettingsGenerateAndPreserveIdentitySecret(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	svc := NewSettingService(repo, &config.Config{})
	ctx := context.Background()

	enabled, err := svc.SetCodexSimulationSettings(ctx, &CodexSimulationSettings{
		FullSimulationEnabled: true,
		ContinuationMode:      "enforce",
		StateTTLSeconds:       604800,
	})
	require.NoError(t, err)
	require.True(t, enabled.IdentitySecretConfigured())
	generatedSecret := enabled.IdentitySecret
	require.NotEmpty(t, generatedSecret)

	disabled, err := svc.SetCodexSimulationSettings(ctx, &CodexSimulationSettings{
		FullSimulationEnabled: false,
		ContinuationMode:      "off",
		StateTTLSeconds:       604800,
	})
	require.NoError(t, err)
	require.Equal(t, generatedSecret, disabled.IdentitySecret)

	reenabled, err := svc.SetCodexSimulationSettings(ctx, &CodexSimulationSettings{
		FullSimulationEnabled: true,
		ContinuationMode:      "shadow",
		StateTTLSeconds:       604800,
	})
	require.NoError(t, err)
	require.Equal(t, generatedSecret, reenabled.IdentitySecret)

	var persisted CodexSimulationSettings
	require.NoError(t, json.Unmarshal([]byte(repo.raw(SettingKeyCodexSimulationSettings)), &persisted))
	require.Equal(t, generatedSecret, persisted.IdentitySecret)
}

func TestCodexSimulationSettingsPreserveYAMLSecretWhenDBOverrideHasNone(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	require.NoError(t, repo.Set(context.Background(), SettingKeyCodexSimulationSettings,
		`{"full_simulation_enabled":false,"continuation_mode":"off","state_ttl_seconds":604800,"identity_secret":""}`))
	cfg := &config.Config{}
	cfg.Gateway.CodexSimulation.IdentitySecret = codexSimulationTestSecret
	svc := NewSettingService(repo, cfg)

	settings, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		FullSimulationEnabled: true,
		ContinuationMode:      "shadow",
		StateTTLSeconds:       604800,
	})
	require.NoError(t, err)
	require.Equal(t, codexSimulationTestSecret, settings.IdentitySecret)
}

func TestCodexSimulationSettingsRejectInvalidModeAndTTL(t *testing.T) {
	for _, test := range []struct {
		name     string
		settings CodexSimulationSettings
	}{
		{name: "mode", settings: CodexSimulationSettings{ContinuationMode: "enabled", StateTTLSeconds: 60}},
		{name: "ttl", settings: CodexSimulationSettings{ContinuationMode: "off", StateTTLSeconds: 0}},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := newCodexSimulationSettingRepo()
			svc := NewSettingService(repo, &config.Config{})
			_, err := svc.SetCodexSimulationSettings(context.Background(), &test.settings)
			require.Error(t, err)
			require.Empty(t, repo.raw(SettingKeyCodexSimulationSettings))
		})
	}
}

func TestCodexSimulationSettingsNormalizeTurnStatePool(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	svc := NewSettingService(repo, &config.Config{})
	settings, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		TurnStateReplayEnabled: true,
		TurnStates:             []string{" state-a ", "state-a", "state-b"},
		TurnStateAccountIDs: map[string][]int64{
			"state-a": {7, 7, -1},
			"removed": {8},
		},
		ContinuationMode: "off",
		StateTTLSeconds:  60,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"state-a", "state-b"}, settings.TurnStates)
	require.Equal(t, map[string][]int64{"state-a": {7}}, settings.TurnStateAccountIDs)

	_, err = svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		TurnStates:       []string{"valid", "bad\r\nvalue"},
		ContinuationMode: "off",
		StateTTLSeconds:  60,
	})
	require.ErrorContains(t, err, "invalid HTTP header bytes")

	_, err = svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		TurnStateReplayEnabled: true,
		ContinuationMode:       "off",
		StateTTLSeconds:        60,
	})
	require.ErrorContains(t, err, "turn_states must not be empty")
}

func TestCodexSimulationSettingsNormalizeAutomaticTurnStateModels(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	svc := NewSettingService(repo, &config.Config{})
	settings, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		TurnStateAutoReplayEnabled: true,
		TurnStateWatchModels:       []string{" GPT-5.6-CODEX ", "gpt-5.6-codex", "gpt-5.5-codex"},
		ContinuationMode:           "off",
		StateTTLSeconds:            60,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"gpt-5.6-codex", "gpt-5.5-codex"}, settings.TurnStateWatchModels)
	require.Equal(t, 292, settings.TurnStateTargetLength)

	_, err = svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		TurnStateAutoReplayEnabled: true,
		ContinuationMode:           "off",
		StateTTLSeconds:            60,
	})
	require.ErrorContains(t, err, "turn_state_watch_models must not be empty")

	_, err = svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		TurnStateTargetLength: 8193,
		ContinuationMode:      "off",
		StateTTLSeconds:       60,
	})
	require.ErrorContains(t, err, "turn_state_target_length must be between")
}

func TestSyncCodexTurnStatesFromAccountQualityPreservesManualAndBindsCapturedStates(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	svc := NewSettingService(repo, &config.Config{})
	_, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		TurnStates:          []string{"manual-state", "old-synced"},
		TurnStateAccountIDs: map[string][]int64{"old-synced": {3}},
		ContinuationMode:    "off",
		StateTTLSeconds:     60,
	})
	require.NoError(t, err)
	quality := AccountQualityRunState{Status: AccountInspectionStatusSucceeded, Results: []AccountInspectionAccountResult{
		{AccountID: 7, QualityStatus: "healthy", QualityTurnStates: []string{"shared-state", "state-seven"}},
		{AccountID: 8, QualityStatus: "healthy", QualityTurnStates: []string{"shared-state"}},
		{AccountID: 9, QualityStatus: "degraded", QualityTurnStates: []string{"rejected-state"}},
	}}
	raw, err := json.Marshal(quality)
	require.NoError(t, err)
	require.NoError(t, repo.Set(context.Background(), SettingKeyAccountQualityState, string(raw)))

	settings, err := svc.SyncCodexTurnStatesFromAccountQuality(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"manual-state", "shared-state", "state-seven"}, settings.TurnStates)
	require.ElementsMatch(t, []int64{7, 8}, settings.TurnStateAccountIDs["shared-state"])
	require.Equal(t, []int64{7}, settings.TurnStateAccountIDs["state-seven"])
	require.NotContains(t, settings.TurnStates, "old-synced")
	require.NotContains(t, settings.TurnStates, "rejected-state")
}

func TestSyncCodexTurnStatesFromAccountQualityOver100(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	svc := NewSettingService(repo, &config.Config{})
	_, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		TurnStateReplayEnabled: true,
		TurnStates:             []string{"manual-state"},
		ContinuationMode:       "off",
		StateTTLSeconds:        60,
	})
	require.NoError(t, err)

	captured := make([]string, 150)
	results := make([]AccountInspectionAccountResult, 0, len(captured)+1)
	for i := range captured {
		captured[i] = "captured-" + strconv.Itoa(i)
		results = append(results, AccountInspectionAccountResult{
			AccountID: int64(1000 + i), QualityStatus: "healthy", QualityTurnStates: []string{captured[i]},
		})
	}
	results = append(results, AccountInspectionAccountResult{
		AccountID: 8, QualityStatus: "degraded", QualityTurnStates: []string{"degraded-state"},
	})
	quality := AccountQualityRunState{Status: AccountInspectionStatusSucceeded, Results: results}
	raw, err := json.Marshal(quality)
	require.NoError(t, err)
	require.NoError(t, repo.Set(context.Background(), SettingKeyAccountQualityState, string(raw)))

	settings, err := svc.SyncCodexTurnStatesFromAccountQuality(context.Background())
	require.NoError(t, err)
	require.Equal(t, append([]string{"manual-state"}, captured...), settings.TurnStates)
	require.NotContains(t, settings.TurnStates, "degraded-state")
	require.Equal(t, []int64{1149}, settings.TurnStateAccountIDs[captured[149]])
	require.True(t, settings.TurnStateReplayEnabled)

	loaded, err := svc.GetCodexSimulationSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, settings, loaded)
	require.Contains(t, []string{"manual-state", captured[0]}, randomCodexTurnStateForAccount(*loaded, 1000))
	require.Equal(t, "manual-state", randomCodexTurnStateForAccount(*loaded, 8))
}

func TestCodexTurnStatePoolStillHasCountLimit(t *testing.T) {
	states := make([]string, codexTurnStateMaxEntries+1)
	for i := range states {
		states[i] = "state-" + strconv.Itoa(i)
	}
	_, err := normalizeCodexTurnStates(states)
	require.ErrorContains(t, err, "turn state count exceeds")
}

func TestSyncCodexTurnStatesRequiresCompletedQualityRun(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	svc := NewSettingService(repo, &config.Config{})
	_, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		TurnStates: []string{"manual-state"}, ContinuationMode: "off", StateTTLSeconds: 60,
	})
	require.NoError(t, err)
	for _, status := range []string{AccountInspectionStatusRunning, AccountInspectionStatusFailed} {
		raw, err := json.Marshal(AccountQualityRunState{
			Status:  status,
			Results: []AccountInspectionAccountResult{{AccountID: 7, QualityStatus: "healthy", QualityTurnStates: []string{"partial-state"}}},
		})
		require.NoError(t, err)
		require.NoError(t, repo.Set(context.Background(), SettingKeyAccountQualityState, string(raw)))
		_, err = svc.SyncCodexTurnStatesFromAccountQuality(context.Background())
		require.ErrorContains(t, err, "must succeed")
		stored, err := svc.GetCodexSimulationSettings(context.Background())
		require.NoError(t, err)
		require.Equal(t, []string{"manual-state"}, stored.TurnStates)
	}
}

func TestCodexSimulationSettingsPublishImmediatelyAndRefreshAcrossInstances(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	first := NewSettingService(repo, &config.Config{})
	second := NewSettingService(repo, &config.Config{})
	ctx := context.Background()
	require.NoError(t, first.LoadCodexSimulationSettings(ctx))
	require.NoError(t, second.LoadCodexSimulationSettings(ctx))

	updated, err := first.SetCodexSimulationSettings(ctx, &CodexSimulationSettings{
		FullSimulationEnabled: true,
		ContinuationMode:      "shadow",
		StateTTLSeconds:       120,
	})
	require.NoError(t, err)
	require.True(t, first.CodexSimulationSettingsSnapshot(ctx).FullSimulationEnabled)
	require.False(t, second.CodexSimulationSettingsSnapshot(ctx).FullSimulationEnabled)

	syncCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	second.startCodexSimulationSettingsSync(syncCtx, 5*time.Millisecond)
	require.Eventually(t, func() bool {
		return reflect.DeepEqual(second.CodexSimulationSettingsSnapshot(ctx), *updated)
	}, time.Second, 5*time.Millisecond)
}

func TestCodexSimulationSettingsSnapshotNeverReadsDatabase(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	svc := NewSettingService(repo, &config.Config{})
	before := repo.getCalls()

	for range 10 {
		settings := svc.CodexSimulationSettingsSnapshot(context.Background())
		require.False(t, settings.FullSimulationEnabled)
		require.Equal(t, "off", settings.ContinuationMode)
	}

	require.Equal(t, before, repo.getCalls())
}

func TestCodexSimulationRequestKeepsStartingSnapshotAndDBOffRestoresNoOp(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	settingsService := NewSettingService(repo, &config.Config{})
	ctx := context.Background()
	_, err := settingsService.SetCodexSimulationSettings(ctx, &CodexSimulationSettings{
		FullSimulationEnabled: true,
		ContinuationMode:      "enforce",
		StateTTLSeconds:       120,
	})
	require.NoError(t, err)

	gateway := &OpenAIGatewayService{
		cfg:                &config.Config{},
		settingService:     settingsService,
		openaiWSStateStore: NewOpenAIWSStateStore(nil),
	}
	body := []byte(`{"model":"gpt-5.4","input":"hello"}`)
	account := openAIFingerprintAccount(71, map[string]any{codexFingerprintModeExtraKey: "full"})
	account.Credentials = map[string]any{"chatgpt_account_id": "snapshot-principal"}
	c := newCodexSimulationTestContext("/v1/responses")
	c.Request.Header.Set("thread-id", "snapshot-thread")
	gateway.PrepareCodexSimulationRequest(c, 1, nil, body)
	request, ok := codexSimulationRequestStateFromGin(c)
	require.True(t, ok)
	startingSecret := request.settings.IdentitySecret

	_, err = settingsService.SetCodexSimulationSettings(ctx, &CodexSimulationSettings{
		FullSimulationEnabled: false,
		ContinuationMode:      "off",
		StateTTLSeconds:       300,
	})
	require.NoError(t, err)
	_, err = gateway.PrepareCodexSimulationAttempt(ctx, c, account, body)
	require.NoError(t, err)
	attempt, ok := codexSimulationAttemptFromGin(c)
	require.True(t, ok)
	require.NotNil(t, attempt.fingerprint)
	require.Equal(t, startingSecret, attempt.request.settings.IdentitySecret)
	require.Equal(t, 120, attempt.request.settings.StateTTLSeconds)

	newRequest := newCodexSimulationTestContext("/v1/responses")
	gateway.PrepareCodexSimulationRequest(newRequest, 1, nil, body)
	_, ok = codexSimulationRequestStateFromGin(newRequest)
	require.False(t, ok)
	unchanged, err := gateway.PrepareCodexSimulationAttempt(ctx, newRequest, account, body)
	require.NoError(t, err)
	require.Equal(t, body, unchanged)
	_, ok = codexSimulationAttemptFromGin(newRequest)
	require.False(t, ok)
}

func TestCodexSimulationRejectsExistingContinuationAfterSecretRotation(t *testing.T) {
	repo := newCodexSimulationSettingRepo()
	settingsService := NewSettingService(repo, &config.Config{})
	ctx := context.Background()
	_, err := settingsService.SetCodexSimulationSettings(ctx, &CodexSimulationSettings{
		FullSimulationEnabled: true,
		ContinuationMode:      "enforce",
		StateTTLSeconds:       120,
		IdentitySecret:        strings.Repeat("a", 32),
	})
	require.NoError(t, err)

	gateway := &OpenAIGatewayService{
		cfg:                &config.Config{},
		settingService:     settingsService,
		openaiWSStateStore: NewOpenAIWSStateStore(nil),
	}
	account := openAIFingerprintAccount(72, map[string]any{codexFingerprintModeExtraKey: "full"})
	account.Credentials = map[string]any{"chatgpt_account_id": "epoch-principal"}
	body := []byte(`{"model":"gpt-5.4","input":"hello"}`)
	c := newCodexSimulationTestContext("/v1/responses")
	gateway.PrepareCodexSimulationRequest(c, 1, nil, body)
	_, err = gateway.prepareCodexSimulationAttemptForTurn(ctx, c, account, body, 1)
	require.NoError(t, err)

	_, err = settingsService.SetCodexSimulationSettings(ctx, &CodexSimulationSettings{
		FullSimulationEnabled: true,
		ContinuationMode:      "enforce",
		StateTTLSeconds:       120,
		IdentitySecret:        strings.Repeat("b", 32),
	})
	require.NoError(t, err)
	_, err = gateway.prepareCodexSimulationAttemptForTurn(ctx, c, account, body, 2)
	var terminalErr *CodexContinuationTerminalError
	require.ErrorAs(t, err, &terminalErr)
	require.Contains(t, terminalErr.Message, "settings changed")
}

func TestCodexPrewarmRoleRewriteGateFollowsAdminSettings(t *testing.T) {
	codexsimulation.SetPrewarmRoleRewriteDisabled(false)
	t.Cleanup(func() { codexsimulation.SetPrewarmRoleRewriteDisabled(false) })
	repo := newCodexSimulationSettingRepo()
	svc := NewSettingService(repo, &config.Config{})

	enabled, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		ContinuationMode: "off",
		StateTTLSeconds:  60,
	})
	require.NoError(t, err)
	require.False(t, enabled.CodexPrewarmRoleRewriteDisabled)
	require.True(t, codexsimulation.PrewarmRoleRewriteEnabled(), "settings saved without the switch keep the rewrite on")
	require.NotContains(t, repo.raw(SettingKeyCodexSimulationSettings), "codex_prewarm_role_rewrite_disabled")

	disabled, err := svc.SetCodexSimulationSettings(context.Background(), &CodexSimulationSettings{
		CodexPrewarmRoleRewriteDisabled: true,
		ContinuationMode:                "off",
		StateTTLSeconds:                 60,
	})
	require.NoError(t, err)
	require.True(t, disabled.CodexPrewarmRoleRewriteDisabled)
	require.False(t, codexsimulation.PrewarmRoleRewriteEnabled())

	loaded, err := svc.GetCodexSimulationSettings(context.Background())
	require.NoError(t, err)
	require.True(t, loaded.CodexPrewarmRoleRewriteDisabled)
}
