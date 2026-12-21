package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/idempotency"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
	"sync"
	"sync/atomic"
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
func TestSelectOpenAIAutoResetCandidate_FailsClosed(t *testing.T) {
	candidates := []openAIAutoResetCreditCandidate{
		{ID: "later", ExpiresAt: "2026-09-02T00:00:00Z"},
		{ID: "earlier", ExpiresAt: "2026-09-01T00:00:00Z"},
	}
	selected, err := selectOpenAIAutoResetCandidate(candidates, 2, nil, "cycle-a")
	require.NoError(t, err)
	require.Equal(t, "earlier", selected.ID)

	_, err = selectOpenAIAutoResetCandidate([]openAIAutoResetCreditCandidate{
		{ExpiresAt: "2026-09-01T00:00:00Z"},
	}, 1, nil, "cycle-a")
	require.Error(t, err)

	_, err = selectOpenAIAutoResetCandidate(candidates, 2, &domain.OpenAIAutoResetCreditState{
		AttemptCycleHash: "cycle-a", AttemptCreditHash: shortOpenAIAutoResetHash("missing"),
	}, "cycle-a")
	require.Error(t, err, "模糊结果后原卡消失时不得切换下一张卡")
}

func TestOpenAIQuotaAutoResetService_AssessesIndependentWindows(t *testing.T) {
	service := &OpenAIQuotaAutoResetService{}
	account := &domain.Account{Extra: map[string]any{
		"auto_pause_5h_disabled": true,
		"auto_pause_7d_disabled": true,
	}}
	config := domain.OpenAIAutoResetCreditConfig{Enabled: true, Threshold5h: 0.8, Threshold7d: 0.9}
	tests := []struct {
		name       string
		fiveHour   float64
		sevenDay   float64
		wantWindow string
	}{
		{name: "5h", fiveHour: 0.8, sevenDay: 0.2, wantWindow: "5h"},
		{name: "7d", fiveHour: 0.2, sevenDay: 0.9, wantWindow: "7d"},
		{name: "同时触发", fiveHour: 0.95, sevenDay: 0.95, wantWindow: "5h+7d"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assessment := service.buildAssessment(account, config, test.fiveHour, test.sevenDay)
			require.True(t, assessment.resetReached)
			require.Equal(t, test.wantWindow, assessment.triggerWindow)
		})
	}

	config.Disabled5h = true
	assessment := service.buildAssessment(account, config, 1.0, 0.5)
	require.False(t, assessment.resetReached)
	assessment = service.buildAssessment(account, config, 1.0, 0.9)
	require.True(t, assessment.resetReached)
	require.Equal(t, "7d", assessment.triggerWindow)

	pauseAccount := &domain.Account{Extra: map[string]any{
		"auto_pause_5h_threshold": 0.8,
		"auto_pause_7d_threshold": 0.8,
	}}
	pauseAssessment := service.buildAssessment(pauseAccount, config, 0.9, 0.2)
	require.False(t, pauseAssessment.resetReached)
	require.False(t, pauseAssessment.pauseReached)
	require.Empty(t, pauseAssessment.triggerWindow)
}

type autoResetTestAccountRepo struct {
	ports.AccountRepository
	mu      sync.Mutex
	account *domain.Account
}

func (r *autoResetTestAccountRepo) GetByID(_ context.Context, id int64) (*domain.Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	copy := *r.account
	copy.Extra = cloneOpenAIAutoResetExtra(r.account.Extra)
	return &copy, nil
}

func (r *autoResetTestAccountRepo) Update(_ context.Context, account *domain.Account) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copied := *account
	copied.Extra = cloneOpenAIAutoResetExtra(account.Extra)
	r.account = &copied
	return nil
}

func (r *autoResetTestAccountRepo) ListShadowsByParent(_ context.Context, _ int64) ([]*domain.Account, error) {
	return nil, nil
}

func (r *autoResetTestAccountRepo) UpdateExtra(_ context.Context, id int64, updates map[string]any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.account.Extra == nil {
		r.account.Extra = make(map[string]any)
	}
	for key, value := range updates {
		r.account.Extra[key] = value
	}
	return nil
}

type autoResetTestQuota struct {
	usage        *openAIAutoResetUsage
	resetCalls   atomic.Int32
	resetEntered chan struct{}
	releaseReset chan struct{}
	enterOnce    sync.Once
	mu           sync.Mutex
	resetArgs    [][2]string
	failFirst    bool
	queryCalls   atomic.Int32
	queryErr     error
	onQueryUsage func()
}

func (q *autoResetTestQuota) QueryAutoResetUsage(context.Context, int64) (*openAIAutoResetUsage, error) {
	q.queryCalls.Add(1)
	if q.onQueryUsage != nil {
		q.onQueryUsage()
	}
	if q.queryErr != nil {
		return nil, q.queryErr
	}
	copy := *q.usage
	return &copy, nil
}

func (q *autoResetTestQuota) CacheResetCreditsSnapshot(context.Context, int64, *gatewayprotocol.OpenAIRateLimitResetCredits) error {
	return nil
}

func (q *autoResetTestQuota) CacheRateLimitSnapshot(context.Context, int64, *gatewayprotocol.OpenAIQuotaUsage) error {
	return nil
}

