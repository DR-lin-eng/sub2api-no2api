package openaiws

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAcquireOpenAIWSMessageBudgetBoundsConcurrentReservations(t *testing.T) {
	readLimit := int64(64 << 20)
	var releases []func()
	for i := 0; i < 4; i++ {
		release, ok := AcquireOpenAIWSMessageBudget(readLimit)
		if !ok {
			break
		}
		releases = append(releases, release)
	}
	require.Len(t, releases, 4)
	_, ok := AcquireOpenAIWSMessageBudget(readLimit)
	require.False(t, ok)
	for _, release := range releases {
		release()
	}
	require.Zero(t, OpenAIWSProcessMessageBytesForTest())
}

func TestAcquireOpenAIWSMessageBudgetReleaseIsIdempotent(t *testing.T) {
	release, ok := AcquireOpenAIWSMessageBudget(1 << 20)
	require.True(t, ok)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); release() }()
	}
	wg.Wait()
	require.Zero(t, OpenAIWSProcessMessageBytesForTest())
}
