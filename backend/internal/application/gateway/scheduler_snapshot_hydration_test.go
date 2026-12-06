//go:build unit

package gateway

import (
	"context"
	"errors"
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

type snapshotHydrationCache struct {
	snapshot []*domain.Account
	accounts map[int64]*domain.Account
}

func (c *snapshotHydrationCache) GetSnapshot(ctx context.Context, bucket domain.SchedulerBucket) ([]*domain.Account, bool, error) {
	return c.snapshot, true, nil
}

func (c *snapshotHydrationCache) CaptureBucketWriteToken(ctx context.Context, bucket domain.SchedulerBucket) (domain.SchedulerBucketWriteToken, error) {
	return domain.SchedulerBucketWriteToken{Bucket: bucket, Epoch: 1}, nil
}

func (c *snapshotHydrationCache) SetSnapshot(ctx context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accounts []domain.Account) error {
	return nil
}

func (c *snapshotHydrationCache) RetireBucket(ctx context.Context, bucket domain.SchedulerBucket) error {
	return nil
}

func (c *snapshotHydrationCache) ReopenBucket(ctx context.Context, bucket domain.SchedulerBucket) (domain.SchedulerBucketWriteToken, error) {
	return domain.SchedulerBucketWriteToken{Bucket: bucket, Epoch: 1}, nil
}

func (c *snapshotHydrationCache) TryAcquireGroupLifecycleLease(context.Context, int64, time.Duration) (domain.SchedulerGroupLifecycleLease, bool, error) {
	return domain.SchedulerGroupLifecycleLease{}, false, nil
}

func (c *snapshotHydrationCache) ReleaseGroupLifecycleLease(context.Context, domain.SchedulerGroupLifecycleLease) error {
	return nil
}

func (c *snapshotHydrationCache) GetAccount(ctx context.Context, accountID int64) (*domain.Account, error) {
	if c.accounts == nil {
		return nil, nil
	}
	return c.accounts[accountID], nil
}

func (c *snapshotHydrationCache) SetAccount(ctx context.Context, account *domain.Account) error {
	return nil
}

func (c *snapshotHydrationCache) DeleteAccount(ctx context.Context, accountID int64) error {
	return nil
}

func (c *snapshotHydrationCache) UpdateLastUsed(ctx context.Context, updates map[int64]time.Time) error {
	return nil
}

func (c *snapshotHydrationCache) TryLockBucket(ctx context.Context, bucket domain.SchedulerBucket, ttl time.Duration) (bool, error) {
	return true, nil
}

func (c *snapshotHydrationCache) UnlockBucket(ctx context.Context, bucket domain.SchedulerBucket) error {
	return nil
}

func (c *snapshotHydrationCache) ListBuckets(ctx context.Context) ([]domain.SchedulerBucket, error) {
	return nil, nil
}

func (c *snapshotHydrationCache) GetOutboxWatermark(ctx context.Context) (int64, error) {
	return 0, nil
}

func (c *snapshotHydrationCache) SetOutboxWatermark(ctx context.Context, id int64) error {
	return nil
}

func TestOpenAISelectAccountWithLoadAwareness_HydratesSelectedAccountFromSchedulerSnapshot(t *testing.T) {
	cache := &snapshotHydrationCache{
		snapshot: []*domain.Account{
			{
				ID:          1,
				Platform:    domain.PlatformOpenAI,
				Type:        domain.AccountTypeAPIKey,
				Status:      domain.StatusActive,
				Schedulable: true,
				Concurrency: 1,
				Priority:    1,
				Credentials: map[string]any{
					"model_mapping": map[string]any{
						"gpt-4": "gpt-4",
					},
				},
			},
		},
		accounts: map[int64]*domain.Account{
			1: {
				ID:          1,
				Platform:    domain.PlatformOpenAI,
				Type:        domain.AccountTypeAPIKey,
				Status:      domain.StatusActive,
				Schedulable: true,
				Concurrency: 1,
				Priority:    1,
				Credentials: map[string]any{
					"api_key":       "sk-live",
					"model_mapping": map[string]any{"gpt-4": "gpt-4"},
				},
			},
		},
	}

	schedulerSnapshot := appscheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	groupID := int64(2)
	svc := &OpenAIGatewayService{
		schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](schedulerSnapshot),
		cache:             &stubGatewayCache{},
	}

	selection, err := svc.SelectAccountWithLoadAwareness(context.Background(), &groupID, "", "gpt-4", nil)
	if err != nil {
		t.Fatalf("SelectAccountWithLoadAwareness error: %v", err)
	}
	if selection == nil || selection.Account == nil {
		t.Fatalf("expected selected account")
	}
	if got := selection.Account.GetOpenAIApiKey(); got != "sk-live" {
		t.Fatalf("expected hydrated api key, got %q", got)
	}
}

