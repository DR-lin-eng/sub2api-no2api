//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestRateProfileConsistencyAndReplay(t *testing.T) {
	ctx := t.Context()
	db := integrationDB
	client := integrationEntClient
	id := time.Now().UnixNano()
	group := func(name string) int64 {
		g := mustCreateGroup(t, client, &domain.Group{Name: fmt.Sprintf("rate-%s-%d", name, id), RateMultiplier: 1})
		t.Cleanup(func() { _, err := db.Exec("DELETE FROM groups WHERE id=$1", g.ID); require.NoError(t, err) })
		return g.ID
	}
	g, other := group("primary"), group("secondary")
	create := func(index int) *domain.User {
		u := mustCreateUser(t, client, &domain.User{Email: fmt.Sprintf("rate-%d-%d@example.org", id, index), Concurrency: 5})
		t.Cleanup(func() { _, err := db.Exec("DELETE FROM users WHERE id=$1", u.ID); require.NoError(t, err) })
		return u
	}
	u, v, w := create(1), create(2), create(3)
	users, ok := NewUserRepository(client, db).(*userRepository)
	require.True(t, ok)
	rates := NewUserGroupRateRepository(db)
	zero, fortyTwo := 0, 42
	require.NoError(t, rates.SyncGroupRPMOverrides(ctx, g, []domain.GroupRPMOverrideInput{{UserID: u.ID, RPMOverride: &zero}, {UserID: v.ID, RPMOverride: &fortyTwo}}))
	require.NoError(t, rates.SyncGroupRateMultipliers(ctx, g, []domain.GroupRateMultiplierInput{{UserID: u.ID, RateMultiplier: 2}, {UserID: w.ID, RateMultiplier: 3}}))
	rate := 4.
	require.NoError(t, rates.SyncUserGroupRates(ctx, u.ID, map[int64]*float64{other: &rate}))
	for range 2 {
		require.NoError(t, rates.SyncGroupRateMultipliers(ctx, g, nil))
		rows, err := rates.GetByGroupID(ctx, g)
		require.NoError(t, err)
		require.Len(t, rows, 2)
		for _, entry := range rows {
			require.Nil(t, entry.RateMultiplier)
			require.Equal(t, map[int64]int{u.ID: 0, v.ID: 42}[entry.UserID], *entry.RPMOverride)
		}
		unaffected, err := rates.GetByUserAndGroup(ctx, u.ID, other)
		require.NoError(t, err)
		require.Equal(t, 4., *unaffected)
	}
	stale, err := users.GetByID(ctx, u.ID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "UPDATE users SET concurrency=8 WHERE id=$1", u.ID)
	require.NoError(t, err)
	stale.Username = "new-name"
	save := func(target int64) error {
		return users.WithUserProfileIdentityTx(ctx, func(tx context.Context) error {
			if err := users.Update(tx, stale, domain.UserUpdateFields{Username: true}); err != nil {
				return err
			}
			return rates.SyncUserGroupRates(tx, u.ID, map[int64]*float64{other: nil, target: &rate})
		})
	}
	require.Error(t, save(-1))
	got, err := users.GetByID(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, u.Username, got.Username)
	unchanged, err := rates.GetByUserAndGroup(ctx, u.ID, other)
	require.NoError(t, err)
	require.Equal(t, 4., *unchanged)
	require.NoError(t, save(g))
	got, err = users.GetByID(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, "new-name", got.Username)
	require.Equal(t, 8, got.Concurrency)
	removed, err := rates.GetByUserAndGroup(ctx, u.ID, other)
	require.NoError(t, err)
	require.Nil(t, removed)

	keys := NewAPIKeyRepository(client, db)
	key := &domain.APIKey{UserID: u.ID, GroupID: &g, Key: fmt.Sprintf("test-rate-%d", id), Name: "pricing", Status: domain.StatusActive}
	key.GroupBindings = []domain.APIKeyRuntimeGroupBinding{
		{APIKeyGroupBinding: domain.APIKeyGroupBinding{GroupID: g}},
		{APIKeyGroupBinding: domain.APIKeyGroupBinding{GroupID: other}},
	}
	require.NoError(t, keys.Create(ctx, key))
	t.Cleanup(func() { _, err := db.Exec("DELETE FROM api_keys WHERE id=$1", key.ID); require.NoError(t, err) })
	cache := NewAPIKeyCache(integrationRedis)
	cfg := &config.Config{}
	cfg.APIKeyAuth.L1TTLSeconds = 90
	cfg.APIKeyAuth.L2TTLSeconds = 90
	cfg.APIKeyAuth.L1Size = 256
	peerRates := NewUserGroupRateRepository(db)
	writer := identity.NewAPIKeyService(keys, users, NewGroupRepository(client, db), nil, rates, cache, cfg)
	peer := identity.NewAPIKeyService(keys, users, NewGroupRepository(client, db), nil, peerRates, cache, cfg)
	peer.StartAuthCacheInvalidationSubscriber(ctx)
	defer peer.StopAuthCacheInvalidationSubscriber()
	require.Eventually(t, func() bool { return peer.AuthCacheInvalidationSubscriberHealth().Connected }, 3*time.Second, time.Millisecond*5)
	first, err := peer.GetByKey(ctx, key.Key)
	require.NoError(t, err)
	lookup := billing.NewUserGroupRateResolver(peerRates, nil, time.Minute, nil, "")
	require.Equal(t, 4., billing.RateForKey(ctx, first, u.ID, g, 1, nil))
	require.Equal(t, 4., lookup.Resolve(ctx, u.ID, g, 1))
	update := func(next float64, notify func()) {
		t.Helper()
		require.NoError(t, rates.SyncUserGroupRates(ctx, u.ID, map[int64]*float64{g: &next}))
		start := time.Now()
		notify()
		require.Eventually(t, func() bool {
			latest, err := peer.GetByKey(ctx, key.Key)
			return err == nil && billing.RateForKey(ctx, latest, u.ID, g, 1, nil) == next && lookup.Resolve(ctx, u.ID, g, 1) == next
		}, 10*time.Second, 5*time.Millisecond)
		t.Logf("new rate %v visible on peer after %v", next, time.Since(start))
		require.Equal(t, 4., billing.RateForKey(ctx, first, u.ID, g, 1, lookup.Resolve))
	}
	update(2, func() { writer.PublishUserRateChange(ctx); writer.InvalidateAuthCacheByUserID(ctx, u.ID) })
	// Remove earlier deliveries so only the missed change can make the
	// peer observe the last version. Scope the cleanup to this fixture.
	_, err = db.ExecContext(ctx, "DELETE FROM auth_cache_invalidation_outbox WHERE cache_key=encode(sha256(convert_to($1::text,'UTF8')),'hex')", key.Key)
	require.NoError(t, err)
	worker := identity.NewAuthCacheInvalidationWorker(NewAuthCacheInvalidationOutboxRepository(db), cache, writer)
	defer worker.Stop()
	update(3, worker.Start)
	require.Equal(t, 1., billing.RateForKey(ctx, first, u.ID, other, 0, nil))
	// No application notification: a real secondary binding must refresh
	// through the durable database event alone, including media-only edits.
	_, err = db.ExecContext(ctx, "UPDATE groups SET rate_multiplier=1.5 WHERE id=$1", other)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		latest, err := peer.GetByKey(ctx, key.Key)
		return err == nil && billing.RateForKey(ctx, latest, u.ID, other, 0, nil) == 1.5
	}, 10*time.Second, 10*time.Millisecond)
	_, err = db.ExecContext(ctx, "UPDATE groups SET image_rate_independent=true, image_rate_multiplier=2.25, video_rate_independent=true, video_rate_multiplier=3.5 WHERE id=$1", other)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		latest, err := peer.GetByKey(ctx, key.Key)
		if err != nil || len(latest.GroupBindings) != 2 {
			return false
		}
		media := latest.GroupBindings[1].Group
		return media != nil && media.ImageRateIndependent && media.ImageRateMultiplier == 2.25 && media.VideoRateIndependent && media.VideoRateMultiplier == 3.5
	}, 10*time.Second, 10*time.Millisecond)
	require.Equal(t, 1., billing.RateForKey(ctx, first, u.ID, other, 0, nil))
}
