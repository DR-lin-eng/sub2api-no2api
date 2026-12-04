package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestModelPlazaPassiveHealthIndexMigration(t *testing.T) {
	content, err := FS.ReadFile("382_model_plaza_passive_health_index_notx.sql")
	require.NoError(t, err)

	sql := strings.Join(strings.Fields(string(content)), " ")
	require.Contains(t, sql, "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_plaza_health_created")
	require.Contains(t, sql, "ON usage_logs (created_at DESC)")
	require.Contains(t, sql, "INCLUDE (group_id, requested_model, model, first_token_ms, duration_ms, output_tokens, image_count, video_count, actual_cost)")
	require.Contains(t, sql, "WHERE group_id IS NOT NULL AND actual_cost > 0")

	require.Contains(t, sql, "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_error_logs_plaza_health_created")
	require.Contains(t, sql, "ON ops_error_logs (created_at DESC)")
	require.Contains(t, sql, "INCLUDE (group_id, requested_model, model, status_code)")
	require.Contains(t, sql, "is_business_limited = FALSE")
	require.Contains(t, sql, "is_count_tokens = FALSE")
	require.Contains(t, sql, "status_code >= 500 OR status_code IN (408, 429)")
}
