//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestModelPlazaHealthIndexMigration_PartitionedUsageLogs(t *testing.T) {
	ctx := context.Background()
	conn, err := integrationDB.Conn(ctx)
	require.NoError(t, err)
	defer func() { require.NoError(t, conn.Close()) }()
	_, err = conn.ExecContext(ctx, "CREATE SCHEMA plaza_partition_index_test")
	require.NoError(t, err)
	defer func() {
		_, cleanupErr := conn.ExecContext(ctx, "RESET search_path; DROP SCHEMA plaza_partition_index_test CASCADE")
		require.NoError(t, cleanupErr)
	}()
	_, err = conn.ExecContext(ctx, "SET search_path = plaza_partition_index_test, public")
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `
		CREATE TABLE usage_logs (
			created_at timestamptz NOT NULL,
			group_id bigint, requested_model text, model text,
			first_token_ms integer, duration_ms integer, output_tokens integer,
			image_count integer, video_count integer, actual_cost numeric
		) PARTITION BY RANGE (created_at);
		CREATE TABLE usage_logs_current PARTITION OF usage_logs
			FOR VALUES FROM ('2026-01-01T00:00:00Z') TO ('2027-01-01T00:00:00Z');
	`)
	require.NoError(t, err)
	content, err := migrations.FS.ReadFile(modelPlazaHealthIndexMigration)
	require.NoError(t, err)
	indexSQL := splitSQLStatements(string(content))[0]
	require.NoError(t, createModelPlazaHealthIndex(ctx, conn, indexSQL))
	require.NoError(t, createModelPlazaHealthIndex(ctx, conn, indexSQL))
	_, err = conn.ExecContext(ctx, `
		CREATE TABLE usage_logs_future PARTITION OF usage_logs
			FOR VALUES FROM ('2027-01-01T00:00:00Z') TO ('2028-01-01T00:00:00Z')
	`)
	require.NoError(t, err)
	var indexes int
	require.NoError(t, conn.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM pg_partition_tree('plaza_partition_index_test.idx_usage_logs_plaza_health_created') p
		JOIN pg_index i ON i.indexrelid = p.relid
		WHERE i.indisvalid
	`).Scan(&indexes))
	require.Equal(t, 3, indexes, "the parent and both leaf indexes must be valid")
}

func TestModelPlazaHealthRepository_Integration(t *testing.T) {
	ctx := context.Background()
	require.NotNil(t, integrationDB, "integrationDB must be initialized")

	var err error

	// Seed a real user, api_key, account, and group via Ent so FK constraints are satisfied.
	user := mustCreateUser(t, integrationEntClient, &service.User{
		Email: "plaza-health-it@example.com",
		Role:  service.RoleUser,
	})
	group := mustCreateGroup(t, integrationEntClient, &service.Group{
		Name:     "plaza-health-group",
		Platform: service.PlatformAnthropic,
	})
	apiKey := mustCreateApiKey(t, integrationEntClient, &service.APIKey{
		UserID:  user.ID,
		GroupID: &group.ID,
		Key:     "sk-plaza-health-it-key",
		Name:    "plaza-health-key",
	})
	account := mustCreateAccount(t, integrationEntClient, &service.Account{
		Name:     "plaza-health-acc",
		Platform: service.PlatformAnthropic,
		Type:     service.AccountTypeAPIKey,
	})

	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(ctx, `DELETE FROM usage_logs WHERE group_id = $1`, group.ID)
		_, _ = integrationDB.ExecContext(ctx, `DELETE FROM ops_error_logs WHERE group_id = $1`, group.ID)
		_, _ = integrationDB.ExecContext(ctx, `DELETE FROM api_keys WHERE id = $1`, apiKey.ID)
		_, _ = integrationDB.ExecContext(ctx, `DELETE FROM accounts WHERE id = $1`, account.ID)
		_, _ = integrationDB.ExecContext(ctx, `DELETE FROM groups WHERE id = $1`, group.ID)
		_, _ = integrationDB.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, user.ID)
	})

	now := time.Now().UTC()
	recent := now.Add(-5 * time.Minute)
	older40m := now.Add(-40 * time.Minute)

	// Insert 6 billable usage_logs in 15m for claude-sonnet-4-5 + 1 zero-cost log (must be excluded).
	for i := 0; i < 6; i++ {
		_, err = integrationDB.ExecContext(ctx, `
			INSERT INTO usage_logs (
				user_id, api_key_id, account_id, group_id, model, requested_model,
				input_tokens, output_tokens, total_cost, actual_cost,
				first_token_ms, duration_ms, image_count, video_count, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, 100, 200, 0.01, 0.01, $7, $8, 0, 0, $9)
		`, user.ID, apiKey.ID, account.ID, group.ID, "claude-sonnet-4-5", "Claude-Sonnet-4-5", 1000+i*100, 3000+i*100, recent)
		require.NoError(t, err)
	}
	// Zero-cost usage log (must be ignored by actual_cost > 0 predicate).
	_, err = integrationDB.ExecContext(ctx, `
		INSERT INTO usage_logs (
			user_id, api_key_id, account_id, group_id, model, requested_model,
			input_tokens, output_tokens, total_cost, actual_cost,
			first_token_ms, duration_ms, image_count, video_count, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, 100, 200, 0, 0, 50, 100, 0, 0, $7)
	`, user.ID, apiKey.ID, account.ID, group.ID, "claude-sonnet-4-5", "claude-sonnet-4-5", recent)
	require.NoError(t, err)

	// Insert 4 billable media logs in 60m for gpt-image-1.
	for i := 0; i < 4; i++ {
		_, err = integrationDB.ExecContext(ctx, `
			INSERT INTO usage_logs (
				user_id, api_key_id, account_id, group_id, model, requested_model,
				input_tokens, output_tokens, total_cost, actual_cost,
				first_token_ms, duration_ms, image_count, video_count, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, 0, 0, 0.04, 0.04, NULL, 12000, 1, 0, $7)
		`, user.ID, apiKey.ID, account.ID, group.ID, "gpt-image-1", "gpt-image-1", older40m)
		require.NoError(t, err)
	}

	// Insert ops_error_logs:
	// - 1x 502 (must count)
	// - 1x 429 (must count)
	// - 1x 400 (client error -> must NOT count)
	// - 1x 500 with is_business_limited = TRUE (must NOT count)
	// - 1x 500 with is_count_tokens = TRUE (must NOT count)
	errorCases := []struct {
		statusCode        int
		isBusinessLimited bool
		isCountTokens     bool
	}{
		{502, false, false},
		{429, false, false},
		{400, false, false},
		{500, true, false},
		{500, false, true},
	}
	for _, ec := range errorCases {
		_, err = integrationDB.ExecContext(ctx, `
			INSERT INTO ops_error_logs (
				error_type, error_phase, severity, status_code, platform, model, requested_model,
				group_id, is_business_limited, is_count_tokens, created_at
			) VALUES ('upstream', 'upstream', 'error', $1, 'anthropic', 'claude-sonnet-4-5', 'claude-sonnet-4-5', $2, $3, $4, $5)
		`, ec.statusCode, group.ID, ec.isBusinessLimited, ec.isCountTokens, recent)
		require.NoError(t, err)
	}

	// Recent logs for unlisted models must not affect the group's summary.
	_, err = integrationDB.ExecContext(ctx, `
		INSERT INTO ops_error_logs (error_type, error_phase, severity, status_code, platform, model, group_id, created_at)
		VALUES ('upstream', 'upstream', 'error', 502, 'anthropic', 'internal-model', $1, $2)
	`, group.ID, recent)
	require.NoError(t, err)

	repo := NewModelPlazaHealthRepository(integrationDB)
	scope := service.PlazaHealthScope{group.ID: {"claude-sonnet-4-5", "gpt-image-1"}}
	succ, fail, err := repo.QueryPassiveHealthWindow(ctx, scope, now.Add(-time.Hour), now.Add(-15*time.Minute), now)
	require.NoError(t, err)
	buckets, err := repo.QueryPassiveHealthBuckets6h(ctx, scope, now.Add(-6*time.Hour), now)
	require.NoError(t, err)
	snap := service.BuildPlazaHealthSnapshot(now, succ, fail, buckets)
	cache := NewModelPlazaHealthCache(integrationRedis)
	t.Cleanup(func() { _ = integrationRedis.Del(ctx, plazaHealthRedisKey).Err() })
	cache.Set(ctx, snap, time.Minute)
	cached, ok := cache.Get(ctx)
	require.True(t, ok)
	require.Equal(t, snap.Groups, cached.Groups)

	gh := snap.Groups[group.ID]
	require.NotNil(t, gh)
	require.Len(t, gh.Models, 2)
	require.Equal(t, int64(8), gh.SampleCount)

	// claude-sonnet-4-5: 6 billable succ + 2 eligible errors (502, 429) = 8 total -> 75% success rate, fail < 3 -> degraded
	sonnet := gh.Models["claude-sonnet-4-5"]
	require.NotNil(t, sonnet)
	require.Equal(t, int64(8), sonnet.SampleCount)
	require.Equal(t, "15m", sonnet.WindowUsed)
	require.Equal(t, service.PlazaHealthStatusDegraded, sonnet.Status)
	require.NotNil(t, sonnet.SuccessRate)
	require.InDelta(t, 75.0, *sonnet.SuccessRate, 0.1)
	require.NotNil(t, sonnet.P50TTFTMs)
	require.NotNil(t, sonnet.AvgTPS)
	require.Len(t, sonnet.Buckets6h, 12)

	// gpt-image-1: 4 billable media logs in 60m -> healthy, avg_duration_ms = 12000
	img := gh.Models["gpt-image-1"]
	require.NotNil(t, img)
	require.Equal(t, service.PlazaHealthStatusHealthy, img.Status)
	require.Equal(t, "60m", img.WindowUsed)
	require.NotNil(t, img.AvgDurationMs)
	require.Equal(t, 12000, *img.AvgDurationMs)
}
