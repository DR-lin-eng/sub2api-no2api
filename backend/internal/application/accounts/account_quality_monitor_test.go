package accounts

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type qualityRepoStub struct {
	ports.AccountRepository
	groups   map[int64][]int64
	extra    map[int64]map[string]any
	accounts []domain.Account
}

func (r *qualityRepoStub) ListAllWithFilters(context.Context, string, string, string, string, int64, string) ([]domain.Account, error) {
	return append([]domain.Account(nil), r.accounts...), nil
}

func (r *qualityRepoStub) BindGroups(_ context.Context, accountID int64, ids []int64) error {
	r.groups[accountID] = append([]int64(nil), ids...)
	return nil
}

func (r *qualityRepoStub) UpdateExtra(_ context.Context, accountID int64, updates map[string]any) error {
	if r.extra[accountID] == nil {
		r.extra[accountID] = map[string]any{}
	}
	for key, value := range updates {
		r.extra[accountID][key] = value
	}
	return nil
}

type qualityGroupRepoStub struct {
	ports.GroupRepository
	group *domain.Group
}

func (r qualityGroupRepoStub) GetByID(context.Context, int64) (*domain.Group, error) {
	return r.group, nil
}

func TestQualityGroupSwitchPreservesOriginalAndRestoresAfterRecovery(t *testing.T) {
	targetID := int64(20)
	repo := &qualityRepoStub{groups: map[int64][]int64{}, extra: map[int64]map[string]any{}}
	svc := &AccountQualityMonitoringService{accountRepo: repo, groupRepo: qualityGroupRepoStub{group: &domain.Group{ID: targetID, Platform: domain.PlatformOpenAI, Status: domain.StatusActive}}}
	account := &domain.Account{ID: 7, Platform: domain.PlatformOpenAI, GroupIDs: []int64{10, 11}, Extra: map[string]any{}}
	result := &appsettings.AccountInspectionAccountResult{}
	require.NoError(t, svc.switchQualityGroup(context.Background(), account, &targetID, result))
	require.Equal(t, "switched_group", result.QualityAction)
	require.Equal(t, []int64{20}, repo.groups[7])
	require.Equal(t, []int64{10, 11}, repo.extra[7][domain.AccountQualityOriginalGroupsExtraKey])

	account.GroupIDs = []int64{20}
	account.Extra = map[string]any{domain.AccountQualityOriginalGroupsExtraKey: []any{float64(10), float64(11)}, domain.AccountQualityRoutingGroupExtraKey: float64(20)}
	result = &appsettings.AccountInspectionAccountResult{}
	require.NoError(t, svc.restoreQualityGroups(context.Background(), account, nil, nil, result))
	require.Equal(t, "restored_group", result.QualityAction)
	require.Equal(t, []int64{10, 11}, repo.groups[7])
}

func TestQualityGroupRestorePreservesManualGroupChange(t *testing.T) {
	repo := &qualityRepoStub{groups: map[int64][]int64{}, extra: map[int64]map[string]any{}}
	svc := &AccountQualityMonitoringService{accountRepo: repo}
	account := &domain.Account{ID: 8, GroupIDs: []int64{30}, Extra: map[string]any{domain.AccountQualityOriginalGroupsExtraKey: []any{float64(10)}, domain.AccountQualityRoutingGroupExtraKey: float64(20)}}
	result := &appsettings.AccountInspectionAccountResult{}
	require.NoError(t, svc.restoreQualityGroups(context.Background(), account, nil, nil, result))
	require.Equal(t, "manual_group_change_preserved", result.QualityAction)
	require.Empty(t, repo.groups)
}

func TestQualityExtraUpdateKeepsBoundedHistory(t *testing.T) {
	updated := map[string]any{}
	for i := 0; i < 30; i++ {
		updated = qualityExtraUpdate(updated, "healthy", 0, i+1, time.Unix(int64(i), 0), "passed", "")
	}
	history, ok := updated[accountQualityHistoryExtraKey].([]map[string]any)
	require.True(t, ok)
	require.Len(t, history, 24)
}

