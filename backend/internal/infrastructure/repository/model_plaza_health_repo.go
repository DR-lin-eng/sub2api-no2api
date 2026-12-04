package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/redis/go-redis/v9"
)

const plazaHealthRedisKey = "sub2api:model_plaza:health:v2"

type modelPlazaHealthCache struct {
	rdb *redis.Client
}

// NewModelPlazaHealthCache creates a Redis-backed cache for Model Plaza passive health snapshots.
func NewModelPlazaHealthCache(rdb *redis.Client) service.ModelPlazaHealthCache {
	return &modelPlazaHealthCache{rdb: rdb}
}

func (c *modelPlazaHealthCache) Get(ctx context.Context) (*service.PlazaHealthSnapshot, bool) {
	if c == nil || c.rdb == nil {
		return nil, false
	}
	rCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	raw, err := c.rdb.Get(rCtx, plazaHealthRedisKey).Bytes()
	if err != nil || len(raw) == 0 {
		return nil, false
	}
	var snap service.PlazaHealthSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, false
	}
	if snap.Groups == nil {
		snap.Groups = map[int64]*service.PlazaGroupHealth{}
	}
	return &snap, true
}

func (c *modelPlazaHealthCache) Set(ctx context.Context, snap *service.PlazaHealthSnapshot, ttl time.Duration) {
	if c == nil || c.rdb == nil || snap == nil {
		return
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return
	}
	rCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := c.rdb.Set(rCtx, plazaHealthRedisKey, raw, ttl).Err(); err != nil {
		slog.Warn("model_plaza_health_redis_set_failed", "error", err)
	}
}

type modelPlazaHealthRepository struct {
	db *sql.DB
}

// NewModelPlazaHealthRepository creates a PostgreSQL-backed passive health repository for Model Plaza.
func NewModelPlazaHealthRepository(db *sql.DB) service.ModelPlazaHealthRepository {
	return &modelPlazaHealthRepository{db: db}
}

// Catalog group/time joins reuse the existing log indexes on regular and
// partitioned tables. Only listed model names are eligible for aggregation.
const plazaHealthCatalogSQL = `
	WITH catalog AS (
		SELECT entry.key::bigint AS group_id, entry.value AS models
		FROM jsonb_each($3::jsonb) AS entry
	)
`

const plazaHealthUsageScopeSQL = `
	FROM catalog c
	JOIN usage_logs ul ON ul.group_id = c.group_id
	CROSS JOIN LATERAL (VALUES (
		LOWER(BTRIM(COALESCE(NULLIF(BTRIM(ul.requested_model), ''), ul.model, '')))
	)) AS m(model_key)
	WHERE ul.created_at >= $1 AND ul.created_at < $2
	  AND ul.group_id IS NOT NULL AND ul.actual_cost > 0
	  AND c.models ? m.model_key
`

const plazaHealthFailureScopeSQL = `
	FROM catalog c
	JOIN ops_error_logs e ON e.group_id = c.group_id
	CROSS JOIN LATERAL (VALUES (
		LOWER(BTRIM(COALESCE(NULLIF(BTRIM(e.requested_model), ''), e.model, '')))
	)) AS m(model_key)
	WHERE e.created_at >= $1 AND e.created_at < $2
	  AND e.group_id IS NOT NULL
	  AND e.is_business_limited = FALSE AND e.is_count_tokens = FALSE
	  AND (e.status_code >= 500 OR e.status_code IN (408, 429))
	  AND c.models ? m.model_key
`