func (q *autoResetTestQuota) ResetCreditTargeted(_ context.Context, _ int64, creditID, redeemRequestID string) (*domain.OpenAIQuotaResetResult, error) {
	if creditID == "" || redeemRequestID == "" {
		panic("targeted reset identifiers must be present")
	}
	call := q.resetCalls.Add(1)
	q.mu.Lock()
	q.resetArgs = append(q.resetArgs, [2]string{creditID, redeemRequestID})
	q.mu.Unlock()
	if q.failFirst && call == 1 {
		return nil, context.DeadlineExceeded
	}
	if q.resetEntered != nil {
		q.enterOnce.Do(func() { close(q.resetEntered) })
	}
	if q.releaseReset != nil {
		<-q.releaseReset
	}
	return &domain.OpenAIQuotaResetResult{Code: "ok", WindowsReset: 2}, nil
}

type autoResetTestRecoverer struct{}

func (autoResetTestRecoverer) RecoverAccountState(context.Context, int64, scheduler.AccountRecoveryOptions) (*scheduler.SuccessfulTestRecoveryResult, error) {
	return &scheduler.SuccessfulTestRecoveryResult{ClearedRateLimit: true}, nil
}

func TestOpenAIQuotaAutoResetService_ConcurrentInstancesConsumeOnce(t *testing.T) {
	now := time.Now().UTC()
	account := &domain.Account{
		ID: 99, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Status: domain.StatusActive, Schedulable: true,
		Extra: map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey:     true,
			domain.OpenAIAutoResetCredit5hThresholdExtraKey: 1.0,
			domain.OpenAIAutoResetCredit7dThresholdExtraKey: 1.0,
			"codex_5h_used_percent":                         100.0,
			"codex_7d_used_percent":                         10.0,
			"codex_usage_updated_at":                        now.Format(time.RFC3339),
			"codex_5h_reset_at":                             now.Add(time.Hour).Format(time.RFC3339),
			"codex_7d_reset_at":                             now.Add(24 * time.Hour).Format(time.RFC3339),
		},
	}
	repo := &autoResetTestAccountRepo{account: account}
	usage := &openAIAutoResetUsage{
		FetchedAt: now.Unix(),
		RateLimit: &gatewayprotocol.OpenAIRateLimit{
			PrimaryWindow:   &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 100, LimitWindowSeconds: 5 * 60 * 60, ResetAfterSeconds: 3600, ResetAt: now.Add(time.Hour).Unix()},
			SecondaryWindow: &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 10, LimitWindowSeconds: 7 * 24 * 60 * 60, ResetAfterSeconds: 86400, ResetAt: now.Add(24 * time.Hour).Unix()},
		},
		RateLimitResetCredits: &gatewayprotocol.OpenAIRateLimitResetCredits{
			AvailableCount: 1,
			Credits:        []gatewayprotocol.OpenAIRateLimitResetCreditDetail{{ExpiresAt: now.Add(48 * time.Hour).Format(time.RFC3339)}},
		},
		autoResetCandidates: []openAIAutoResetCreditCandidate{{ID: "credit-sensitive-id", ExpiresAt: now.Add(48 * time.Hour).Format(time.RFC3339)}},
	}
	quota := &autoResetTestQuota{usage: usage, resetEntered: make(chan struct{}), releaseReset: make(chan struct{})}
	idempotencyRepo := testutil.NewInMemoryIdempotencyRepo()
	config := idempotency.DefaultIdempotencyConfig()
	config.ObserveOnly = false
	config.ProcessingTimeout = time.Second
	serviceA := NewOpenAIQuotaAutoResetService(repo, quota, autoResetTestRecoverer{}, idempotency.NewIdempotencyCoordinator(idempotencyRepo, config), nil, nil, nil)
	serviceB := NewOpenAIQuotaAutoResetService(repo, quota, autoResetTestRecoverer{}, idempotency.NewIdempotencyCoordinator(idempotencyRepo, config), nil, nil, nil)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = serviceA.evaluateAccount(context.Background(), account.ID)
	}()
	<-quota.resetEntered
	go func() {
		defer wg.Done()
		_ = serviceB.evaluateAccount(context.Background(), account.ID)
	}()
	time.Sleep(50 * time.Millisecond)
	close(quota.releaseReset)
	wg.Wait()

	require.Equal(t, int32(1), quota.resetCalls.Load())
	repo.mu.Lock()
	state := domain.OpenAIAutoResetStateFromExtra(repo.account.Extra)
	repo.mu.Unlock()
	require.NotNil(t, state)
	require.Equal(t, domain.OpenAIAutoResetStatusSuccess, state.Status)
	encodedState, err := json.Marshal(state)
	require.NoError(t, err)
	require.NotContains(t, string(encodedState), "credit-sensitive-id")
}

func TestOpenAIQuotaAutoResetService_TimeoutRetryReusesRequestBody(t *testing.T) {
	now := time.Now().UTC()
	account := &domain.Account{
		ID: 100, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Status: domain.StatusActive, Schedulable: true,
		Extra: map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey:     true,
			domain.OpenAIAutoResetCredit5hThresholdExtraKey: 1.0,
			domain.OpenAIAutoResetCredit7dThresholdExtraKey: 1.0,
			"codex_5h_used_percent":                         100.0,
			"codex_usage_updated_at":                        now.Format(time.RFC3339),
			"codex_5h_reset_at":                             now.Add(time.Hour).Format(time.RFC3339),
		},
	}
	repo := &autoResetTestAccountRepo{account: account}
	expiresAt := now.Add(48 * time.Hour).Format(time.RFC3339)
	quota := &autoResetTestQuota{
		failFirst: true,
		usage: &openAIAutoResetUsage{
			FetchedAt: now.Unix(),
			RateLimit: &gatewayprotocol.OpenAIRateLimit{
				PrimaryWindow: &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 100, LimitWindowSeconds: 5 * 60 * 60, ResetAfterSeconds: 3600, ResetAt: now.Add(time.Hour).Unix()},
			},
			RateLimitResetCredits: &gatewayprotocol.OpenAIRateLimitResetCredits{
				AvailableCount: 1,
				Credits:        []gatewayprotocol.OpenAIRateLimitResetCreditDetail{{ExpiresAt: expiresAt}},
			},
			autoResetCandidates: []openAIAutoResetCreditCandidate{{ID: "retry-credit", ExpiresAt: expiresAt}},
		},
	}
	idempotencyConfig := idempotency.DefaultIdempotencyConfig()
	idempotencyConfig.ObserveOnly = false
	idempotencyConfig.FailedRetryBackoff = 0
	service := NewOpenAIQuotaAutoResetService(
		repo,
		quota,
		autoResetTestRecoverer{},
		idempotency.NewIdempotencyCoordinator(testutil.NewInMemoryIdempotencyRepo(), idempotencyConfig),
		nil, nil, nil,
	)

	require.Error(t, service.evaluateAccount(context.Background(), account.ID))
	require.NoError(t, service.evaluateAccount(context.Background(), account.ID))
	quota.mu.Lock()
	args := append([][2]string(nil), quota.resetArgs...)
	quota.mu.Unlock()
	require.Len(t, args, 2)
	require.Equal(t, args[0], args[1], "超时重试必须复用相同 credit_id 与 redeem_request_id")
}

