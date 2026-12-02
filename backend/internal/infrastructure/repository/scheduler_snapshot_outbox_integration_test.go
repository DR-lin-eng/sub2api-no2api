//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestSchedulerSnapshotOutboxReplay(t *testing.T) {
	ctx := context.Background()
	rdb := testRedis(t)
	client := testEntClient(t)

	_, _ = integrationDB.ExecContext(ctx, "TRUNCATE scheduler_outbox")

	accountRepo := newAccountRepositoryWithSQL(client, integrationDB, nil)
	outboxRepo := NewSchedulerOutboxRepository(integrationDB)
	cache := NewSchedulerCache(rdb)

	cfg := &config.Config{
		RunMode: config.RunModeStandard,
		Gateway: config.GatewayConfig{
			Scheduling: config.GatewaySchedulingConfig{
				OutboxPollIntervalSeconds:  1,
				FullRebuildIntervalSeconds: 0,
				DbFallbackEnabled:          true,
			},
		},
	}

	account := &service.Account{
		Name:        "outbox-replay-" + time.Now().Format("150405.000000"),
		Platform:    service.PlatformOpenAI,
		Type:        service.AccountTypeAPIKey,
		Status:      service.StatusActive,
		Schedulable: true,
		Concurrency: 3,
		Priority:    1,
		Credentials: map[string]any{},
		Extra:       map[string]any{},
	}
	require.NoError(t, accountRepo.Create(ctx, account))
	require.NoError(t, cache.SetAccount(ctx, account))

	svc := service.NewSchedulerSnapshotService(cache, outboxRepo, accountRepo, nil, cfg)
	svc.Start()
	t.Cleanup(svc.Stop)

	require.NoError(t, accountRepo.UpdateLastUsed(ctx, account.ID))
	updated, err := accountRepo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	require.NotNil(t, updated.LastUsedAt)
	expectedUnix := updated.LastUsedAt.Unix()

	require.Eventually(t, func() bool {
		cached, err := cache.GetAccount(ctx, account.ID)
		if err != nil || cached == nil || cached.LastUsedAt == nil {
			return false
		}
		return cached.LastUsedAt.Unix() == expectedUnix
	}, 5*time.Second, 100*time.Millisecond)
}

func TestSimpleModeGroupIsolationRefreshesPoolsWhenAccountIsUnbound(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	group := mustCreateGroup(t, client, &service.Group{Name: "isolated-outbox-pool", Platform: service.PlatformOpenAI})
	account := mustCreateAccount(t, client, &service.Account{Name: "isolated-outbox-account", Platform: service.PlatformOpenAI})
	groupPeer := mustCreateAccount(t, client, &service.Account{Name: "isolated-outbox-group-peer", Platform: service.PlatformOpenAI})
	ungroupedPeer := mustCreateAccount(t, client, &service.Account{Name: "isolated-outbox-ungrouped-peer", Platform: service.PlatformOpenAI})
	accountRepo := newAccountRepositoryWithSQL(client, integrationDB, nil)
	groupRepo := newGroupRepositoryWithSQL(client, integrationDB)
	t.Cleanup(func() {
		for _, fixture := range []*service.Account{account, groupPeer, ungroupedPeer} {
			require.NoError(t, accountRepo.Delete(ctx, fixture.ID))
		}
		require.NoError(t, groupRepo.Delete(ctx, group.ID))
	})
	require.NoError(t, accountRepo.BindGroups(ctx, account.ID, []int64{group.ID}))
	require.NoError(t, accountRepo.BindGroups(ctx, groupPeer.ID, []int64{group.ID}))

	outboxRepo := NewSchedulerOutboxRepository(integrationDB)
	watermark, err := outboxRepo.MaxID(ctx)
	require.NoError(t, err)
	cache := NewSchedulerCache(testRedis(t))
	require.NoError(t, cache.SetOutboxWatermark(ctx, watermark))
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.SimpleMode.GroupIsolation = true
	cfg.Gateway.Scheduling.OutboxPollIntervalSeconds = 1
	cfg.Gateway.Scheduling.DbFallbackEnabled = true
	// With no group catalog, the startup rebuild cannot replace the warmed buckets.
	svc := service.NewSchedulerSnapshotService(cache, outboxRepo, accountRepo, nil, cfg)

	groupBucket := service.SchedulerBucket{GroupID: group.ID, Platform: service.PlatformOpenAI, Mode: service.SchedulerModeSingle}
	ungroupedBucket := service.SchedulerBucket{Platform: service.PlatformOpenAI, Mode: service.SchedulerModeSingle}
	containsAccount := func(bucket service.SchedulerBucket) (contains, hit bool) {
		accounts, hit, err := cache.GetSnapshot(ctx, bucket)
		require.NoError(t, err)
		for _, cached := range accounts {
			if cached.ID == account.ID {
				return true, hit
			}
		}
		return false, hit
	}

	for _, groupID := range []*int64{&group.ID, nil} {
		_, _, err := svc.ListSchedulableAccounts(ctx, groupID, service.PlatformOpenAI, false)
		require.NoError(t, err)
	}
	contains, hit := containsAccount(groupBucket)
	require.True(t, hit && contains)
	contains, hit = containsAccount(ungroupedBucket)
	require.True(t, hit && !contains)

	require.NoError(t, accountRepo.BindGroups(ctx, account.ID, nil))
	newWatermark, err := outboxRepo.MaxID(ctx)
	require.NoError(t, err)
	require.Greater(t, newWatermark, watermark)

	svc.Start()
	t.Cleanup(svc.Stop)
	require.Eventually(t, func() bool {
		current, err := cache.GetOutboxWatermark(ctx)
		return err == nil && current >= newWatermark
	}, 8*time.Second, 100*time.Millisecond)
	contains, hit = containsAccount(groupBucket)
	require.True(t, hit && !contains)
	contains, hit = containsAccount(ungroupedBucket)
	require.True(t, hit && contains)
}