// QueryPassiveHealthWindow aggregates 15m/60m success, TTFT, pure-generation tok/s, media duration,
// and server-side failure counts across all groups and models.
func (r *modelPlazaHealthRepository) QueryPassiveHealthWindow(
	ctx context.Context,
	scope service.PlazaHealthScope,
	start60m, start15m, end time.Time,
) ([]service.ModelPlazaSuccessAggRow, []service.ModelPlazaFailureAggRow, error) {
	if r == nil || r.db == nil || len(scope) == 0 || !end.After(start60m) {
		return nil, nil, nil
	}
	catalog, err := json.Marshal(scope)
	if err != nil {
		return nil, nil, fmt.Errorf("encode model plaza health catalog: %w", err)
	}

	const successSQL = plazaHealthCatalogSQL + `
		SELECT
			ul.group_id,
			COALESCE(m.model_key, '') AS model_key,
			COUNT(*) FILTER (WHERE ul.created_at >= $4) AS succ_15m,
			COUNT(*) AS succ_60m,
			PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ul.first_token_ms) FILTER (
				WHERE ul.created_at >= $4
				  AND ul.first_token_ms IS NOT NULL AND ul.first_token_ms > 0
				  AND COALESCE(ul.image_count, 0) = 0 AND COALESCE(ul.video_count, 0) = 0
			) AS p50_ttft_15m,
			PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY ul.first_token_ms) FILTER (
				WHERE ul.created_at >= $4
				  AND ul.first_token_ms IS NOT NULL AND ul.first_token_ms > 0
				  AND COALESCE(ul.image_count, 0) = 0 AND COALESCE(ul.video_count, 0) = 0
			) AS p95_ttft_15m,
			PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ul.first_token_ms) FILTER (
				WHERE ul.first_token_ms IS NOT NULL AND ul.first_token_ms > 0
				  AND COALESCE(ul.image_count, 0) = 0 AND COALESCE(ul.video_count, 0) = 0
			) AS p50_ttft_60m,
			PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY ul.first_token_ms) FILTER (
				WHERE ul.first_token_ms IS NOT NULL AND ul.first_token_ms > 0
				  AND COALESCE(ul.image_count, 0) = 0 AND COALESCE(ul.video_count, 0) = 0
			) AS p95_ttft_60m,
			COALESCE(SUM(ul.output_tokens) FILTER (
				WHERE ul.created_at >= $4 AND ul.output_tokens >= 20
				  AND ul.first_token_ms IS NOT NULL AND ul.first_token_ms > 0
				  AND ul.duration_ms > ul.first_token_ms
				  AND COALESCE(ul.image_count, 0) = 0 AND COALESCE(ul.video_count, 0) = 0
			), 0) AS out_tok_15m,
			COALESCE(SUM(ul.duration_ms - ul.first_token_ms) FILTER (
				WHERE ul.created_at >= $4 AND ul.output_tokens >= 20
				  AND ul.first_token_ms IS NOT NULL AND ul.first_token_ms > 0
				  AND ul.duration_ms > ul.first_token_ms
				  AND COALESCE(ul.image_count, 0) = 0 AND COALESCE(ul.video_count, 0) = 0
			), 0) AS gen_ms_15m,
			COALESCE(SUM(ul.output_tokens) FILTER (
				WHERE ul.output_tokens >= 20
				  AND ul.first_token_ms IS NOT NULL AND ul.first_token_ms > 0
				  AND ul.duration_ms > ul.first_token_ms
				  AND COALESCE(ul.image_count, 0) = 0 AND COALESCE(ul.video_count, 0) = 0
			), 0) AS out_tok_60m,
			COALESCE(SUM(ul.duration_ms - ul.first_token_ms) FILTER (
				WHERE ul.output_tokens >= 20
				  AND ul.first_token_ms IS NOT NULL AND ul.first_token_ms > 0
				  AND ul.duration_ms > ul.first_token_ms
				  AND COALESCE(ul.image_count, 0) = 0 AND COALESCE(ul.video_count, 0) = 0
			), 0) AS gen_ms_60m,
			AVG(ul.duration_ms) FILTER (
				WHERE ul.duration_ms > 0
				  AND (COALESCE(ul.image_count, 0) > 0 OR COALESCE(ul.video_count, 0) > 0)
			) AS media_avg_dur_60m
	` + plazaHealthUsageScopeSQL + `
		GROUP BY GROUPING SETS ((ul.group_id, m.model_key), (ul.group_id))
	`

	sRows, err := r.db.QueryContext(ctx, successSQL, start60m, end, catalog, start15m)
	if err != nil {
		return nil, nil, fmt.Errorf("query model plaza passive health successes: %w", err)
	}
	defer func() { _ = sRows.Close() }()

	var successes []service.ModelPlazaSuccessAggRow
	for sRows.Next() {
		var (
			row            service.ModelPlazaSuccessAggRow
			p50TTFT15m     sql.NullFloat64
			p95TTFT15m     sql.NullFloat64
			p50TTFT60m     sql.NullFloat64
			p95TTFT60m     sql.NullFloat64
			mediaAvgDur60m sql.NullFloat64
		)
		if err := sRows.Scan(
			&row.GroupID,
			&row.ModelKey,
			&row.Succ15m,
			&row.Succ60m,
			&p50TTFT15m,
			&p95TTFT15m,
			&p50TTFT60m,
			&p95TTFT60m,
			&row.OutTok15m,
			&row.GenMs15m,
			&row.OutTok60m,
			&row.GenMs60m,
			&mediaAvgDur60m,
		); err != nil {
			return nil, nil, fmt.Errorf("scan model plaza passive health success row: %w", err)
		}
		if p50TTFT15m.Valid {
			v := p50TTFT15m.Float64
			row.P50TTFT15m = &v
		}
		if p95TTFT15m.Valid {
			v := p95TTFT15m.Float64
			row.P95TTFT15m = &v
		}
		if p50TTFT60m.Valid {
			v := p50TTFT60m.Float64
			row.P50TTFT60m = &v
		}
		if p95TTFT60m.Valid {
			v := p95TTFT60m.Float64
			row.P95TTFT60m = &v
		}
		if mediaAvgDur60m.Valid {
			v := mediaAvgDur60m.Float64
			row.MediaAvgDur60m = &v
		}
		successes = append(successes, row)
	}
	if err := sRows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate model plaza passive health successes: %w", err)
	}

	const failureSQL = plazaHealthCatalogSQL + `
		SELECT
			e.group_id,
			m.model_key,
			COUNT(*) FILTER (WHERE e.created_at >= $4) AS fail_15m,
			COUNT(*) AS fail_60m
	` + plazaHealthFailureScopeSQL + `
		GROUP BY 1, 2
	`

	fRows, err := r.db.QueryContext(ctx, failureSQL, start60m, end, catalog, start15m)
	if err != nil {
		return nil, nil, fmt.Errorf("query model plaza passive health failures: %w", err)
	}
	defer func() { _ = fRows.Close() }()

	var failures []service.ModelPlazaFailureAggRow
	for fRows.Next() {
		var row service.ModelPlazaFailureAggRow
		if err := fRows.Scan(&row.GroupID, &row.ModelKey, &row.Fail15m, &row.Fail60m); err != nil {
			return nil, nil, fmt.Errorf("scan model plaza passive health failure row: %w", err)
		}
		failures = append(failures, row)
	}
	if err := fRows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate model plaza passive health failures: %w", err)
	}

	return successes, failures, nil
}