func TestQualityDefaultPromptIsDeterministic(t *testing.T) {
	settings := DefaultAccountQualitySettings()
	require.Contains(t, settings.Prompt, "SVG")
	require.Contains(t, settings.Prompt, "鹈鹕骑自行车")
}

func TestQualityProbeEligibleUsesSourceAndDegradedGroups(t *testing.T) {
	source, degraded := int64(10), int64(20)
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, GroupIDs: []int64{10}}
	require.True(t, qualityProbeEligible(account, &source, &degraded))
	account.GroupIDs = []int64{20}
	require.True(t, qualityProbeEligible(account, &source, &degraded), "configured degraded group must remain in the recovery queue")
	account.GroupIDs = []int64{30}
	require.False(t, qualityProbeEligible(account, &source, &degraded))

	// Preserve recovery for accounts routed by an older degraded-group setting.
	account.Extra = map[string]any{domain.AccountQualityRoutingGroupExtraKey: float64(20)}
	account.GroupIDs = []int64{20}
	require.True(t, qualityProbeEligible(account, &source, nil))
}

func TestQualityGroupRestoreMovesConfiguredDegradedGroupToSource(t *testing.T) {
	source, degraded := int64(10), int64(20)
	repo := &qualityRepoStub{groups: map[int64][]int64{}, extra: map[int64]map[string]any{}}
	svc := &AccountQualityMonitoringService{accountRepo: repo}
	account := &domain.Account{ID: 9, GroupIDs: []int64{degraded}, Extra: map[string]any{}}
	result := &appsettings.AccountInspectionAccountResult{}

	require.NoError(t, svc.restoreQualityGroups(context.Background(), account, &source, &degraded, result))
	require.Equal(t, "restored_group", result.QualityAction)
	require.Equal(t, []int64{source}, repo.groups[account.ID])
}

func TestQualityGroupRestorePreservesAdditionalManualBindingsWithoutMarker(t *testing.T) {
	source, degraded := int64(10), int64(20)
	repo := &qualityRepoStub{groups: map[int64][]int64{}, extra: map[int64]map[string]any{}}
	svc := &AccountQualityMonitoringService{accountRepo: repo}
	account := &domain.Account{ID: 10, GroupIDs: []int64{degraded, 30}, Extra: map[string]any{}}
	result := &appsettings.AccountInspectionAccountResult{}

	require.NoError(t, svc.restoreQualityGroups(context.Background(), account, &source, &degraded, result))
	require.Equal(t, "healthy", result.QualityAction)
	require.Empty(t, repo.groups)
}

func TestQualityMonitoringRestoresConfiguredDegradedGroupAfterRecoveryThreshold(t *testing.T) {
	source, degraded := int64(10), int64(20)
	account := domain.Account{ID: 11, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, GroupIDs: []int64{degraded}, Extra: map[string]any{}}
	repo := &qualityRepoStub{groups: map[int64][]int64{}, extra: map[int64]map[string]any{}}
	probe := &qualityStageProbeStub{responses: []string{"21", "21"}}
	svc := &AccountQualityMonitoringService{accountRepo: repo, accountTestSvc: probe}
	settings := DefaultAccountQualitySettings()
	settings.Stage2Enabled = false
	settings.SourceGroupID = &source
	settings.DegradedGroupID = &degraded
	settings.RecoveryThreshold = 2

	first := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}
	require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, first, nil, settings, time.Now().UTC()))
	require.Empty(t, repo.groups, "one healthy probe must not restore before the configured threshold")
	require.Equal(t, 1, first[0].QualityConsecutivePasses)

	account.Extra = repo.extra[account.ID]
	second := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}
	previous := &appsettings.AccountQualityRunState{Results: first}
	require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, second, previous, settings, time.Now().UTC()))
	require.Equal(t, []int64{source}, repo.groups[account.ID])
	require.Equal(t, "restored_group", second[0].QualityAction)
	require.Equal(t, 2, second[0].QualityConsecutivePasses)
}

