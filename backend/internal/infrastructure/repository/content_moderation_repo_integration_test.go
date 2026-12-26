//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/stretchr/testify/require"
)

func TestUpstreamRefusalWindowExcludesHistoricalEvidence(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	user := mustCreateUser(t, client, &domain.User{})
	repo := NewContentModerationRepository(integrationDB)
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(ctx, "DELETE FROM content_moderation_logs WHERE user_id=$1", user.ID)
		require.NoError(t, err)
		require.NoError(t, client.User.DeleteOneID(user.ID).Exec(ctx))
	})
	since := time.Now().Add(-time.Hour)
	for _, row := range [][2]string{
		{"openai_safety", "risk_control_log_only"}, {"claude_safeguard", "cyber_log_only"},
		{"image_safety", "post_upstream"}, {"hash_block", "pre_block"},
		{"openai_safety", "post_upstream"}, {"claude_safeguard", "post_upstream"}, {"cyber_policy", "post_upstream"}, {"block", "pre_block"},
	} {
		require.NoError(t, repo.CreateLog(ctx, &domain.ContentModerationLog{UserID: &user.ID, Mode: row[1], Action: row[0], Flagged: true, CreatedAt: time.Now()}))
	}
	for exclude, want := range map[bool]int{true: 1, false: 4} {
		count, err := repo.CountFlaggedByUserSince(ctx, user.ID, since, exclude)
		require.NoError(t, err)
		require.Equal(t, want, count)
	}
}