// QueryPassiveHealthBuckets6h aggregates 12 x 30-minute success/failure buckets over [start6h, end).
func (r *modelPlazaHealthRepository) QueryPassiveHealthBuckets6h(
	ctx context.Context,
	scope service.PlazaHealthScope,
	start6h, end time.Time,
) ([]service.ModelPlazaBucketRow, error) {
	if r == nil || r.db == nil || len(scope) == 0 || !end.After(start6h) {
		return nil, nil
	}
	catalog, err := json.Marshal(scope)
	if err != nil {
		return nil, fmt.Errorf("encode model plaza health catalog: %w", err)
	}

	const succBucketSQL = plazaHealthCatalogSQL + `
		SELECT
			ul.group_id,
			m.model_key,
			LEAST(11, GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (ul.created_at - $1)) / 1800)::INT)) AS bucket_idx,
			COUNT(*) AS cnt
	` + plazaHealthUsageScopeSQL + `
		GROUP BY 1, 2, 3
	`

	sRows, err := r.db.QueryContext(ctx, succBucketSQL, start6h, end, catalog)
	if err != nil {
		return nil, fmt.Errorf("query model plaza passive health 6h success buckets: %w", err)
	}
	defer func() { _ = sRows.Close() }()

	var out []service.ModelPlazaBucketRow
	for sRows.Next() {
		var row service.ModelPlazaBucketRow
		if err := sRows.Scan(&row.GroupID, &row.ModelKey, &row.BucketIndex, &row.SuccessCount); err != nil {
			return nil, fmt.Errorf("scan model plaza passive health 6h success bucket: %w", err)
		}
		out = append(out, row)
	}
	if err := sRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate model plaza passive health 6h success buckets: %w", err)
	}

	const failBucketSQL = plazaHealthCatalogSQL + `
		SELECT
			e.group_id,
			m.model_key,
			LEAST(11, GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (e.created_at - $1)) / 1800)::INT)) AS bucket_idx,
			COUNT(*) AS cnt
	` + plazaHealthFailureScopeSQL + `
		GROUP BY 1, 2, 3
	`

	fRows, err := r.db.QueryContext(ctx, failBucketSQL, start6h, end, catalog)
	if err != nil {
		return nil, fmt.Errorf("query model plaza passive health 6h failure buckets: %w", err)
	}
	defer func() { _ = fRows.Close() }()

	for fRows.Next() {
		var row service.ModelPlazaBucketRow
		if err := fRows.Scan(&row.GroupID, &row.ModelKey, &row.BucketIndex, &row.FailureCount); err != nil {
			return nil, fmt.Errorf("scan model plaza passive health 6h failure bucket: %w", err)
		}
		out = append(out, row)
	}
	if err := fRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate model plaza passive health 6h failure buckets: %w", err)
	}

	return out, nil
}