func TestQualityProbeOnlyIncludesOAuthAccounts(t *testing.T) {
	for _, accountType := range []string{domain.AccountTypeAPIKey, domain.AccountTypeServiceAccount} {
		account := &domain.Account{Platform: domain.PlatformOpenAI, Type: accountType, Status: domain.StatusActive, Schedulable: true, GroupIDs: []int64{10}}
		require.False(t, qualityProbeEligible(account, nil, nil), "account type %s must not be quality-probed", accountType)
	}
	for _, platform := range []string{domain.PlatformOpenAI, domain.PlatformGemini} {
		account := &domain.Account{Platform: platform, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, GroupIDs: []int64{10}}
		require.True(t, qualityProbeEligible(account, nil, nil), "OAuth %s account should be eligible", platform)
	}
}

func TestQualityProbeOnlyIncludesAccountsWithSchedulingEnabled(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: false}
	require.False(t, qualityProbeEligible(account, nil, nil))

	account.Schedulable = true
	require.True(t, qualityProbeEligible(account, nil, nil))
}

type qualityStageProbeStub struct {
	responses []string
	results   []*domain.ScheduledTestResult
	prompts   []string
	injected  []string
}

type blockingQualityProbeStub struct {
	started chan struct{}
	release chan struct{}
}

func (p *blockingQualityProbeStub) RunQualityTestBackground(context.Context, int64, string, string, string) (*domain.ScheduledTestResult, error) {
	close(p.started)
	<-p.release
	return &domain.ScheduledTestResult{Status: "success", ResponseText: "21"}, nil
}

func (p *qualityStageProbeStub) RunQualityTestBackground(ctx context.Context, _ int64, _, prompt, _ string) (*domain.ScheduledTestResult, error) {
	p.prompts = append(p.prompts, prompt)
	p.injected = append(p.injected, accountTestTurnState(ctx))
	if len(p.results) > 0 {
		result := p.results[0]
		p.results = p.results[1:]
		return result, nil
	}
	response := ""
	if len(p.responses) > 0 {
		response, p.responses = p.responses[0], p.responses[1:]
	}
	return &domain.ScheduledTestResult{Status: "success", ResponseText: response}, nil
}

func TestQualityMonitoringInjectsRandomConfiguredStateAndRecordsCapturedState(t *testing.T) {
	account := domain.Account{ID: 19, Name: "turn-state", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	probe := &qualityStageProbeStub{results: []*domain.ScheduledTestResult{{Status: "success", ResponseText: "21", TurnState: "captured-high-state"}}}
	codexSettings, err := json.Marshal(appsettings.CodexSimulationSettings{
		TurnStates:          []string{"state-a", "state-b", "other-account"},
		TurnStateAccountIDs: map[string][]int64{"other-account": {20}},
		ContinuationMode:    "off",
		StateTTLSeconds:     60,
	})
	require.NoError(t, err)
	settingsRepo := &inspectionSettingRepoStub{values: map[string]string{domain.SettingKeyCodexSimulationSettings: string(codexSettings)}}
	svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: probe, settingRepo: settingsRepo}
	settings := DefaultAccountQualitySettings()
	settings.Stage2Enabled = false
	settings.InjectTurnState = true
	rows := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}

	require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, rows, nil, settings, time.Now().UTC()))
	require.Len(t, probe.injected, 1)
	require.Contains(t, []string{"state-a", "state-b"}, probe.injected[0])
	require.Equal(t, []string{probe.injected[0]}, rows[0].QualityInjectedTurnStates)
	require.Equal(t, []string{"captured-high-state"}, rows[0].QualityTurnStates)
}