// newResetThresholdTestFixture 构造一个 7d 用量已过用卡阈值、处于停调中的账号。
func newResetThresholdTestFixture(t *testing.T, state *domain.OpenAIAutoResetCreditState, availableCredits int) (*OpenAIQuotaAutoResetService, *autoResetTestAccountRepo, *autoResetTestQuota) {
	t.Helper()
	now := time.Now().UTC()
	extra := map[string]any{
		domain.OpenAIAutoResetCreditEnabledExtraKey:     true,
		domain.OpenAIAutoResetCredit5hThresholdExtraKey: 0.95,
		domain.OpenAIAutoResetCredit7dThresholdExtraKey: 0.95,
		"codex_7d_used_percent":                         99.0,
		"codex_usage_updated_at":                        now.Format(time.RFC3339),
		"codex_7d_reset_at":                             now.Add(48 * time.Hour).Format(time.RFC3339),
	}
	if state != nil {
		extra[domain.OpenAIAutoResetCreditStateExtraKey] = state
	}
	account := &domain.Account{ID: 501, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Extra: extra}
	repo := &autoResetTestAccountRepo{account: account}
	quota := &autoResetTestQuota{usage: &openAIAutoResetUsage{
		FetchedAt: now.Unix(),
		RateLimit: &gatewayprotocol.OpenAIRateLimit{
			SecondaryWindow: &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 99, LimitWindowSeconds: 7 * 24 * 60 * 60, ResetAfterSeconds: 48 * 3600, ResetAt: now.Add(48 * time.Hour).Unix()},
		},
		RateLimitResetCredits: &gatewayprotocol.OpenAIRateLimitResetCredits{AvailableCount: availableCredits},
	}}
	idempotencyConfig := idempotency.DefaultIdempotencyConfig()
	idempotencyConfig.ObserveOnly = false
	service := NewOpenAIQuotaAutoResetService(repo, quota, autoResetTestRecoverer{},
		idempotency.NewIdempotencyCoordinator(testutil.NewInMemoryIdempotencyRepo(), idempotencyConfig), nil, nil, nil)
	return service, repo, quota
}

func (r *autoResetTestAccountRepo) setExtraForTest(key string, value any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.account.Extra[key] = value
}

func (r *autoResetTestAccountRepo) stateForTest() *domain.OpenAIAutoResetCreditState {
	r.mu.Lock()
	defer r.mu.Unlock()
	return domain.OpenAIAutoResetStateFromExtra(r.account.Extra)
}

func TestOpenAIQuotaAutoResetService_ResetThresholdSkipsRequeryWhileNoCreditIsFresh(t *testing.T) {
	now := time.Now().UTC()
	service, repo, quota := newResetThresholdTestFixture(t, &domain.OpenAIAutoResetCreditState{
		Status: domain.OpenAIAutoResetStatusNoCredit, TriggerWindow: "7d", CheckedAt: now.Format(time.RFC3339), ErrorCode: "NO_RESET_CREDIT",
	}, 0)

	for i := 0; i < 3; i++ {
		require.NoError(t, service.evaluateAccount(context.Background(), 501))
	}
	require.Zero(t, quota.queryCalls.Load(), "10 分钟内已确认无卡，调度通知不应再触发上游查询")

	stale := now.Add(-openAIAutoResetSnapshotTTL - time.Minute).Format(time.RFC3339)
	repo.setExtraForTest(domain.OpenAIAutoResetCreditStateExtraKey, &domain.OpenAIAutoResetCreditState{
		Status: domain.OpenAIAutoResetStatusNoCredit, TriggerWindow: "7d", CheckedAt: stale, ErrorCode: "NO_RESET_CREDIT",
	})
	repo.setExtraForTest("codex_usage_updated_at", stale)
	require.NoError(t, service.evaluateAccount(context.Background(), 501))
	require.Equal(t, int32(1), quota.queryCalls.Load(), "无卡结论过期后应重新查询，以便发现新发放的卡")
	require.Equal(t, domain.OpenAIAutoResetStatusNoCredit, repo.stateForTest().Status)
}

func TestOpenAIQuotaAutoResetService_ResetThresholdStillQueriesWhenCreditAvailable(t *testing.T) {
	now := time.Now().UTC()
	service, _, quota := newResetThresholdTestFixture(t, &domain.OpenAIAutoResetCreditState{
		Status: domain.OpenAIAutoResetStatusAvailable, AvailableCount: 1, TriggerWindow: "7d", CheckedAt: now.Format(time.RFC3339),
	}, 0)

	require.NoError(t, service.evaluateAccount(context.Background(), 501))
	require.Equal(t, int32(1), quota.queryCalls.Load(), "有卡时到达用卡阈值必须立即查询并进入用卡流程")
}

