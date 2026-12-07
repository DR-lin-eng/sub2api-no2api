//go:build integration

package repository

import (
	"context"
	"testing"

	dbmigrations "github.com/DR-lin-eng/sub2api-no2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestOllamaPlatformMigrationsPreserveExistingPlatforms(t *testing.T) {
	tx := testTx(t)
	ctx := context.Background()
	// Recreate the preceding constraints, then apply the widening migrations
	// twice to cover upgrades and idempotent startup recovery in one rollback.
	for _, filename := range []string{"253_add_multimodal_platform.sql", "330_add_command_code_cline_platforms.sql", "383_ollama_cloud_channel_monitor_provider.sql", "385_ollama_cloud_platform_constraints.sql", "386_validate_ollama_cloud_platform_constraints.sql", "383_ollama_cloud_channel_monitor_provider.sql", "385_ollama_cloud_platform_constraints.sql", "386_validate_ollama_cloud_platform_constraints.sql"} {
		migration, err := dbmigrations.FS.ReadFile(filename)
		require.NoError(t, err)
		_, err = tx.ExecContext(ctx, string(migration))
		require.NoError(t, err, filename)
	}
	var validated bool
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT bool_and(convalidated) FROM pg_constraint WHERE conname IN ('channel_monitors_provider_check','channel_monitor_request_templates_provider_check','user_platform_quotas_platform_check','composite_model_routes_target_platform_check')`).Scan(&validated))
	require.True(t, validated, "the final migration validates all widened checks")
	var userID, groupID int64
	require.NoError(t, tx.QueryRowContext(ctx, `INSERT INTO users (email,password_hash) VALUES ('ollama-migration@example.invalid','fixture') RETURNING id`).Scan(&userID))
	require.NoError(t, tx.QueryRowContext(ctx, `INSERT INTO groups (name,platform) VALUES ('ollama-migration','composite') RETURNING id`).Scan(&groupID))
	for _, platform := range []string{"anthropic", "openai", "gemini", "antigravity", "grok", "kimi", "zhipu", "deepseek", "minimax", "opencode_go", "typesafe", "multimodal", "command_code", "cline", "ollama_cloud"} {
		_, err := tx.ExecContext(ctx, `INSERT INTO user_platform_quotas (user_id,platform) VALUES ($1,$2)`, userID, platform)
		require.NoError(t, err, platform)
		_, err = tx.ExecContext(ctx, `INSERT INTO composite_model_routes (group_id,public_model,target_platform) VALUES ($1,$2,$2)`, groupID, platform)
		require.NoError(t, err, platform)
	}
	for _, table := range []string{"channel_monitors", "channel_monitor_request_templates"} {
		requireConstraintDefinitionContains(t, tx, table, table+"_provider_check", "openai", "anthropic", "gemini", "grok", "antigravity", "kimi", "zhipu", "deepseek", "minimax", "opencode_go", "multimodal", "ollama_cloud")
	}
}