func TestQualityMonitoringDoesNotRecordStateFromFailedQualityAnswer(t *testing.T) {
	account := domain.Account{ID: 21, Name: "low-quality", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	probe := &qualityStageProbeStub{results: []*domain.ScheduledTestResult{{Status: "success", ResponseText: "20", TurnState: "captured-low-state"}}}
	svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: probe}
	settings := DefaultAccountQualitySettings()
	settings.Stage2Enabled = false
	rows := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}

	require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, rows, nil, settings, time.Now().UTC()))
	require.Empty(t, rows[0].QualityTurnStates)
}

func TestQualityMonitoringTurnStateInjectionCanBeDisabled(t *testing.T) {
	account := domain.Account{ID: 22, Name: "control", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	probe := &qualityStageProbeStub{results: []*domain.ScheduledTestResult{{Status: "success", ResponseText: "21", TurnState: "captured-control"}}}
	codexSettings, err := json.Marshal(appsettings.CodexSimulationSettings{TurnStates: []string{"configured-state"}, ContinuationMode: "off", StateTTLSeconds: 60})
	require.NoError(t, err)
	svc := &AccountQualityMonitoringService{
		accountRepo:    &qualityRepoStub{extra: map[int64]map[string]any{}},
		accountTestSvc: probe,
		settingRepo:    &inspectionSettingRepoStub{values: map[string]string{domain.SettingKeyCodexSimulationSettings: string(codexSettings)}},
	}
	settings := DefaultAccountQualitySettings()
	settings.Stage2Enabled = false
	settings.InjectTurnState = false
	rows := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}

	require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, rows, nil, settings, time.Now().UTC()))
	require.Equal(t, []string{""}, probe.injected)
	require.Empty(t, rows[0].QualityInjectedTurnStates)
	require.Equal(t, []string{"captured-control"}, rows[0].QualityTurnStates)
}

func TestQualityStagesCanRunIndependently(t *testing.T) {
	account := domain.Account{ID: 9, Name: "quality", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	results := func() []appsettings.AccountInspectionAccountResult {
		return []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}
	}
	stage1Probe := &qualityStageProbeStub{responses: []string{"21"}}
	stage1Svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: stage1Probe}
	stage1Settings := DefaultAccountQualitySettings()
	stage1Settings.Stage2Enabled = false
	stage1Results := results()
	require.NoError(t, stage1Svc.runQualityMonitoring(context.Background(), []domain.Account{account}, stage1Results, nil, stage1Settings, time.Now().UTC()))
	require.Len(t, stage1Probe.prompts, 1)
	require.Equal(t, "passed", stage1Results[0].QualityStage1Status)
	require.Equal(t, "disabled", stage1Results[0].QualityStage2Status)

	stage2Probe := &qualityStageProbeStub{responses: []string{modelAHTML}}
	stage2Svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: stage2Probe}
	stage2Settings := DefaultAccountQualitySettings()
	stage2Settings.Stage1Enabled = false
	stage2Results := results()
	require.NoError(t, stage2Svc.runQualityMonitoring(context.Background(), []domain.Account{account}, stage2Results, nil, stage2Settings, time.Now().UTC()))
	require.Len(t, stage2Probe.prompts, 1)
	require.Equal(t, "disabled", stage2Results[0].QualityStage1Status)
	require.Equal(t, "passed", stage2Results[0].QualityStage2Status)
}

func TestInterruptedDrawingUsesTextStageAsAccountVerdict(t *testing.T) {
	account := domain.Account{ID: 16, Name: "partial-drawing", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	settings := DefaultAccountQualitySettings()
	settings.Stage1Enabled, settings.Stage2Enabled = true, true
	probe := &qualityStageProbeStub{results: []*domain.ScheduledTestResult{
		{Status: "success", ResponseText: "21", ReasoningTokens: reasoningTokenPtr(80)},
		{Status: "failed", ResponseText: `<html><body><svg><script>Math.sin(0);requestAnimationFrame(tick)</script>`, ErrorMessage: "stream ended before response.completed"},
	}}
	rows := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}
	svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: probe}
	require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, rows, nil, settings, time.Now().UTC()))
	require.Equal(t, "healthy", rows[0].QualityStatus, "text answer is authoritative when drawing output is interrupted")
	require.Equal(t, "passed", rows[0].QualityStage1Status)
	require.Equal(t, "interrupted", rows[0].QualityStage2Status)
	require.NotNil(t, rows[0].QualityCodeMatch)
	require.False(t, rows[0].QualityCodeMatch.SourceComplete)
	require.Contains(t, rows[0].QualityError, "output interrupted")
}