func TestOpenAINewAcquiredSelectionResult_ReleasesSlotWhenHydrationFails(t *testing.T) {
	cache := &snapshotHydrationCache{
		accounts: map[int64]*domain.Account{},
	}
	schedulerSnapshot := appscheduler.NewSchedulerSnapshotService(cache, nil, stubOpenAIAccountRepo{}, nil, nil)
	svc := &OpenAIGatewayService{
		schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](schedulerSnapshot),
	}
	releaseCalls := 0

	selection, err := svc.newAcquiredSelectionResult(context.Background(), nil, &domain.Account{ID: 1001}, func() {
		releaseCalls++
	})

	if err == nil {
		t.Fatalf("expected hydration error")
	}
	if selection != nil {
		t.Fatalf("expected nil selection on hydration error")
	}
	if releaseCalls != 1 {
		t.Fatalf("expected release to be called once, got %d", releaseCalls)
	}
}

func TestSimpleModeGroupIsolationReleasesSlotAfterMembershipChanges(t *testing.T) {
	groupID := int64(10)
	cachedCandidate := &domain.Account{ID: 1, GroupIDs: []int64{groupID}}
	cache := &snapshotHydrationCache{
		accounts: map[int64]*domain.Account{1: {ID: 1, GroupIDs: []int64{20}}},
	}
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.SimpleMode.GroupIsolation = true
	snapshot := appscheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, cfg)
	gateway := &GatewayService{cfg: cfg, schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](snapshot)}
	openAI := &OpenAIGatewayService{cfg: cfg, schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](snapshot)}
	ctx := context.Background()
	released := 0
	release := func() { released++ }

	selection, err := gateway.newSelectionResult(ctx, &groupID, cachedCandidate, true, release, nil)
	if selection != nil || !errors.Is(err, domain.ErrNoAvailableAccounts) {
		t.Fatalf("gateway returned selection=%v, err=%v after membership changed", selection, err)
	}
	selection, err = openAI.newAcquiredSelectionResult(ctx, &groupID, cachedCandidate, release)
	if selection != nil || !errors.Is(err, domain.ErrNoAvailableAccounts) {
		t.Fatalf("openai returned selection=%v, err=%v after membership changed", selection, err)
	}
	if released != 2 {
		t.Fatalf("released %d of 2 acquired slots", released)
	}
}

