//go:build integration

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRateLimiterSetsTTLAndDoesNotRefresh(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ctx := context.Background()
	rdb := testutil.StartRateLimitRedis(t, ctx)
	limiter := NewRateLimiter(rdb)

	router := gin.New()
	router.Use(limiter.Limit("ttl-test", 10, 2*time.Second))
	router.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	recorder := performRequest(router)
	require.Equal(t, http.StatusOK, recorder.Code)

	redisKey := limiter.prefix + "ttl-test:127.0.0.1"
	ttlBefore, err := rdb.PTTL(ctx, redisKey).Result()
	require.NoError(t, err)
	require.Greater(t, ttlBefore, time.Duration(0))
	require.LessOrEqual(t, ttlBefore, 2*time.Second)

	time.Sleep(50 * time.Millisecond)

	recorder = performRequest(router)
	require.Equal(t, http.StatusOK, recorder.Code)

	ttlAfter, err := rdb.PTTL(ctx, redisKey).Result()
	require.NoError(t, err)
	require.Less(t, ttlAfter, ttlBefore)
}

func TestRateLimiterFixesMissingTTL(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ctx := context.Background()
	rdb := testutil.StartRateLimitRedis(t, ctx)
	limiter := NewRateLimiter(rdb)

	router := gin.New()
	router.Use(limiter.Limit("ttl-missing", 10, 2*time.Second))
	router.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	redisKey := limiter.prefix + "ttl-missing:127.0.0.1"
	require.NoError(t, rdb.Set(ctx, redisKey, 5, 0).Err())

	ttlBefore, err := rdb.PTTL(ctx, redisKey).Result()
	require.NoError(t, err)
	require.Less(t, ttlBefore, time.Duration(0))

	recorder := performRequest(router)
	require.Equal(t, http.StatusOK, recorder.Code)

	ttlAfter, err := rdb.PTTL(ctx, redisKey).Result()
	require.NoError(t, err)
	require.Greater(t, ttlAfter, time.Duration(0))
}

func TestRateLimiterAllowManyChecksBucketsAndReturnsRetryAfter(t *testing.T) {
	ctx := context.Background()
	limiter := NewRateLimiter(testutil.StartRateLimitRedis(t, ctx))
	rules := []RateLimitRule{
		{Key: "panel:global:user:42", Limit: 1},
		{Key: "panel:heavy:user:42", Limit: 2},
	}

	first, err := limiter.AllowMany(ctx, rules, 2*time.Second)
	require.NoError(t, err)
	require.True(t, first.Allowed)
	require.Equal(t, []int64{1, 1}, first.Counts)
	require.Zero(t, first.RetryAfter)

	second, err := limiter.AllowMany(ctx, rules, 2*time.Second)
	require.NoError(t, err)
	require.False(t, second.Allowed)
	require.Equal(t, []int64{2, 0}, second.Counts)
	require.Greater(t, second.RetryAfter, time.Duration(0))
	require.LessOrEqual(t, second.RetryAfter, 2*time.Second)
	heavyCount, err := limiter.redis.Get(ctx, limiter.prefix+rules[1].Key).Int64()
	require.NoError(t, err)
	require.Equal(t, int64(1), heavyCount, "global rejection must not consume the downstream heavy bucket")
}

func performRequest(router *gin.Engine) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}