func TestInterruptedDrawingWithoutTextStageIsUncertain(t *testing.T) {
	account := domain.Account{ID: 17, Name: "partial-only", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	settings := DefaultAccountQualitySettings()
	settings.Stage1Enabled, settings.Stage2Enabled = false, true
	probe := &qualityStageProbeStub{results: []*domain.ScheduledTestResult{{Status: "failed", ResponseText: `<svg><path`, ErrorMessage: "stream ended"}}}
	rows := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}
	svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: probe}
	require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, rows, nil, settings, time.Now().UTC()))
	require.Equal(t, "uncertain", rows[0].QualityStatus)
	require.Equal(t, "interrupted", rows[0].QualityStage2Status)
}

func TestQualityStagesBothDisabledSkipProbe(t *testing.T) {
	account := domain.Account{ID: 13, Name: "quality", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	probe := &qualityStageProbeStub{}
	svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: probe}
	settings := DefaultAccountQualitySettings()
	settings.Stage1Enabled = false
	settings.Stage2Enabled = false
	results := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}
	require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, results, nil, settings, time.Now().UTC()))
	require.Empty(t, probe.prompts)
	require.Equal(t, "disabled", results[0].QualityStatus)
	require.Equal(t, "disabled", results[0].QualityStage1Status)
	require.Equal(t, "disabled", results[0].QualityStage2Status)
}

func TestStartNowReturnsRunningStateBeforeLongProbeCompletes(t *testing.T) {
	settings := DefaultAccountQualitySettings()
	settings.Enabled = true
	settings.Stage2Enabled = false
	settingsJSON, err := json.Marshal(settings)
	require.NoError(t, err)
	probe := &blockingQualityProbeStub{started: make(chan struct{}), release: make(chan struct{})}
	repo := &qualityRepoStub{accounts: []domain.Account{{ID: 15, Name: "slow-drawing", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}}, extra: map[int64]map[string]any{}}
	settingsRepo := &inspectionSettingRepoStub{values: map[string]string{domain.SettingKeyAccountQualitySettings: string(settingsJSON)}}
	svc := NewAccountQualityMonitoringService(repo, settingsRepo, probe, nil, nil, nil)
	started := time.Now()
	state, err := svc.StartNow(context.Background(), "manual")
	require.NoError(t, err)
	require.Less(t, time.Since(started), 500*time.Millisecond)
	require.Equal(t, appsettings.AccountInspectionStatusRunning, state.Status)
	select {
	case <-probe.started:
	case <-time.After(time.Second):
		t.Fatal("background quality probe did not start")
	}
	overview, err := svc.GetOverview(context.Background(), AccountInspectionListFilter{Page: 1, PageSize: 50})
	require.NoError(t, err)
	require.Equal(t, appsettings.AccountInspectionStatusRunning, overview.Run.Status)
	require.Equal(t, 1, overview.Run.Progress.Total)
	require.Equal(t, 0, overview.Run.Progress.Completed)
	close(probe.release)
	deadline := time.Now().Add(time.Second)
	for svc.running.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	require.False(t, svc.running.Load())
}