func TestOpenAIQuotaAutoResetService_QueryFailureBacksOffBeforeRetry(t *testing.T) {
	service, repo, quota := newResetThresholdTestFixture(t, nil, 0)
	quota.queryErr = errors.New("upstream EOF")

	require.Error(t, service.evaluateAccount(context.Background(), 501))
	require.Equal(t, int32(1), quota.queryCalls.Load())
	state := repo.stateForTest()
	require.Equal(t, domain.OpenAIAutoResetStatusFailed, state.Status)
	require.Equal(t, "RESET_CREDIT_QUERY_FAILED", state.ErrorCode)

	for i := 0; i < 3; i++ {
		require.NoError(t, service.evaluateAccount(context.Background(), 501))
	}
	require.Equal(t, int32(1), quota.queryCalls.Load(), "查询失败后一分钟内不应重复打上游")

	state.LastResultAt = time.Now().UTC().Add(-openAIAutoResetQueryFailureRetryAfter - time.Second).Format(time.RFC3339)
	repo.setExtraForTest(domain.OpenAIAutoResetCreditStateExtraKey, state)
	quota.queryErr = nil
	require.NoError(t, service.evaluateAccount(context.Background(), 501))
	require.Equal(t, int32(2), quota.queryCalls.Load(), "重试间隔过后应恢复查询")
	require.Equal(t, domain.OpenAIAutoResetStatusNoCredit, repo.stateForTest().Status)
}

