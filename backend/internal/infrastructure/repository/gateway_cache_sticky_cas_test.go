package repository

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestGatewayCache_CompareAndSetSessionAccountID(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := &gatewayCache{rdb: client}
	ctx := context.Background()

	// 1. Unbound session -> binds atomically.
	ok, err := cache.CompareAndSetSessionAccountID(ctx, 7, "sess-1", 101, nil, time.Hour)
	require.NoError(t, err)
	require.True(t, ok)
	got, err := cache.GetSessionAccountID(ctx, 7, "sess-1")
	require.NoError(t, err)
	require.Equal(t, int64(101), got)

	// 2. Same account -> refreshes TTL.
	server.FastForward(30 * time.Minute)
	ok, err = cache.CompareAndSetSessionAccountID(ctx, 7, "sess-1", 101, nil, time.Hour)
	require.NoError(t, err)
	require.True(t, ok)
	require.Greater(t, server.TTL(buildSessionKey(7, "sess-1")), 55*time.Minute)

	// 3. Failed-over account still bound -> atomically rebinds to new account.
	ok, err = cache.CompareAndSetSessionAccountID(ctx, 7, "sess-1", 202, []int64{101}, time.Hour)
	require.NoError(t, err)
	require.True(t, ok)
	got, err = cache.GetSessionAccountID(ctx, 7, "sess-1")
	require.NoError(t, err)
	require.Equal(t, int64(202), got)

	// 4. Concurrent request rebound session to healthy account 303 -> stale caller with
	// target=101 or failed=[101] must NOT overwrite 303.
	require.NoError(t, cache.SetSessionAccountID(ctx, 7, "sess-1", 303, time.Hour))
	ok, err = cache.CompareAndSetSessionAccountID(ctx, 7, "sess-1", 101, nil, time.Hour)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = cache.CompareAndSetSessionAccountID(ctx, 7, "sess-1", 202, []int64{101}, time.Hour)
	require.NoError(t, err)
	require.False(t, ok)
	got, err = cache.GetSessionAccountID(ctx, 7, "sess-1")
	require.NoError(t, err)
	require.Equal(t, int64(303), got)
}

func TestGatewayCache_DeleteSessionAccountIDIfBound(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := &gatewayCache{rdb: client}
	ctx := context.Background()

	require.NoError(t, cache.SetSessionAccountID(ctx, 7, "sess", 202, time.Hour))
	deleted, err := cache.DeleteSessionAccountIDIfBound(ctx, 7, "sess", 101)
	require.NoError(t, err)
	require.False(t, deleted, "rebound session must be kept")
	got, err := cache.GetSessionAccountID(ctx, 7, "sess")
	require.NoError(t, err)
	require.Equal(t, int64(202), got)

	deleted, err = cache.DeleteSessionAccountIDIfBound(ctx, 7, "sess", 202)
	require.NoError(t, err)
	require.True(t, deleted)
	_, err = cache.GetSessionAccountID(ctx, 7, "sess")
	require.Error(t, err)

	deleted, err = cache.DeleteSessionAccountIDIfBound(ctx, 7, "missing", 202)
	require.NoError(t, err)
	require.False(t, deleted)
}

func TestGatewayStickyReservationRollback(t *testing.T) {
	a, b := taskRedisClients(t)
	c, d := &gatewayCache{rdb: a}, &gatewayCache{rdb: b}
	ctx := t.Context()
	session := "sync-reservation-" + time.Now().UTC().Format(time.RFC3339Nano)
	const id int64 = 9007199254740993
	const group int64 = 7
	const ttl = 30 * time.Minute
	held, err := c.ReserveSessionAccountID(ctx, group, session, id, ttl)
	require.NoError(t, err)
	require.True(t, held)
	held, err = d.ReserveSessionAccountID(ctx, group, session, id+1, ttl)
	require.NoError(t, err)
	require.False(t, held)
	require.NoError(t, c.ReleaseReservedSessionAccountID(ctx, group, session, id, ttl))
	require.False(t, a.Exists(ctx, buildSessionKey(group, session)).Val() > 0)
	for _, other := range []int64{id, id + 1} {
		held, err = c.ReserveSessionAccountID(ctx, group, session, id, ttl)
		require.NoError(t, err)
		require.True(t, held)
		ok, err := d.CompareAndSetSessionAccountID(ctx, group, session, other, []int64{id}, time.Hour)
		require.NoError(t, err)
		require.True(t, ok)
		require.NoError(t, c.ReleaseReservedSessionAccountID(ctx, group, session, id, ttl))
		got, err := c.GetSessionAccountID(ctx, group, session)
		require.NoError(t, err)
		require.Equal(t, other, got)
		require.NoError(t, c.DeleteSessionAccountID(ctx, group, session))
	}
}
