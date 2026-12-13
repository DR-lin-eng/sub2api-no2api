package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/redis/go-redis/v9"
)

const plazaHealthRedisKey = "sub2api:model_plaza:health:v2"

type modelPlazaHealthCache struct {
	rdb *redis.Client
}

// NewModelPlazaHealthCache creates a Redis-backed cache for Model Plaza passive health snapshots.
func NewModelPlazaHealthCache(rdb *redis.Client) ports.ModelPlazaHealthCache {
	return &modelPlazaHealthCache{rdb: rdb}
}

func (c *modelPlazaHealthCache) Get(ctx context.Context) (*domain.PlazaHealthSnapshot, bool) {
	if c == nil || c.rdb == nil {
		return nil, false
	}
	rCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	raw, err := c.rdb.Get(rCtx, plazaHealthRedisKey).Bytes()
	if err != nil || len(raw) == 0 {
		return nil, false
	}
	var snap domain.PlazaHealthSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, false
	}
	if snap.Groups == nil {
		snap.Groups = map[int64]*domain.PlazaGroupHealth{}
	}
	return &snap, true
}

func (c *modelPlazaHealthCache) Set(ctx context.Context, snap *domain.PlazaHealthSnapshot, ttl time.Duration) {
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
func NewModelPlazaHealthRepository(db *sql.DB) ports.ModelPlazaHealthRepository {
	return &modelPlazaHealthRepository{db: db}
}

// QueryPassiveHealthWindow aggregates 15m/60m success, TTFT, pure-generation tok/s, media duration,
// and server-side failure counts across all groups and models.
func (r *modelPlazaHealthRepository) QueryPassiveHealthWindow(
	ctx context.Context,
	start60m, start15m, end time.Time,
) ([]domain.ModelPlazaSuccessAggRow, []domain.ModelPlazaFailureAggRow, error) {
	if r == nil || r.db == nil || !end.After(start60m) {
		return nil, nil, nil
	}

	const successSQL = `
		SELECT
			ul.group_id,
			COALESCE(LOWER(COALESCE(NULLIF(ul.requested_model, ''), NULLIF(ul.model, ''))), '') AS model_key,
			COUNT(*) FILTER (WHERE ul.created_at >= $2) AS succ_15m,
			COUNT(*) AS succ_60m,
			PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ul.first_token_ms) FILTER (
				WHERE ul.created_at >= $2
				  AND ul.first_token_ms IS NOT NULL AND ul.first_token_ms > 0
				  AND COALESCE(ul.image_count, 0) = 0 AND COALESCE(ul.video_count, 0) = 0
			) AS p50_ttft_15m,
			PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY ul.first_token_ms) FILTER (
				WHERE ul.created_at >= $2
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
				WHERE ul.created_at >= $2 AND ul.output_tokens >= 20
				  AND ul.first_token_ms IS NOT NULL AND ul.first_token_ms > 0
				  AND ul.duration_ms > ul.first_token_ms
				  AND COALESCE(ul.image_count, 0) = 0 AND COALESCE(ul.video_count, 0) = 0
			), 0) AS out_tok_15m,
			COALESCE(SUM(ul.duration_ms - ul.first_token_ms) FILTER (
				WHERE ul.created_at >= $2 AND ul.output_tokens >= 20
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
		FROM usage_logs ul
		WHERE ul.created_at >= $1 AND ul.created_at < $3
		  AND ul.group_id IS NOT NULL
		  AND ul.actual_cost > 0
		  AND COALESCE(NULLIF(ul.requested_model, ''), NULLIF(ul.model, '')) IS NOT NULL
		GROUP BY GROUPING SETS (
			(ul.group_id, LOWER(COALESCE(NULLIF(ul.requested_model, ''), NULLIF(ul.model, '')))),
			(ul.group_id)
		)
	`

	sRows, err := r.db.QueryContext(ctx, successSQL, start60m, start15m, end)
	if err != nil {
		return nil, nil, fmt.Errorf("query model plaza passive health successes: %w", err)
	}
	defer func() { _ = sRows.Close() }()

	var successes []domain.ModelPlazaSuccessAggRow
	for sRows.Next() {
		var (
			row            domain.ModelPlazaSuccessAggRow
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

	const failureSQL = `
		SELECT
			e.group_id,
			COALESCE(LOWER(COALESCE(NULLIF(e.requested_model, ''), NULLIF(e.model, ''))), '') AS model_key,
			COUNT(*) FILTER (WHERE e.created_at >= $2) AS fail_15m,
			COUNT(*) AS fail_60m
		FROM ops_error_logs e
		WHERE e.created_at >= $1 AND e.created_at < $3
		  AND e.group_id IS NOT NULL
		  AND e.is_business_limited = FALSE
		  AND e.is_count_tokens = FALSE
		  AND (e.status_code >= 500 OR e.status_code IN (408, 429))
		  AND COALESCE(NULLIF(e.requested_model, ''), NULLIF(e.model, '')) IS NOT NULL
		GROUP BY 1, 2
	`

	fRows, err := r.db.QueryContext(ctx, failureSQL, start60m, start15m, end)
	if err != nil {
		return nil, nil, fmt.Errorf("query model plaza passive health failures: %w", err)
	}
	defer func() { _ = fRows.Close() }()

	var failures []domain.ModelPlazaFailureAggRow
	for fRows.Next() {
		var row domain.ModelPlazaFailureAggRow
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
	start6h, end time.Time,
) ([]domain.ModelPlazaBucketRow, error) {
	if r == nil || r.db == nil || !end.After(start6h) {
		return nil, nil
	}

	const succBucketSQL = `
		SELECT
			ul.group_id,
			COALESCE(LOWER(COALESCE(NULLIF(ul.requested_model, ''), NULLIF(ul.model, ''))), '') AS model_key,
			LEAST(11, GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (ul.created_at - $1)) / 1800)::INT)) AS bucket_idx,
			COUNT(*) AS cnt
		FROM usage_logs ul
		WHERE ul.created_at >= $1 AND ul.created_at < $2
		  AND ul.group_id IS NOT NULL
		  AND ul.actual_cost > 0
		  AND COALESCE(NULLIF(ul.requested_model, ''), NULLIF(ul.model, '')) IS NOT NULL
		GROUP BY 1, 2, 3
	`

	sRows, err := r.db.QueryContext(ctx, succBucketSQL, start6h, end)
	if err != nil {
		return nil, fmt.Errorf("query model plaza passive health 6h success buckets: %w", err)
	}
	defer func() { _ = sRows.Close() }()

	var out []domain.ModelPlazaBucketRow
	for sRows.Next() {
		var row domain.ModelPlazaBucketRow
		if err := sRows.Scan(&row.GroupID, &row.ModelKey, &row.BucketIndex, &row.SuccessCount); err != nil {
			return nil, fmt.Errorf("scan model plaza passive health 6h success bucket: %w", err)
		}
		out = append(out, row)
	}
	if err := sRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate model plaza passive health 6h success buckets: %w", err)
	}

	const failBucketSQL = `
		SELECT
			e.group_id,
			COALESCE(LOWER(COALESCE(NULLIF(e.requested_model, ''), NULLIF(e.model, ''))), '') AS model_key,
			LEAST(11, GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (e.created_at - $1)) / 1800)::INT)) AS bucket_idx,
			COUNT(*) AS cnt
		FROM ops_error_logs e
		WHERE e.created_at >= $1 AND e.created_at < $2
		  AND e.group_id IS NOT NULL
		  AND e.is_business_limited = FALSE
		  AND e.is_count_tokens = FALSE
		  AND (e.status_code >= 500 OR e.status_code IN (408, 429))
		  AND COALESCE(NULLIF(e.requested_model, ''), NULLIF(e.model, '')) IS NOT NULL
		GROUP BY 1, 2, 3
	`

	fRows, err := r.db.QueryContext(ctx, failBucketSQL, start6h, end)
	if err != nil {
		return nil, fmt.Errorf("query model plaza passive health 6h failure buckets: %w", err)
	}
	defer func() { _ = fRows.Close() }()

	for fRows.Next() {
		var row domain.ModelPlazaBucketRow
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