func TestOpenAIQuotaAutoResetService_CancelsRedeemWhenTriggerWindowDisabledMidFlight(t *testing.T) {
	newFixture := func() (*OpenAIQuotaAutoResetService, *autoResetTestAccountRepo, *autoResetTestQuota) {
		now := time.Now().UTC()
		expiresAt := now.Add(48 * time.Hour).Format(time.RFC3339)
		account := &domain.Account{
			ID: 502, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
			Status: domain.StatusActive, Schedulable: true,
			Extra: map[string]any{
				domain.OpenAIAutoResetCreditEnabledExtraKey:     true,
				domain.OpenAIAutoResetCredit5hThresholdExtraKey: 1.0,
				domain.OpenAIAutoResetCredit7dThresholdExtraKey: 1.0,
				"codex_5h_used_percent":                         100.0,
				"codex_7d_used_percent":                         20.0,
				"codex_usage_updated_at":                        now.Format(time.RFC3339),
				"codex_5h_reset_at":                             now.Add(time.Hour).Format(time.RFC3339),
				"codex_7d_reset_at":                             now.Add(48 * time.Hour).Format(time.RFC3339),
			},
		}
		repo := &autoResetTestAccountRepo{account: account}
		quota := &autoResetTestQuota{usage: &openAIAutoResetUsage{
			FetchedAt: now.Unix(),
			RateLimit: &gatewayprotocol.OpenAIRateLimit{
				PrimaryWindow:   &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 100, LimitWindowSeconds: 5 * 60 * 60, ResetAfterSeconds: 3600, ResetAt: now.Add(time.Hour).Unix()},
				SecondaryWindow: &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 20, LimitWindowSeconds: 7 * 24 * 60 * 60, ResetAfterSeconds: 48 * 3600, ResetAt: now.Add(48 * time.Hour).Unix()},
			},
			RateLimitResetCredits: &gatewayprotocol.OpenAIRateLimitResetCredits{
				AvailableCount: 1,
				Credits:        []gatewayprotocol.OpenAIRateLimitResetCreditDetail{{ExpiresAt: expiresAt}},
			},
			autoResetCandidates: []openAIAutoResetCreditCandidate{{ID: "credit-1", ExpiresAt: expiresAt}},
		}}
		idempotencyConfig := idempotency.DefaultIdempotencyConfig()
		idempotencyConfig.ObserveOnly = false
		service := NewOpenAIQuotaAutoResetService(repo, quota, autoResetTestRecoverer{},
			idempotency.NewIdempotencyCoordinator(testutil.NewInMemoryIdempotencyRepo(), idempotencyConfig), nil, nil, nil)
		return service, repo, quota
	}

	t.Run("查询期间关闭5h时取消兑换且不残留Attempt指纹", func(t *testing.T) {
		service, repo, quota := newFixture()
		quota.onQueryUsage = func() {
			repo.setExtraForTest(domain.OpenAIAutoResetCredit5hDisabledExtraKey, true)
		}
		require.NoError(t, service.evaluateAccount(context.Background(), 502))
		require.Zero(t, quota.resetCalls.Load())
		state := repo.stateForTest()
		require.NotNil(t, state)
		require.Equal(t, domain.OpenAIAutoResetStatusAvailable, state.Status)
		require.Equal(t, 1, state.AvailableCount)
		require.Empty(t, state.TriggerWindow)
		require.Empty(t, state.AttemptCreditHash)
		require.Empty(t, state.AttemptCycleHash)
	})

	t.Run("查询期间另一实例已成功兑换且管理员关闭5h时不得覆写成功态", func(t *testing.T) {
		service, repo, quota := newFixture()
		quota.onQueryUsage = func() {
			repo.setExtraForTest(domain.OpenAIAutoResetCredit5hDisabledExtraKey, true)
			repo.setExtraForTest(domain.OpenAIAutoResetCreditStateExtraKey, &domain.OpenAIAutoResetCreditState{
				Status:            domain.OpenAIAutoResetStatusSuccess,
				TriggerWindow:     "5h",
				AvailableCount:    0,
				CheckedAt:         time.Now().UTC().Format(time.RFC3339),
				AttemptCycleHash:  "cycle-a",
				AttemptCreditHash: "credit-a",
			})
		}
		require.NoError(t, service.evaluateAccount(context.Background(), 502))
		require.Zero(t, quota.resetCalls.Load())
		state := repo.stateForTest()
		require.Equal(t, domain.OpenAIAutoResetStatusSuccess, state.Status)
		require.Zero(t, state.AvailableCount)
		require.Equal(t, "credit-a", state.AttemptCreditHash)
	})

	t.Run("查询期间另一实例进入resetting且管理员关闭5h时不得抹除原卡指纹", func(t *testing.T) {
		service, repo, quota := newFixture()
		quota.onQueryUsage = func() {
			repo.setExtraForTest(domain.OpenAIAutoResetCredit5hDisabledExtraKey, true)
			repo.setExtraForTest(domain.OpenAIAutoResetCreditStateExtraKey, &domain.OpenAIAutoResetCreditState{
				Status:            domain.OpenAIAutoResetStatusResetting,
				TriggerWindow:     "5h",
				AvailableCount:    2,
				CheckedAt:         time.Now().UTC().Format(time.RFC3339),
				AttemptCycleHash:  "cycle-a",
				AttemptCreditHash: "credit-a",
			})
		}
		require.NoError(t, service.evaluateAccount(context.Background(), 502))
		require.Zero(t, quota.resetCalls.Load())
		state := repo.stateForTest()
		require.Equal(t, domain.OpenAIAutoResetStatusResetting, state.Status)
		require.Equal(t, "credit-a", state.AttemptCreditHash)
	})

	t.Run("查询期间关闭总开关时取消兑换并收尾状态不滞留checking", func(t *testing.T) {
		service, repo, quota := newFixture()
		quota.onQueryUsage = func() {
			repo.setExtraForTest(domain.OpenAIAutoResetCreditEnabledExtraKey, false)
		}
		require.NoError(t, service.evaluateAccount(context.Background(), 502))
		require.Zero(t, quota.resetCalls.Load())
		state := repo.stateForTest()
		require.NotNil(t, state)
		require.Equal(t, domain.OpenAIAutoResetStatusAvailable, state.Status)
		require.Equal(t, 1, state.AvailableCount)
		require.Empty(t, state.TriggerWindow)
		require.Empty(t, state.AttemptCreditHash)
	})

	t.Run("查询期间关闭调度时取消兑换并收尾状态不滞留checking", func(t *testing.T) {
		service, repo, quota := newFixture()
		quota.onQueryUsage = func() {
			repo.mu.Lock()
			repo.account.Schedulable = false
			repo.mu.Unlock()
		}
		require.NoError(t, service.evaluateAccount(context.Background(), 502))
		require.Zero(t, quota.resetCalls.Load())
		state := repo.stateForTest()
		require.NotNil(t, state)
		require.Equal(t, domain.OpenAIAutoResetStatusAvailable, state.Status)
		require.Empty(t, state.TriggerWindow)
		require.Empty(t, state.AttemptCreditHash)
	})

	t.Run("无可用卡写入no_credit时仍保留已有Attempt指纹", func(t *testing.T) {
		service, repo, quota := newFixture()
		repo.setExtraForTest(domain.OpenAIAutoResetCreditStateExtraKey, &domain.OpenAIAutoResetCreditState{
			Status:            domain.OpenAIAutoResetStatusFailed,
			TriggerWindow:     "5h",
			AvailableCount:    1,
			CheckedAt:         time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339),
			LastResultAt:      time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339),
			ErrorCode:         "OPENAI_AUTO_RESET_FAILED",
			AttemptCycleHash:  "cycle-prev",
			AttemptCreditHash: "credit-prev",
		})
		quota.usage.RateLimitResetCredits.AvailableCount = 0
		quota.usage.RateLimitResetCredits.Credits = nil
		quota.usage.autoResetCandidates = nil
		require.NoError(t, service.evaluateAccount(context.Background(), 502))
		require.Zero(t, quota.resetCalls.Load())
		state := repo.stateForTest()
		require.Equal(t, domain.OpenAIAutoResetStatusNoCredit, state.Status)
		require.Equal(t, "cycle-prev", state.AttemptCycleHash)
		require.Equal(t, "credit-prev", state.AttemptCreditHash)
	})

	t.Run("查询期间账号切离OAuth后不回写自动用卡运行态", func(t *testing.T) {
		service, repo, quota := newFixture()
		quota.onQueryUsage = func() {
			repo.mu.Lock()
			repo.account.Type = domain.AccountTypeAPIKey
			for _, key := range []string{domain.OpenAIAutoResetCreditStateExtraKey, domain.OpenAIAutoResetCreditEnabledExtraKey, domain.OpenAIAutoResetCredit5hDisabledExtraKey, domain.OpenAIAutoResetCredit7dDisabledExtraKey, domain.OpenAIAutoResetCredit5hThresholdExtraKey, domain.OpenAIAutoResetCredit7dThresholdExtraKey} {
				delete(repo.account.Extra, key)
			}
			repo.mu.Unlock()
		}
		require.NoError(t, service.evaluateAccount(context.Background(), 502))
		require.Zero(t, quota.resetCalls.Load())
		require.Nil(t, repo.stateForTest())
	})

	t.Run("选卡失败遇到并发resetting时不覆写状态与原卡指纹", func(t *testing.T) {
		service, repo, quota := newFixture()
		cycleHash := shortOpenAIAutoResetHash(openAIAutoResetCycleSeed(quota.usage))
		credit1Hash := shortOpenAIAutoResetHash("credit-other")
		quota.onQueryUsage = func() {
			repo.setExtraForTest(domain.OpenAIAutoResetCreditStateExtraKey, &domain.OpenAIAutoResetCreditState{
				Status:            domain.OpenAIAutoResetStatusResetting,
				TriggerWindow:     "5h",
				AvailableCount:    1,
				CheckedAt:         time.Now().UTC().Format(time.RFC3339),
				AttemptCycleHash:  cycleHash,
				AttemptCreditHash: credit1Hash,
			})
		}
		require.NoError(t, service.evaluateAccount(context.Background(), 502))
		require.Zero(t, quota.resetCalls.Load())
		state := repo.stateForTest()
		require.Equal(t, domain.OpenAIAutoResetStatusResetting, state.Status)
		require.Equal(t, credit1Hash, state.AttemptCreditHash)
	})

	t.Run("选卡失败遇到并发failed原卡指纹时不擦除指纹并继续拒绝切卡", func(t *testing.T) {
		service, repo, quota := newFixture()
		cycleHash := shortOpenAIAutoResetHash(openAIAutoResetCycleSeed(quota.usage))
		credit1Hash := shortOpenAIAutoResetHash("credit-other")
		quota.onQueryUsage = func() {
			repo.setExtraForTest(domain.OpenAIAutoResetCreditStateExtraKey, &domain.OpenAIAutoResetCreditState{
				Status:            domain.OpenAIAutoResetStatusFailed,
				TriggerWindow:     "5h",
				AvailableCount:    1,
				CheckedAt:         time.Now().UTC().Format(time.RFC3339),
				LastResultAt:      time.Now().UTC().Format(time.RFC3339),
				ErrorCode:         "OPENAI_AUTO_RESET_FAILED",
				AttemptCycleHash:  cycleHash,
				AttemptCreditHash: credit1Hash,
			})
		}
		require.Error(t, service.evaluateAccount(context.Background(), 502))
		state := repo.stateForTest()
		require.Equal(t, domain.OpenAIAutoResetStatusFailed, state.Status)
		require.Equal(t, cycleHash, state.AttemptCycleHash)
		require.Equal(t, credit1Hash, state.AttemptCreditHash)

		// 下一轮评估不得因指纹丢失而切到另一张卡 credit-1。
		quota.onQueryUsage = nil
		require.Error(t, service.evaluateAccount(context.Background(), 502))
		require.Zero(t, quota.resetCalls.Load())
	})

	t.Run("新周期瞬态详情缺失不污染AttemptCycleHash恢复后正常换卡", func(t *testing.T) {
		service, repo, quota := newFixture()
		oldCycleHash := shortOpenAIAutoResetHash("5h:1|7d:1")
		oldCreditHash := shortOpenAIAutoResetHash("credit-old")
		repo.setExtraForTest(domain.OpenAIAutoResetCreditStateExtraKey, &domain.OpenAIAutoResetCreditState{
			Status:            domain.OpenAIAutoResetStatusSuccess,
			TriggerWindow:     "5h",
			AvailableCount:    1,
			CheckedAt:         time.Now().UTC().Format(time.RFC3339),
			AttemptCycleHash:  oldCycleHash,
			AttemptCreditHash: oldCreditHash,
		})
		savedCandidates := quota.usage.autoResetCandidates
		quota.usage.autoResetCandidates = nil

		require.Error(t, service.evaluateAccount(context.Background(), 502))
		state := repo.stateForTest()
		require.Equal(t, domain.OpenAIAutoResetStatusFailed, state.Status)
		require.Equal(t, oldCycleHash, state.AttemptCycleHash, "不得将旧卡指纹绑定到新周期哈希")
		require.Equal(t, oldCreditHash, state.AttemptCreditHash)

		quota.usage.autoResetCandidates = savedCandidates
		require.NoError(t, service.evaluateAccount(context.Background(), 502))
		require.Equal(t, int32(1), quota.resetCalls.Load())
		require.Equal(t, domain.OpenAIAutoResetStatusSuccess, repo.stateForTest().Status)
	})
}

