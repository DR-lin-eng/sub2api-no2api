//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestChannelMonitorListPassiveUserRankingRunsAgainstSchema(t *testing.T) {
	repo := &channelMonitorRepository{db: integrationDB}
	end := time.Now().UTC()
	start := end.Add(-24 * time.Hour)
	channelID := int64(1)
	groupID := int64(1)

	rows, err := repo.ListPassiveUserRanking(context.Background(), &channelID, nil, "openai", []string{"gpt-5.4"}, start, end, 20)
	require.NoError(t, err)
	require.NotNil(t, rows)

	rows, err = repo.ListPassiveUserRanking(context.Background(), nil, &groupID, "anthropic", []string{"claude-sonnet-4-6"}, start, end, 20)
	require.NoError(t, err)
	require.NotNil(t, rows)
}