func TestGatewaySelectAccountWithLoadAwareness_HydratesSelectedAccountFromSchedulerSnapshot(t *testing.T) {
	cache := &snapshotHydrationCache{
		snapshot: []*domain.Account{
			{
				ID:          9,
				Platform:    domain.PlatformAnthropic,
				Type:        domain.AccountTypeAPIKey,
				Status:      domain.StatusActive,
				Schedulable: true,
				Concurrency: 1,
				Priority:    1,
			},
		},
		accounts: map[int64]*domain.Account{
			9: {
				ID:          9,
				Platform:    domain.PlatformAnthropic,
				Type:        domain.AccountTypeAPIKey,
				Status:      domain.StatusActive,
				Schedulable: true,
				Concurrency: 1,
				Priority:    1,
				Credentials: map[string]any{
					"api_key": "anthropic-live-key",
				},
			},
		},
	}

	schedulerSnapshot := appscheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	svc := &GatewayService{
		schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](schedulerSnapshot),
		cache:             &mockGatewayCacheForPlatform{},
		cfg:               testConfig(),
	}

	result, err := svc.SelectAccountWithLoadAwareness(context.Background(), nil, "", "claude-3-5-sonnet-20241022", nil, "", 0)
	if err != nil {
		t.Fatalf("SelectAccountWithLoadAwareness error: %v", err)
	}
	if result == nil || result.Account == nil {
		t.Fatalf("expected selected account")
	}
	if got := result.Account.GetCredential("api_key"); got != "anthropic-live-key" {
		t.Fatalf("expected hydrated api key, got %q", got)
	}
}

func TestGatewaySelectAccountWithLoadAwareness_SkipsAntigravityGeminiFamilyRateLimitedSnapshot(t *testing.T) {
	resetAt := time.Now().Add(10 * time.Minute).Format(time.RFC3339)
	cache := &snapshotHydrationCache{
		snapshot: []*domain.Account{
			{
				ID:          1,
				Platform:    domain.PlatformAntigravity,
				Type:        domain.AccountTypeOAuth,
				Status:      domain.StatusActive,
				Schedulable: true,
				Concurrency: 1,
				Priority:    1,
				AccountGroups: []domain.AccountGroup{
					{AccountID: 1, GroupID: 22},
				},
				GroupIDs: []int64{22},
				Extra: map[string]any{
					"mixed_scheduling": true,
					domain.ModelRateLimitsKey: map[string]any{
						domain.AntigravityGeminiModelRateLimitKey: map[string]any{
							"rate_limit_reset_at": resetAt,
						},
					},
				},
			},
			{
				ID:          2,
				Platform:    domain.PlatformAntigravity,
				Type:        domain.AccountTypeOAuth,
				Status:      domain.StatusActive,
				Schedulable: true,
				Concurrency: 1,
				Priority:    2,
				AccountGroups: []domain.AccountGroup{
					{AccountID: 2, GroupID: 22},
				},
				GroupIDs: []int64{22},
				Extra: map[string]any{
					"mixed_scheduling": true,
				},
			},
		},
		accounts: map[int64]*domain.Account{
			1: {ID: 1, Platform: domain.PlatformAntigravity, Type: domain.AccountTypeOAuth},
			2: {ID: 2, Platform: domain.PlatformAntigravity, Type: domain.AccountTypeOAuth},
		},
	}
	groupID := int64(22)
	svc := &GatewayService{
		schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](appscheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, nil)),
		groupRepo: &mockGroupRepoForGateway{
			groups: map[int64]*domain.Group{
				groupID: {
					ID:       groupID,
					Platform: domain.PlatformGemini,
					Status:   domain.StatusActive,
					Hydrated: true,
				},
			},
		},
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(&mockConcurrencyCache{})),
		cfg: &config.Config{
			Gateway: config.GatewayConfig{
				Scheduling: config.GatewaySchedulingConfig{
					LoadBatchEnabled:         true,
					StickySessionMaxWaiting:  3,
					StickySessionWaitTimeout: time.Second,
					FallbackWaitTimeout:      time.Second,
					FallbackMaxWaiting:       10,
				},
			},
		},
	}

	result, err := svc.SelectAccountWithLoadAwareness(context.Background(), &groupID, "", "gemini-3-flash-preview", nil, "", 0)
	if err != nil {
		t.Fatalf("SelectAccountWithLoadAwareness error: %v", err)
	}
	if result == nil || result.Account == nil {
		t.Fatalf("expected selected account")
	}
	if result.Account.ID != 2 {
		t.Fatalf("expected scheduler to skip Gemini-family limited antigravity account 1, got %d", result.Account.ID)
	}
}