func TestOpenAIQuotaAutoResetService_DisablingFailedWindowDoesNotMarkFreshNoCredit(t *testing.T) {
	now := time.Now().UTC()
	expiresAt := now.Add(48 * time.Hour).Format(time.RFC3339)
	account := &domain.Account{
		ID: 503, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Status: domain.StatusActive, Schedulable: true,
		Extra: map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey:     true,
			domain.OpenAIAutoResetCredit5hDisabledExtraKey:  true,
			domain.OpenAIAutoResetCredit5hThresholdExtraKey: 1.0,
			domain.OpenAIAutoResetCredit7dThresholdExtraKey: 1.0,
			"codex_5h_used_percent":                         100.0,
			"codex_7d_used_percent":                         95.0,
			"codex_usage_updated_at":                        now.Format(time.RFC3339),
			"codex_5h_reset_at":                             now.Add(time.Hour).Format(time.RFC3339),
			"codex_7d_reset_at":                             now.Add(48 * time.Hour).Format(time.RFC3339),
			domain.OpenAIAutoResetCreditStateExtraKey: &domain.OpenAIAutoResetCreditState{
				Status:         domain.OpenAIAutoResetStatusFailed,
				TriggerWindow:  "5h",
				AvailableCount: 0,
				CheckedAt:      now.Add(-2 * time.Minute).Format(time.RFC3339),
				LastResultAt:   now.Add(-2 * time.Minute).Format(time.RFC3339),
				ErrorCode:      "RESET_CREDIT_QUERY_FAILED",
			},
		},
	}
	repo := &autoResetTestAccountRepo{account: account}
	quota := &autoResetTestQuota{usage: &openAIAutoResetUsage{
		FetchedAt: now.Unix(),
		RateLimit: &gatewayprotocol.OpenAIRateLimit{
			PrimaryWindow:   &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 100, LimitWindowSeconds: 5 * 60 * 60, ResetAfterSeconds: 3600, ResetAt: now.Add(time.Hour).Unix()},
			SecondaryWindow: &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 100, LimitWindowSeconds: 7 * 24 * 60 * 60, ResetAfterSeconds: 48 * 3600, ResetAt: now.Add(48 * time.Hour).Unix()},
		},
		RateLimitResetCredits: &gatewayprotocol.OpenAIRateLimitResetCredits{
			AvailableCount: 1,
			Credits:        []gatewayprotocol.OpenAIRateLimitResetCreditDetail{{ExpiresAt: expiresAt}},
		},
		autoResetCandidates: []openAIAutoResetCreditCandidate{{ID: "credit-7d", ExpiresAt: expiresAt}},
	}}
	idempotencyConfig := idempotency.DefaultIdempotencyConfig()
	idempotencyConfig.ObserveOnly = false
	service := NewOpenAIQuotaAutoResetService(repo, quota, autoResetTestRecoverer{},
		idempotency.NewIdempotencyCoordinator(testutil.NewInMemoryIdempotencyRepo(), idempotencyConfig), nil, nil, nil)

	// 5h 已关闭、7d 未满：不应将未确认无卡的 failed 伪造成新鲜 no_credit。
	require.NoError(t, service.evaluateAccount(context.Background(), 503))
	require.Zero(t, quota.queryCalls.Load())
	require.Equal(t, domain.OpenAIAutoResetStatusFailed, repo.stateForTest().Status)

	// 7d 达到 100% 后必须立即查询并兑换重置卡（消费前查询 1 次 + 消费后刷新 1 次）。
	repo.setExtraForTest("codex_7d_used_percent", 100.0)
	repo.setExtraForTest("codex_usage_updated_at", now.Format(time.RFC3339))
	require.NoError(t, service.evaluateAccount(context.Background(), 503))
	require.Equal(t, int32(2), quota.queryCalls.Load())
	require.Equal(t, int32(1), quota.resetCalls.Load())
	require.Equal(t, domain.OpenAIAutoResetStatusSuccess, repo.stateForTest().Status)
	require.Equal(t, "7d", repo.stateForTest().TriggerWindow)
}

