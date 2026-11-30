//go:build unit

package repository

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestApiKeyRateLimitKey(t *testing.T) {
	tests := []struct {
		name     string
		userID   int64
		expected string
	}{
		{
			name:     "normal_user_id",
			userID:   123,
			expected: "apikey:ratelimit:123",
		},
		{
			name:     "zero_user_id",
			userID:   0,
			expected: "apikey:ratelimit:0",
		},
		{
			name:     "negative_user_id",
			userID:   -1,
			expected: "apikey:ratelimit:-1",
		},
		{
			name:     "max_int64",
			userID:   math.MaxInt64,
			expected: "apikey:ratelimit:9223372036854775807",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := apiKeyRateLimitKey(tc.userID)
			require.Equal(t, tc.expected, got)
		})
	}
}

func TestAPIKeyCreateCountScriptKeepsFixedWindow(t *testing.T) {
	server := miniredis.RunT(t)
	cache := &apiKeyCache{rdb: redis.NewClient(&redis.Options{Addr: server.Addr()})}
	ctx := context.Background()

	count, err := cache.IncrementCreateCount(ctx, 9, time.Hour)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
	server.FastForward(30 * time.Minute)
	count, err = cache.IncrementCreateCount(ctx, 9, time.Hour)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
	require.Equal(t, 30*time.Minute, server.TTL(apiKeyCreateCountKey(9)), "later creations must not extend the window")

	server.FastForward(31 * time.Minute)
	count, err = cache.IncrementCreateCount(ctx, 9, time.Hour)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}
