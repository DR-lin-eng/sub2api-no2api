package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	notify "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify"
	notifyapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/adminnotify/usecase"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pgsql"
	"github.com/redis/go-redis/v9"
)

const (
	adminDebtKey      = "notify:admin:balance:v1"
	adminStatePrefix  = "notify:admin:state:v1:"
	maxBillingSignals = 4096
)

type adminNotificationStore struct {
	db interface {
		QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	}
	cache *redis.Client
}

func NewAdminNotificationStore(db *sql.DB, cache *redis.Client) notifyapp.Store {
	return &adminNotificationStore{db: db, cache: cache}
}

func (r *adminNotificationStore) Channels(ctx context.Context, ids []int64) ([]notify.Channel, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,name,status='active' FROM channels
        WHERE $1 OR id=ANY($2::bigint[]) ORDER BY id`, len(ids) == 0, pgsql.Array(ids))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []notify.Channel{}
	for rows.Next() {
		var item notify.Channel
		if err := rows.Scan(&item.ID, &item.Name, &item.Active); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// Look up only currently configured models through the (monitor_id, model, checked_at)
// index. A stale check is unknown, including when monitoring was suspended.
func (r *adminNotificationStore) Monitors(ctx context.Context, ids []int64, now time.Time) ([]notify.Monitor, error) {
	rows, err := r.db.QueryContext(ctx, `
        SELECT m.id,m.name,coalesce(c.name,''),models.model,coalesce(h.status,'unknown'),h.checked_at,
               CASE WHEN h.status IN ('failed','error') THEN h.message ELSE '' END
        FROM channel_monitors m
        LEFT JOIN channel_groups cg ON cg.group_id=m.group_id
        LEFT JOIN channels c ON c.id=coalesce(m.channel_id,cg.channel_id)
        CROSS JOIN LATERAL jsonb_array_elements_text(jsonb_build_array(m.primary_model)||m.extra_models)
            WITH ORDINALITY AS models(model,ord)
        LEFT JOIN LATERAL (
            SELECT status,checked_at,message FROM channel_monitor_histories
            WHERE monitor_id=m.id AND model=models.model
              AND checked_at >= $3::timestamptz - (2*(m.interval_seconds + m.jitter_seconds)+60)*interval '1 second'
            ORDER BY checked_at DESC,id DESC LIMIT 1
        ) h ON TRUE
        WHERE m.enabled AND ($1 OR coalesce(m.channel_id,cg.channel_id)=ANY($2::bigint[]))
        ORDER BY m.id,models.ord`, len(ids) == 0, pgsql.Array(ids), now)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []notify.Monitor
	for rows.Next() {
		var m notify.Monitor
		var at sql.NullTime
		if err := rows.Scan(&m.ID, &m.Name, &m.Channel, &m.Model, &m.Status, &at, &m.Failure); err != nil {
			return nil, err
		}
		m.CheckedAt = at.Time
		out = append(out, m)
	}
	return out, rows.Err()
}

// One timestamp per upstream account across all gateways. Older batches cannot regress it.
func (r *adminNotificationStore) RecordDebts(ctx context.Context, items map[int64]int64) error {
	if len(items) == 0 {
		return nil
	}
	members := make([]redis.Z, 0, len(items))
	for id, seen := range items {
		members = append(members, redis.Z{Member: strconv.FormatInt(id, 10), Score: float64(seen)})
	}
	_, err := r.cache.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.ZAddArgs(ctx, adminDebtKey, redis.ZAddArgs{GT: true, Members: members})
		pipe.ZRemRangeByRank(ctx, adminDebtKey, 0, -maxBillingSignals-1)
		pipe.Expire(ctx, adminDebtKey, 2*time.Hour)
		return nil
	})
	return err
}

func (r *adminNotificationStore) Debts(ctx context.Context, ids []int64, since int64) ([]notify.Debt, error) {
	signals, err := r.cache.ZRevRangeByScoreWithScores(ctx, adminDebtKey, &redis.ZRangeBy{
		Min: strconv.FormatInt(since, 10), Max: "+inf", Count: maxBillingSignals,
	}).Result()
	if err != nil || len(signals) == 0 {
		return nil, err
	}
	accounts := make([]int64, 0, len(signals))
	seen := make(map[int64]int64, len(signals))
	for _, z := range signals {
		member, _ := z.Member.(string)
		id, err := strconv.ParseInt(member, 10, 64)
		if err != nil {
			continue
		}
		accounts = append(accounts, id)
		seen[id] = int64(z.Score)
	}
	rows, err := r.db.QueryContext(ctx, `
        SELECT a.id,coalesce(string_agg(DISTINCT c.name,' / ' ORDER BY c.name),'')
        FROM unnest($1::bigint[]) WITH ORDINALITY signal(id,ord)
        JOIN accounts a ON a.id=signal.id AND a.deleted_at IS NULL
        LEFT JOIN account_groups ag ON ag.account_id=a.id
        LEFT JOIN groups g ON g.id=ag.group_id AND g.deleted_at IS NULL
        LEFT JOIN channel_groups cg ON cg.group_id=g.id
        LEFT JOIN channels c ON c.id=cg.channel_id
        WHERE $2 OR c.id=ANY($3::bigint[])
        GROUP BY signal.ord,a.id ORDER BY signal.ord`, pgsql.Array(accounts), len(ids) == 0, pgsql.Array(ids))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []notify.Debt
	for rows.Next() {
		var d notify.Debt
		if err := rows.Scan(&d.AccountID, &d.Channels); err != nil {
			return nil, err
		}
		d.Seen = seen[d.AccountID]
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *adminNotificationStore) LoadState(ctx context.Context, p notify.Provider) (notify.State, error) {
	var state notify.State
	data, err := r.cache.Get(ctx, adminStatePrefix+string(p)).Bytes()
	if errors.Is(err, redis.Nil) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	err = json.Unmarshal(data, &state)
	return state, err
}

func (r *adminNotificationStore) SaveState(ctx context.Context, p notify.Provider, state notify.State) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return r.cache.Set(ctx, adminStatePrefix+string(p), data, 7*24*time.Hour).Err()
}
