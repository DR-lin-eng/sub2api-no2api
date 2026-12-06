//go:build unit

package grok

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestUpstreamFailoverErrorNextAccountActionPreservesLegacyRetry(t *testing.T) {
	t.Parallel()

	require.True(t, (&domain.UpstreamFailoverError{}).ShouldRetryNextAccount())
	require.True(t, (&domain.UpstreamFailoverError{NextAccountAction: domain.NextAccountRetry}).ShouldRetryNextAccount())
	require.False(t, (&domain.UpstreamFailoverError{NextAccountAction: domain.NextAccountStop}).ShouldRetryNextAccount())
}