func TestOpenAIQuotaAutoResetService_Only7dEndToEnd(t *testing.T) {
	now := time.Now().UTC()
	expiresAt := now.Add(48 * time.Hour).Format(time.RFC3339)
	account := &domain.Account{
		ID: 504, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Status: domain.StatusActive, Schedulable: true,
		Extra: map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey:     true,
			domain.OpenAIAutoResetCredit5hDisabledExtraKey:  true,
			domain.OpenAIAutoResetCredit5hThresholdExtraKey: 1.0,
			domain.OpenAIAutoResetCredit7dThresholdExtraKey: 1.0,
			"codex_5h_used_percent":                         100.0,
			"codex_7d_used_percent":                         50.0,
			"codex_usage_updated_at":                        now.Add(-time.Hour).Format(time.RFC3339),
			"codex_5h_reset_at":                             now.Add(time.Hour).Format(time.RFC3339),
			"codex_7d_reset_at":                             now.Add(48 * time.Hour).Format(time.RFC3339),
		},
	}
	repo := &autoResetTestAccountRepo{account: account}
	quota := &autoResetTestQuota{usage: &openAIAutoResetUsage{
		FetchedAt: now.Unix(),
		RateLimit: &gatewayprotocol.OpenAIRateLimit{
			PrimaryWindow:   &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 100, LimitWindowSeconds: 5 * 60 * 60, ResetAfterSeconds: 3600, ResetAt: now.Add(time.Hour).Unix()},
			SecondaryWindow: &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 50, LimitWindowSeconds: 7 * 24 * 60 * 60, ResetAfterSeconds: 48 * 3600, ResetAt: now.Add(48 * time.Hour).Unix()},
		},
		RateLimitResetCredits: &gatewayprotocol.OpenAIRateLimitResetCredits{
			AvailableCount: 1,
			Credits:        []gatewayprotocol.OpenAIRateLimitResetCreditDetail{{ExpiresAt: expiresAt}},
		},
		autoResetCandidates: []openAIAutoResetCreditCandidate{{ID: "credit-only-7d", ExpiresAt: expiresAt}},
	}}
	idempotencyConfig := idempotency.DefaultIdempotencyConfig()
	idempotencyConfig.ObserveOnly = false
	service := NewOpenAIQuotaAutoResetService(repo, quota, autoResetTestRecoverer{},
		idempotency.NewIdempotencyCoordinator(testutil.NewInMemoryIdempotencyRepo(), idempotencyConfig), nil, nil, nil)

	require.NoError(t, service.evaluateAccount(context.Background(), 504))
	require.Zero(t, quota.resetCalls.Load(), "仅选 7d 时 5h 满额不得用卡")
	require.Equal(t, domain.OpenAIAutoResetStatusAvailable, repo.stateForTest().Status)

	quota.usage.RateLimit.SecondaryWindow.UsedPercent = 100
	repo.setExtraForTest("codex_7d_used_percent", 100.0)
	require.NoError(t, service.evaluateAccount(context.Background(), 504))
	require.Equal(t, int32(1), quota.resetCalls.Load(), "7d 满额后即使 5h 已满也应兑换一张卡")
	require.Equal(t, domain.OpenAIAutoResetStatusSuccess, repo.stateForTest().Status)
	require.Equal(t, "7d", repo.stateForTest().TriggerWindow)
}

