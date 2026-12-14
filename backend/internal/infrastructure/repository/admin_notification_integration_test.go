//go:build integration

package repository

import (
	"testing"
	"time"

	notify "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify"
	"github.com/stretchr/testify/require"
)

func TestAdminNotificationChannelsMonitorsAndRedis(t *testing.T) {
	ctx := t.Context()
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	store := &adminNotificationStore{db: tx, cache: testRedis(t)}
	insert := func(q string, args ...any) int64 {
		var id int64
		require.NoError(t, tx.QueryRowContext(ctx, q+" RETURNING id", args...).Scan(&id))
		return id
	}
	exec := func(q string, args ...any) { _, err := tx.ExecContext(ctx, q, args...); require.NoError(t, err) }
	channel := insert("INSERT INTO channels(name) VALUES ('notify test A')")
	other := insert("INSERT INTO channels(name,status) VALUES ('notify test B','disabled')")
	group := insert("INSERT INTO groups(name) VALUES ('notify test group')")
	exec("INSERT INTO channel_groups(channel_id,group_id) VALUES ($1,$2)", channel, group)
	account := insert("INSERT INTO accounts(name,type,platform) VALUES ('notify test','apikey','openai')")
	unassigned := insert("INSERT INTO accounts(name,type,platform) VALUES ('notify test solo','apikey','openai')")
	exec("INSERT INTO account_groups(account_id,group_id) VALUES ($1,$2)", account, group)
	const monitor = `INSERT INTO channel_monitors(name,provider,endpoint,api_key_encrypted,primary_model,extra_models,interval_seconds,created_by,monitor_mode,group_id,channel_id)
        VALUES ('monitor','openai','','','alpha','["beta"]',60,1,'passive',$1,$2)`
	mid := insert(monitor, group, nil)
	direct := insert(monitor, nil, channel)
	_ = insert(monitor, nil, other)
	now := time.Now()
	exec(`INSERT INTO channel_monitor_histories(monitor_id,model,status,checked_at,message) VALUES
        ($1,'alpha','failed',$2,'upstream HTTP 402: insufficient balance'),
        ($1,'alpha','operational',$2::timestamptz - interval '1 second',''),
        ($1,'beta','operational',$2::timestamptz - interval '1 day',''),
        ($3,'alpha','operational',$2,'')`, mid, now, direct)
	ids := []int64{channel}
	channels, err := store.Channels(ctx, ids)
	require.NoError(t, err)
	require.Equal(t, []notify.Channel{{ID: channel, Name: "notify test A", Active: true}}, channels)
	all, err := store.Channels(ctx, nil)
	require.NoError(t, err)
	require.Contains(t, all, notify.Channel{ID: other, Name: "notify test B"})
	models, err := store.Monitors(ctx, ids, now)
	require.NoError(t, err)
	require.Len(t, models, 4)
	require.Equal(t, "notify test A", models[0].Channel)
	require.Equal(t, "failed", models[0].Status)
	require.Contains(t, models[0].Failure, "402")
	require.Equal(t, "unknown", models[1].Status)
	require.Equal(t, "operational", models[2].Status)
	exec("UPDATE channel_monitors SET enabled=false WHERE id=$1", mid)
	models, err = store.Monitors(ctx, ids, now)
	require.NoError(t, err)
	require.Len(t, models, 2)

	at := now.Unix()
	require.NoError(t, store.RecordDebts(ctx, map[int64]int64{account: at, unassigned: at - 1}))
	require.NoError(t, store.RecordDebts(ctx, map[int64]int64{account: at - 100}))
	debts, err := store.Debts(ctx, ids, at-60)
	require.NoError(t, err)
	require.Equal(t, []notify.Debt{{AccountID: account, Seen: at, Channels: "notify test A"}}, debts)
	debts, err = store.Debts(ctx, nil, at-60)
	require.NoError(t, err)
	require.Len(t, debts, 2)
	require.Empty(t, debts[1].Channels)
	debts, err = store.Debts(ctx, nil, at+1)
	require.NoError(t, err)
	require.Empty(t, debts)

	state := notify.State{ReportSlot: at, Status: map[string]string{"m1": "failed"}}
	require.NoError(t, store.SaveState(ctx, notify.Bark, state))
	loaded, err := store.LoadState(ctx, notify.Bark)
	require.NoError(t, err)
	require.Equal(t, state, loaded)
	empty, err := store.LoadState(ctx, notify.Email)
	require.NoError(t, err)
	require.Zero(t, empty)
}