func TestQualityProgressCallbackTracksAccountStageAndCompletion(t *testing.T) {
	account := domain.Account{ID: 14, Name: "progress-account", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	probe := &qualityStageProbeStub{responses: []string{"21", "<svg/>"}}
	svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: probe}
	settings := DefaultAccountQualitySettings()
	results := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}
	var events []string
	progress := func(index int, stage string, done bool) {
		events = append(events, fmt.Sprintf("%d:%s:%t", index, stage, done))
	}
	require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, results, nil, settings, time.Now().UTC(), progress))
	require.Equal(t, []string{"0:stage1:false", "0:stage2:false", "0:saving:false", "0:complete:true"}, events)
}

func TestQualityStageOneNonTwentyOneIsDegraded(t *testing.T) {
	probe := &qualityStageProbeStub{responses: []string{"20"}}
	svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: probe}
	settings := DefaultAccountQualitySettings()
	settings.Stage2Enabled = false
	settings.FailureThreshold = 1
	account := domain.Account{ID: 10, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
	results := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}
	require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, results, nil, settings, time.Now().UTC()))
	require.Equal(t, "wrong", results[0].QualityStage1Status)
	require.Equal(t, "degraded", results[0].QualityStatus)
}

func TestQualityStageOneRequiresExactConfiguredAnswer(t *testing.T) {
	for _, answer := range []string{"答案：21", "21。", "最终答案是 21", "210"} {
		t.Run(answer, func(t *testing.T) {
			probe := &qualityStageProbeStub{responses: []string{answer}}
			svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: probe}
			settings := DefaultAccountQualitySettings()
			settings.Stage2Enabled = false
			settings.FailureThreshold = 1
			account := domain.Account{ID: 12, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
			results := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}
			require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, results, nil, settings, time.Now().UTC()))
			require.Equal(t, "wrong", results[0].QualityStage1Status)
			require.Equal(t, "degraded", results[0].QualityStatus)
		})
	}
}

func TestQualityReasoningTokenThresholdUsesStrictLessThan(t *testing.T) {
	for _, test := range []struct {
		name   string
		tokens *int64
		want   string
	}{{"below", func() *int64 { v := int64(99); return &v }(), "degraded"}, {"equal", func() *int64 { v := int64(100); return &v }(), "healthy"}, {"unknown", nil, "uncertain"}} {
		t.Run(test.name, func(t *testing.T) {
			probe := &qualityStageProbeStub{results: []*domain.ScheduledTestResult{{Status: "success", ResponseText: "21", ReasoningTokens: test.tokens}}}
			svc := &AccountQualityMonitoringService{accountRepo: &qualityRepoStub{extra: map[int64]map[string]any{}}, accountTestSvc: probe}
			settings := DefaultAccountQualitySettings()
			settings.Stage2Enabled = false
			settings.MinReasoningTokens = 100
			account := domain.Account{ID: 11, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
			results := []appsettings.AccountInspectionAccountResult{neutralAccountInspectionResult(&account, time.Now().UTC())}
			require.NoError(t, svc.runQualityMonitoring(context.Background(), []domain.Account{account}, results, nil, settings, time.Now().UTC()))
			require.Equal(t, test.want, results[0].QualityStatus)
			require.Equal(t, test.tokens, results[0].QualityReasoningTokens)
		})
	}
}

func TestQualityReasoningDistributionIncludesZeroAndUnknown(t *testing.T) {
	zero, high := int64(0), int64(1200)
	got := summarizeReasoningTokenDistribution([]appsettings.AccountInspectionAccountResult{{QualityStage1Status: "passed", QualityReasoningTokens: &zero}, {QualityStage1Status: "passed", QualityReasoningTokens: &high}, {QualityStage1Status: "uncertain"}, {QualityStage1Status: "disabled", QualityReasoningTokens: &high}})
	require.Equal(t, 2, got.MeasuredAccounts)
	require.Equal(t, 1, got.UnknownAccounts)
	require.Equal(t, 1, got.Buckets[0].Count)
	require.Equal(t, 1, got.Buckets[5].Count)
	require.InDelta(t, 600, *got.AverageTokens, 0.001)
}
