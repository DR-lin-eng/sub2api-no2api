//go:build unit

package batchimage

import (
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCanTransitionBatchImageJob(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
		want bool
	}{
		{name: "created_to_uploading", from: domain.BatchImageJobStatusCreated, to: domain.BatchImageJobStatusUploading, want: true},
		{name: "uploading_to_submitted", from: domain.BatchImageJobStatusUploading, to: domain.BatchImageJobStatusSubmitted, want: true},
		{name: "submitted_to_running", from: domain.BatchImageJobStatusSubmitted, to: domain.BatchImageJobStatusRunning, want: true},
		{name: "running_self_poll", from: domain.BatchImageJobStatusRunning, to: domain.BatchImageJobStatusRunning, want: true},
		{name: "running_to_indexing", from: domain.BatchImageJobStatusRunning, to: domain.BatchImageJobStatusIndexing, want: true},
		{name: "indexing_to_settling", from: domain.BatchImageJobStatusIndexing, to: domain.BatchImageJobStatusSettling, want: true},
		{name: "settling_to_completed", from: domain.BatchImageJobStatusSettling, to: domain.BatchImageJobStatusCompleted, want: true},
		{name: "submitted_to_cancelled", from: domain.BatchImageJobStatusSubmitted, to: domain.BatchImageJobStatusCancelled, want: true},
		{name: "non_terminal_to_failed", from: domain.BatchImageJobStatusCreated, to: domain.BatchImageJobStatusFailed, want: true},
		{name: "completed_to_output_deleted", from: domain.BatchImageJobStatusCompleted, to: domain.BatchImageJobStatusOutputDeleted, want: true},
		{name: "failed_to_output_deleted", from: domain.BatchImageJobStatusFailed, to: domain.BatchImageJobStatusOutputDeleted, want: true},
		{name: "cancelled_to_output_deleted", from: domain.BatchImageJobStatusCancelled, to: domain.BatchImageJobStatusOutputDeleted, want: true},
		{name: "created_to_running_invalid", from: domain.BatchImageJobStatusCreated, to: domain.BatchImageJobStatusRunning, want: false},
		{name: "completed_to_running_invalid", from: domain.BatchImageJobStatusCompleted, to: domain.BatchImageJobStatusRunning, want: false},
		{name: "output_deleted_to_failed_invalid", from: domain.BatchImageJobStatusOutputDeleted, to: domain.BatchImageJobStatusFailed, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, domain.CanTransitionBatchImageJob(tt.from, tt.to))
		})
	}
}

func TestIsTerminalBatchImageJobStatus(t *testing.T) {
	require.True(t, domain.IsTerminalBatchImageJobStatus(domain.BatchImageJobStatusCompleted))
	require.True(t, domain.IsTerminalBatchImageJobStatus(domain.BatchImageJobStatusFailed))
	require.True(t, domain.IsTerminalBatchImageJobStatus(domain.BatchImageJobStatusCancelled))
	require.True(t, domain.IsTerminalBatchImageJobStatus(domain.BatchImageJobStatusOutputDeleted))
	require.False(t, domain.IsTerminalBatchImageJobStatus(domain.BatchImageJobStatusRunning))
}

func TestIsSupportedBatchImageProvider(t *testing.T) {
	require.True(t, domain.IsSupportedBatchImageProvider(domain.BatchImageProviderGeminiAPI))
	require.True(t, domain.IsSupportedBatchImageProvider(domain.BatchImageProviderVertex))
	require.False(t, domain.IsSupportedBatchImageProvider("gemini_oauth"))
	require.False(t, domain.IsSupportedBatchImageProvider(""))
}

func TestNewBatchImageID(t *testing.T) {
	id, err := domain.NewBatchImageID()
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(id, "imgbatch_"))
	require.Len(t, id, len("imgbatch_")+32)
}
