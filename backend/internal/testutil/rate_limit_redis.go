//go:build integration

package testutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"
)

// StartRateLimitRedis uses a dedicated, empty test instance when provisioned
// by CI. Never share it with repository tests, which reset their own database.
func StartRateLimitRedis(t *testing.T, ctx context.Context) *redis.Client {
	t.Helper()
	addr := os.Getenv("SUB2API_TEST_RATE_LIMIT_REDIS_ADDR")
	if addr == "" {
		addr = startRateLimitRedisContainer(t, ctx)
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = rdb.Close() })
	require.NoError(t, rdb.Ping(ctx).Err())
	return rdb
}

func startRateLimitRedisContainer(t *testing.T, ctx context.Context) string {
	t.Helper()
	if !dockerAvailable() {
		if os.Getenv("CI") != "" {
			t.Fatal("rate-limit integration tests require Redis or Docker")
		}
		t.Skip("Redis and Docker are unavailable")
	}
	redisContainer, err := tcredis.Run(ctx, "redis:8.4-alpine", testcontainers.WithWaitStrategy(
		wait.ForLog("* Ready to accept connections"),
		wait.ForListeningPort("6379/tcp").WithStartupTimeout(10*time.Second).SkipExternalCheck(),
	))
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = redisContainer.Terminate(ctx)
	})

	redisHost, err := redisContainer.Host(ctx)
	require.NoError(t, err)
	redisPort, err := redisContainer.MappedPort(ctx, "6379/tcp")
	require.NoError(t, err)

	return fmt.Sprintf("%s:%d", redisHost, redisPort.Int())
}

func dockerAvailable() bool {
	if os.Getenv("DOCKER_HOST") != "" {
		return true
	}

	socketCandidates := []string{
		"/var/run/docker.sock",
		filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "docker.sock"),
		filepath.Join(userHomeDir(), ".docker", "run", "docker.sock"),
		filepath.Join(userHomeDir(), ".docker", "desktop", "docker.sock"),
		filepath.Join("/run/user", strconv.Itoa(os.Getuid()), "docker.sock"),
	}

	for _, socket := range socketCandidates {
		if socket == "" {
			continue
		}
		if _, err := os.Stat(socket); err == nil {
			return true
		}
	}
	return false
}

func userHomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