func TestOpenAIQuotaAutoResetService_Only5hEndToEnd(t *testing.T) {
	now := time.Now().UTC()
	expiresAt := now.Add(48 * time.Hour).Format(time.RFC3339)
	account := &domain.Account{
		ID: 505, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Status: domain.StatusActive, Schedulable: true,
		Extra: map[string]any{
			domain.OpenAIAutoResetCreditEnabledExtraKey:     true,
			domain.OpenAIAutoResetCredit7dDisabledExtraKey:  true,
			domain.OpenAIAutoResetCredit5hThresholdExtraKey: 1.0,
			domain.OpenAIAutoResetCredit7dThresholdExtraKey: 1.0,
			"codex_5h_used_percent":                         50.0,
			"codex_7d_used_percent":                         100.0,
			"codex_usage_updated_at":                        now.Add(-time.Hour).Format(time.RFC3339),
			"codex_5h_reset_at":                             now.Add(time.Hour).Format(time.RFC3339),
			"codex_7d_reset_at":                             now.Add(48 * time.Hour).Format(time.RFC3339),
		},
	}
	repo := &autoResetTestAccountRepo{account: account}
	quota := &autoResetTestQuota{usage: &openAIAutoResetUsage{
		FetchedAt: now.Unix(),
		RateLimit: &gatewayprotocol.OpenAIRateLimit{
			PrimaryWindow:   &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 50, LimitWindowSeconds: 5 * 60 * 60, ResetAfterSeconds: 3600, ResetAt: now.Add(time.Hour).Unix()},
			SecondaryWindow: &gatewayprotocol.OpenAIRateLimitWindow{UsedPercent: 100, LimitWindowSeconds: 7 * 24 * 60 * 60, ResetAfterSeconds: 48 * 3600, ResetAt: now.Add(48 * time.Hour).Unix()},
		},
		RateLimitResetCredits: &gatewayprotocol.OpenAIRateLimitResetCredits{
			AvailableCount: 1,
			Credits:        []gatewayprotocol.OpenAIRateLimitResetCreditDetail{{ExpiresAt: expiresAt}},
		},
		autoResetCandidates: []openAIAutoResetCreditCandidate{{ID: "credit-only-5h", ExpiresAt: expiresAt}},
	}}
	idempotencyConfig := idempotency.DefaultIdempotencyConfig()
	idempotencyConfig.ObserveOnly = false
	service := NewOpenAIQuotaAutoResetService(repo, quota, autoResetTestRecoverer{},
		idempotency.NewIdempotencyCoordinator(testutil.NewInMemoryIdempotencyRepo(), idempotencyConfig), nil, nil, nil)

	require.NoError(t, service.evaluateAccount(context.Background(), 505))
	require.Zero(t, quota.resetCalls.Load(), "仅选 5h 时 7d 满额不得用卡")
	require.Equal(t, domain.OpenAIAutoResetStatusAvailable, repo.stateForTest().Status)

	quota.usage.RateLimit.PrimaryWindow.UsedPercent = 100
	repo.setExtraForTest("codex_5h_used_percent", 100.0)
	require.NoError(t, service.evaluateAccount(context.Background(), 505))
	require.Equal(t, int32(1), quota.resetCalls.Load(), "5h 满额后即使 7d 已满也应兑换一张卡")
	require.Equal(t, domain.OpenAIAutoResetStatusSuccess, repo.stateForTest().Status)
	require.Equal(t, "5h", repo.stateForTest().TriggerWindow)
}

func TestOpenAIAutoResetNotifyIsBounded(t *testing.T) {
	svc := NewOpenAIQuotaAutoResetService(nil, nil, nil, nil, nil, nil, nil)
	defer svc.Stop()
	for id := int64(1); id < 20000; id++ {
		svc.Notify(id)
	}
	require.LessOrEqual(t, len(svc.notified), 4096)
	require.LessOrEqual(t, len(svc.queue), openAIAutoResetQueueCapacity)
	before := len(svc.queue)
	svc.Notify(1)
	require.Equal(t, before, len(svc.queue))
}
func BenchmarkSelectOpenAIAutoResetCandidate(b *testing.B) {
	candidates := make([]openAIAutoResetCreditCandidate, 1000)
	for i := range candidates {
		candidates[i] = openAIAutoResetCreditCandidate{ID: fmt.Sprint(i), ExpiresAt: time.Now().Add(time.Duration(i+1) * time.Hour).UTC().Format(time.RFC3339)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := selectOpenAIAutoResetCandidate(candidates, len(candidates), nil, "")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestAutoResetCreditRequiresExplicitBooleanOptIn(t *testing.T) {
	for _, enabled := range []any{nil, false, "true", "1", 1, float64(1), json.Number("1"), true} {
		svc, repo, quota := newResetThresholdTestFixture(t, nil, 1)
		quota.usage.autoResetCandidates = []openAIAutoResetCreditCandidate{{ID: "credit", ExpiresAt: time.Now().Add(time.Hour).Format(time.RFC3339)}}
		repo.setExtraForTest(domain.OpenAIAutoResetCreditEnabledExtraKey, enabled)
		require.NoError(t, svc.evaluateAccount(t.Context(), 501))
		if enabled == true {
			require.EqualValues(t, 1, quota.resetCalls.Load())
		} else {
			require.Zero(t, quota.resetCalls.Load(), "UI shows auto-reset off for %T(%v)", enabled, enabled)
		}
	}
}
